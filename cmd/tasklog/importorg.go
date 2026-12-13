package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Warashi/brainium-tools/internal/orgimport"
	"github.com/Warashi/brainium-tools/internal/tasklog"
	"github.com/Warashi/brainium-tools/internal/taskorg"
)

func init() {
	commands["import-org"] = importOrgCommand
	commands["check-import"] = checkImportCommand
	order = append(order, "import-org", "check-import")
}

// firstSeen は heading の行を file に足したコミットの時刻を返す。
func (c *context) firstSeen(file, heading string) (time.Time, error) {
	out, err := c.git("log", "--reverse", "--format=%at", "-S", heading, "--", file)
	if err != nil {
		return time.Time{}, err
	}
	first, _, _ := strings.Cut(out, "\n")
	if first == "" {
		return time.Time{}, errors.New("git の履歴にも無い")
	}
	sec, err := strconv.ParseInt(first, 10, 64)
	return time.Unix(sec, 0), err
}

// importOrgCommand は移行で 1 回だけ使う。移行が済めば orgimport と一緒
// に捨てる。
var importOrgCommand = command{
	usage: "import-org  tasks.org・inbox.org・tasks.org_archive の task を tasks/events/ に移してコミットする。移したファイルは消さない",
	run: func(c *context, args []string) error {
		if len(args) != 0 {
			return errUsage
		}
		dir := tasklog.Dir(c.root)
		if _, err := os.Stat(dir); err == nil {
			return fmt.Errorf("%s が既にある。移行はイベントログを書き始める前に 1 回だけ行う", dir)
		}
		events, err := orgimport.Events(c.root, c.firstSeen)
		if err != nil {
			return err
		}
		events = stepToRegister(events)
		slices.SortStableFunc(events, func(a, b tasklog.Event) int { return a.Clock.Compare(b.Clock) })
		files := map[string]*bytes.Buffer{}
		for _, e := range events {
			year, week := time.UnixMilli(e.Wall).UTC().ISOWeek()
			name := fmt.Sprintf("%04d-W%02d.jsonl", year, week)
			if files[name] == nil {
				files[name] = &bytes.Buffer{}
			}
			b, err := json.Marshal(e)
			if err != nil {
				return err
			}
			files[name].Write(append(b, '\n'))
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		files[".gitattributes"] = bytes.NewBufferString(tasklog.Attributes)
		for name, buf := range files {
			if err := os.WriteFile(filepath.Join(dir, name), buf.Bytes(), 0o644); err != nil {
				return err
			}
		}
		if _, err := c.git("add", "--", dir); err != nil {
			return err
		}
		if _, err := c.git("commit", "-q", "-m", "task: org の task・inbox・archive をイベントログに移す", "--", dir); err != nil {
			return err
		}
		tasks := 0
		for id := range tasklog.Fold(events) {
			if !strings.HasPrefix(id, tasklog.ReservedPrefix) {
				tasks++
			}
		}
		_, err = fmt.Fprintf(c.out, "%d events, %d tasks, %d files\n", len(events), tasks, len(files)-1)
		return err
	},
}

// stepToRegister は :CURRENT_STEP: を、全体で 1 つの一手の register
// に移す。
func stepToRegister(events []tasklog.Event) []tasklog.Event {
	var out []tasklog.Event
	for _, e := range events {
		if e.Key != "prop:CURRENT_STEP" {
			out = append(out, e)
			continue
		}
		out = append(out, tasklog.Event{Task: firstStep, Key: "current", Value: e.Task + "\t" + e.Value, Clock: e.Clock})
	}
	return out
}

// checkImportCommand は、イベントから組み直した subtree が org の見出し
// と同じかを確かめる。org を消してよいかの判断に使う。
var checkImportCommand = command{
	usage: "check-import  tasks.org・inbox.org・tasks.org_archive の各 task を、イベントから org に組み直して元の subtree と比べ、違うものを出す。全部同じなら終了コード 0",
	run: func(c *context, args []string) error {
		if len(args) != 0 {
			return errUsage
		}
		entries, err := orgimport.Entries(c.root)
		if err != nil {
			return err
		}
		v, err := c.view()
		if err != nil {
			return err
		}
		var b strings.Builder
		bad := 0
		for _, e := range entries {
			id := orgimport.ID(e.File, e.ListEntry)
			t, ok := v.Tasks[id]
			var diffs []string
			if step := e.Props["CURRENT_STEP"]; step != "" {
				if got, gotStep := current(v); got == nil || got.ID != id || gotStep != step {
					diffs = append(diffs, "一手が register に無い")
				}
			}
			switch {
			case !ok:
				diffs = append(diffs, "イベントに無い")
			default:
				if got := t.Fields["list"]; got != e.List {
					diffs = append(diffs, fmt.Sprintf("list %q, org %q", got, e.List))
				}
				if got := t.Fields["order"]; got != fmt.Sprintf("%05d", e.Order) {
					diffs = append(diffs, fmt.Sprintf("order %q, org %d", got, e.Order))
				}
				want, got := canonical(e.Text), canonical(taskorg.Render(t, e.Level))
				if want != got {
					diffs = append(diffs, "subtree:\n"+lineDiff(want, got))
				}
			}
			if len(diffs) > 0 {
				bad++
				fmt.Fprintf(&b, "%s %s:%d %s\n  %s\n", id, e.File, e.Order, e.Title, strings.Join(diffs, "\n  "))
			}
		}
		fmt.Fprintf(&b, "%d tasks, %d differ\n", len(entries), bad)
		if _, err := io.WriteString(c.out, b.String()); err != nil {
			return err
		}
		if bad > 0 {
			return fmt.Errorf("%d 件が org と違う", bad)
		}
		return nil
	},
}

// planningRe は計画行の 1 つの項目。
var planningRe = regexp.MustCompile(`(CLOSED|SCHEDULED|DEADLINE): ([<\[][^]>]*[]>])`)

// canonical は subtree を、org として同じ意味なら同じ文字列になる形にす
// る。見出しの空白、計画行の項目の順、PROPERTIES の行の順と空白、:ID:
// の有無(:ID: だけのドロワーの有無も)、行末の空白、空行は比べない。
func canonical(text string) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	out := []string{strings.Join(strings.Fields(lines[0]), " ")}
	var props []string
	inProps := false
	for i, line := range lines[1:] {
		line = strings.TrimRight(line, " \t")
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "":
		case i == 0 && planningRe.MatchString(trimmed) && strings.TrimSpace(planningRe.ReplaceAllString(trimmed, "")) == "":
			items := planningRe.FindAllString(trimmed, -1)
			slices.Sort(items)
			out = append(out, strings.Join(items, " "))
		case trimmed == ":PROPERTIES:" && !inProps && props == nil:
			inProps = true
		case inProps && trimmed == ":END:":
			inProps = false
			if len(props) > 0 {
				slices.Sort(props)
				out = append(out, ":PROPERTIES: "+strings.Join(props, " | "))
			}
		case inProps:
			// :CURRENT_STEP: は task でなく一手の register に移すので、別に比べる
			if f := strings.Fields(trimmed); len(f) > 0 && f[0] != ":ID:" && f[0] != ":CURRENT_STEP:" {
				props = append(props, strings.Join(f, " "))
			}
		default:
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

// lineDiff は want と got の最初に食い違う行の前後を出す。
func lineDiff(want, got string) string {
	w, g := strings.Split(want, "\n"), strings.Split(got, "\n")
	i := 0
	for i < len(w) && i < len(g) && w[i] == g[i] {
		i++
	}
	at := func(ls []string) string {
		if i < len(ls) {
			return ls[i]
		}
		return "(終わり)"
	}
	return fmt.Sprintf("    %d 行目 org:   %s\n    %d 行目 event: %s", i+1, at(w), i+1, at(g))
}
