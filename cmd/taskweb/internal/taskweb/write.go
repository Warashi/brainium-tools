package taskweb

import (
	"cmp"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/Warashi/brainium-tools/internal/tasklog"
	"github.com/Warashi/brainium-tools/internal/taskpick"
)

// Writer は tasklog のサブコマンドを 1 つ、stdin を標準入力に渡して実行
// する。
type Writer func(stdin string, args ...string) error

// Tasklog は path の tasklog を root のリポジトリに対して実行する Writer
// を返す。追記・コミット・ロックの手順を tasklog と二重に持たないよう、
// コマンドを呼ぶ。
func Tasklog(path, root string) Writer {
	return func(stdin string, args ...string) error {
		cmd := exec.Command(path, append([]string{"-C", root}, args...)...)
		cmd.Stdin = strings.NewReader(stdin)
		out, err := cmd.CombinedOutput()
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 3 {
			// 書いたがコミットできなかった。次の書き込みのコミットに入る
			log.Printf("tasklog %s: %s", args[0], strings.TrimSpace(string(out)))
			return nil
		}
		if err != nil {
			return fmt.Errorf("tasklog %s: %w: %s", args[0], err, strings.TrimSpace(string(out)))
		}
		return nil
	}
}

// actionLists は画面から操作できる task のある list で、移し先でもある。
var actionLists = []string{taskpick.NextList, "Waiting", taskpick.SomedayList}

// actions は task のページに出す操作。
type actions struct {
	// Lists は移し先の list。
	Lists []string
	// Priorities は選べる優先度。
	Priorities []priorityOption
	// Tomorrow は先送りの日付の初期値。repeater のある task は先送りでき
	// ないので空。
	Tomorrow string
}

type priorityOption struct {
	Value, Label string
	Selected     bool
}

// newActions は t に出す操作を返す。操作できない task なら nil。
func newActions(t *tasklog.Task, now time.Time) *actions {
	if !slices.Contains(actionLists, t.Fields["list"]) {
		return nil
	}
	a := &actions{}
	for _, p := range []string{"", "A", "B", "C"} {
		a.Priorities = append(a.Priorities, priorityOption{Value: p, Label: cmp.Or(p, "なし"), Selected: p == t.Fields["priority"]})
	}
	for _, l := range actionLists {
		if l != t.Fields["list"] {
			a.Lists = append(a.Lists, l)
		}
	}
	if !taskpick.Repeating(t) {
		a.Tomorrow = now.AddDate(0, 0, 1).Format("2006-01-02")
	}
	return a
}

var errBadRequest = errors.New("bad request")

// taskCommands は form の操作を、順に実行する tasklog の引数にする。
func taskCommands(t *tasklog.Task, form func(string) string) ([][]string, error) {
	if !slices.Contains(actionLists, t.Fields["list"]) {
		return nil, fmt.Errorf("%w: list %s の task は操作できない", errBadRequest, t.Fields["list"])
	}
	if list := form("move"); list != "" {
		if !slices.Contains(actionLists, list) {
			return nil, fmt.Errorf("%w: list %q へは移せない", errBadRequest, list)
		}
		return [][]string{{"move", t.ID, list}}, nil
	}
	switch do := form("do"); do {
	case "done", "cancel":
		state := map[string]string{"done": "DONE", "cancel": "CANCELLED"}[do]
		cmds := [][]string{{"todo", t.ID, state}}
		// repeater のある task は tasklog が次の回の TODO に戻すので残す
		if !taskpick.Repeating(t) {
			cmds = append(cmds, []string{"move", t.ID, "archive"})
		}
		return cmds, nil
	case "priority":
		p := form("priority")
		if !slices.Contains([]string{"", "A", "B", "C"}, p) {
			return nil, fmt.Errorf("%w: 優先度 %q は無い", errBadRequest, p)
		}
		return [][]string{{"set", t.ID, "priority=" + p}}, nil
	case "snooze":
		date, err := time.Parse("2006-01-02", form("date"))
		if err != nil {
			return nil, fmt.Errorf("%w: 日付 %q が読めない", errBadRequest, form("date"))
		}
		if taskpick.Repeating(t) {
			return nil, fmt.Errorf("%w: repeater のある task は先送りできない", errBadRequest)
		}
		return [][]string{{"set", t.ID, "scheduled=" + date.Format("<2006-01-02 Mon>")}}, nil
	default:
		return nil, fmt.Errorf("%w: 操作 %q は無い", errBadRequest, do)
	}
}

// addWrites は mux に、画面からの操作を write で実行する出口を足す。
func addWrites(mux *http.ServeMux, load func(http.ResponseWriter) map[string]*tasklog.Task, write Writer) {
	run := func(w http.ResponseWriter, r *http.Request, back, stdin string, cmds [][]string) {
		for _, args := range cmds {
			if err := write(stdin, args...); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		}
		http.Redirect(w, r, back, http.StatusSeeOther)
	}
	mux.HandleFunc("POST /task/{id}", func(w http.ResponseWriter, r *http.Request) {
		tasks := load(w)
		if tasks == nil {
			return
		}
		t, ok := tasks[r.PathValue("id")]
		if !ok || strings.HasPrefix(t.ID, tasklog.ReservedPrefix) {
			http.NotFound(w, r)
			return
		}
		cmds, err := taskCommands(t, r.PostFormValue)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		// 一覧で開いた行からは一覧へ、task のページからはそのページへ戻す
		back := "/"
		if own := "/task/" + t.ID; r.PostFormValue("back") == own && !slices.Contains(cmds[len(cmds)-1], "archive") {
			back = own
		}
		run(w, r, back, "", cmds)
	})
	mux.HandleFunc("POST /capture", func(w http.ResponseWriter, r *http.Request) {
		title := strings.TrimSpace(r.PostFormValue("title"))
		if title == "" {
			http.Error(w, "題が無い", http.StatusBadRequest)
			return
		}
		body := strings.ReplaceAll(r.PostFormValue("body"), "\r\n", "\n")
		if strings.TrimSpace(body) == "" {
			http.Error(w, "本文が無い", http.StatusBadRequest)
			return
		}
		run(w, r, "/", body, [][]string{{"capture", "-title", title}})
	})
}

const actionsTemplate = `{{with .Actions}}<form class="actions" method="post" action="/task/{{$.ID}}"><input type="hidden" name="back" value="/task/{{$.ID}}">
<button name="do" value="done">完了</button> <button name="do" value="cancel">中止</button>
{{range .Lists}} <button name="move" value="{{.}}">→ {{.}}</button>{{end}}
<select name="priority">{{range .Priorities}}<option value="{{.Value}}"{{if .Selected}} selected{{end}}>{{.Label}}</option>{{end}}</select><button name="do" value="priority">優先度</button>
{{if .Tomorrow}}<input type="date" name="date" value="{{.Tomorrow}}"><button name="do" value="snooze">先送り</button>{{end}}
</form>{{end}}`

const captureTemplate = `{{if .Write}}<details id="capture"><summary>capture</summary><form method="post" action="/capture">
<p><input name="title" placeholder="見出し" required size="50"></p><p><textarea name="body" required rows="4" cols="60" placeholder="本文"></textarea></p>
<p><button>inbox に入れる</button></p></form></details>{{end}}`
