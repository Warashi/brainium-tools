package taskweb

import (
	"cmp"
	"html/template"
	"slices"
	"strings"
	"time"

	"github.com/Warashi/brainium-tools/internal/org"
	"github.com/Warashi/brainium-tools/internal/tasklog"
	"github.com/Warashi/brainium-tools/internal/taskorg"
	"github.com/Warashi/brainium-tools/internal/taskpick"
)

type row struct {
	ID, State, Priority, Title string
	// Note は先送りした task の SCHEDULED の日付。
	Note string
	Tags []string
}

type section struct {
	List string
	Rows []row
	// Collapsed なら畳んで出す。
	Collapsed bool
}

// board は一覧のページ。Lists の前の欄は、本人が次の行動を決めるのに先
// に見るもの。日付で決まる欄は短く、溜まる手作業待ちに押し出されないよ
// う先頭に置く。
type board struct {
	// Overdue と Today は期限切れと今日の予定。
	Overdue, Today []agendaItem
	// Handoff は本人の手作業を待つ task。
	Handoff []row
	// Working は Claude が進めている task。
	Working []row
	Lists   []section
	// Later は SCHEDULED が明日以降の task。その日まで他の欄に出さない。
	Later []row
	// Inbox は refile 前の capture。溜まっても Next を押し下げないよう、
	// 畳んで最後に置く。
	Inbox []row
	// Write なら capture の入力を出す。
	Write bool
}

// buildBoard は task を欄に分ける。予定の欄は日付で引くので他の欄と重
// なるが、それ以外は 1 つの task を 1 か所にだけ出す。進めている task
// は handoff のタグや先の SCHEDULED があっても進行中に出す。
func buildBoard(tasks map[string]*tasklog.Task, now time.Time) board {
	agenda := buildAgenda(tasks, now)
	today := now.Format("2006-01-02")
	b := board{Overdue: agenda.Overdue, Today: agenda.Days[0].Items}
	for _, list := range []string{taskpick.NextList, "Waiting", taskpick.SomedayList} {
		in := taskpick.In(tasks, list)
		if list == taskpick.NextList {
			slices.SortStableFunc(in, func(a, b *tasklog.Task) int {
				return strings.Compare(cmp.Or(a.Fields["priority"], "B"), cmp.Or(b.Fields["priority"], "B"))
			})
		}
		s := section{List: list, Collapsed: list == taskpick.SomedayList}
		for _, t := range in {
			switch {
			case isOpen(t) && t.Fields["prop:WORKING"] != "":
				b.Working = append(b.Working, newRow(t))
			case isOpen(t) && scheduledDate(t) > today:
				r := newRow(t)
				r.Note = scheduledDate(t)
				b.Later = append(b.Later, r)
			case isOpen(t) && taskpick.HasTag(t, "handoff"):
				b.Handoff = append(b.Handoff, newRow(t))
			default:
				s.Rows = append(s.Rows, newRow(t))
			}
		}
		b.Lists = append(b.Lists, s)
	}
	for _, t := range taskpick.In(tasks, "inbox") {
		b.Inbox = append(b.Inbox, newRow(t))
	}
	return b
}

func newRow(t *tasklog.Task) row {
	f := t.Fields
	return row{ID: t.ID, State: f["state"], Priority: f["priority"], Title: f["title"], Tags: taskorg.Tags(t)}
}

// scheduledDate は SCHEDULED の日付を返す。無いか読めなければ空。
func scheduledDate(t *tasklog.Task) string {
	ts, _ := org.ParseTimestamp(t.Fields["scheduled"])
	return ts.Date
}

// isOpen は未完了(TODO か WIP)の task かを返す。
func isOpen(t *tasklog.Task) bool {
	s := t.Fields["state"]
	return s == "TODO" || s == "WIP"
}

const rowTemplates = `{{define "row"}}<li>{{if .Note}}<span class="note">{{.Note}}</span> {{end}}{{if .State}}<span class="state">{{.State}}</span> {{end}}{{if .Priority}}[#{{.Priority}}] {{end}}<a href="/task/{{.ID}}">{{.Title}}</a>{{range .Tags}} <span class="tag">:{{.}}:</span>{{end}}</li>
{{end}}{{define "rows"}}<ul>
{{range .}}{{template "row" .}}{{end}}</ul>{{end}}`

var indexPage = template.Must(template.New("index").Parse(head + rowTemplates + itemTemplate + `
<p><a href="/agenda">予定</a> <a href="/topics">主題</a> <span class="tag">? でキー操作</span></p>` + captureTemplate + `
{{if or .Overdue .Today}}<h2>期限切れ・今日</h2><ul>
{{range .Overdue}}{{template "item" .}}{{end}}{{range .Today}}{{template "item" .}}{{end}}</ul>{{end}}
{{if .Handoff}}<h2>手作業待ち ({{len .Handoff}})</h2>{{template "rows" .Handoff}}{{end}}
{{if .Working}}<h2>進行中 ({{len .Working}})</h2>{{template "rows" .Working}}{{end}}
{{range .Lists}}{{if .Collapsed}}<details><summary>{{.List}} ({{len .Rows}})</summary>{{template "rows" .Rows}}</details>
{{else}}<h2>{{.List}} ({{len .Rows}})</h2>{{template "rows" .Rows}}
{{end}}{{end}}{{if .Later}}<details><summary>先送り ({{len .Later}})</summary>{{template "rows" .Later}}</details>
{{end}}{{if .Inbox}}<details><summary>inbox ({{len .Inbox}})</summary>{{template "rows" .Inbox}}</details>
{{end}}` + keysScript + `</body></html>`))
