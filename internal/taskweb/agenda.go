package taskweb

import (
	"cmp"
	"fmt"
	"html/template"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Warashi/brainium-tools/internal/org"
	"github.com/Warashi/brainium-tools/internal/tasklog"
	"github.com/Warashi/brainium-tools/internal/taskorg"
)

const (
	// agendaDays は予定を並べる日数(今日を含む)。
	agendaDays = 7
	// deadlineWarning は締切を今日の欄に出し始める日数。
	// org-deadline-warning-days の既定値。
	deadlineWarning = 14
)

type agendaItem struct {
	ID, Title, State, Priority, List string
	// Time は時刻か時刻の範囲(HH:MM か HH:MM-HH:MM)。無ければ空。
	Time string
	// Note は予定か締切か、何日前・何日過ぎか。
	Note string
	Tags []string
	// date は並べるための予定日か締切日。
	date string
}

type agendaDay struct {
	Date, Label string
	Items       []agendaItem
}

type agendaPage struct {
	Overdue []agendaItem
	Days    []agendaDay
}

// buildAgenda は未完了の task の SCHEDULED と DEADLINE を、now の日付から
// 見て期限切れと今日から agendaDays 日に分ける。repeater は書いてある次
// の 1 回だけを出す。
func buildAgenda(tasks map[string]*tasklog.Task, now time.Time) agendaPage {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	page := agendaPage{}
	byDate := map[string]*agendaDay{}
	for i := range agendaDays {
		d := today.AddDate(0, 0, i)
		page.Days = append(page.Days, agendaDay{Date: d.Format("2006-01-02"), Label: dayLabel(d, i)})
	}
	for i := range page.Days {
		byDate[page.Days[i].Date] = &page.Days[i]
	}
	for _, t := range tasks {
		if strings.HasPrefix(t.ID, tasklog.ReservedPrefix) || !isOpen(t) {
			continue
		}
		for _, k := range []string{"scheduled", "deadline"} {
			ts, ok := org.ParseTimestamp(t.Fields[k])
			if !ok {
				continue
			}
			date, err := time.ParseInLocation("2006-01-02", ts.Date, now.Location())
			if err != nil {
				continue
			}
			days := int(date.Sub(today).Round(24*time.Hour) / (24 * time.Hour))
			item := newItem(t, ts)
			switch {
			case days < 0 && k == "scheduled":
				item.Note = fmt.Sprintf("予定から %d 日", -days)
				page.Overdue = append(page.Overdue, item)
				continue
			case days < 0:
				item.Note = fmt.Sprintf("締切を %d 日過ぎた", -days)
				page.Overdue = append(page.Overdue, item)
				continue
			}
			if day, ok := byDate[ts.Date]; ok {
				item.Note = map[string]string{"scheduled": "予定", "deadline": "締切"}[k]
				day.Items = append(day.Items, item)
			}
			if k == "deadline" && days > 0 && days <= deadlineWarning {
				warn := newItem(t, ts)
				warn.Time = ""
				warn.Note = fmt.Sprintf("締切まであと %d 日", days)
				page.Days[0].Items = append(page.Days[0].Items, warn)
			}
		}
	}
	slices.SortFunc(page.Overdue, compareItems)
	for i := range page.Days {
		slices.SortFunc(page.Days[i].Items, compareItems)
	}
	return page
}

func newItem(t *tasklog.Task, ts org.Timestamp) agendaItem {
	f := t.Fields
	item := agendaItem{ID: t.ID, Title: f["title"], State: f["state"], Priority: f["priority"], List: f["list"], Tags: taskorg.Tags(t), date: ts.Date}
	if start, end := ts.Clock(); end != "" {
		item.Time = start + "-" + end
	} else {
		item.Time = start
	}
	return item
}

// compareItems は日付の順に並べ、同じ日付では時刻のあるものを時刻の順に
// 先に、残りを優先度・ID の順に並べる。
func compareItems(a, b agendaItem) int {
	if c := strings.Compare(a.date, b.date); c != 0 {
		return c
	}
	switch {
	case a.Time != "" && b.Time == "":
		return -1
	case a.Time == "" && b.Time != "":
		return 1
	}
	return cmp.Or(
		strings.Compare(a.Time, b.Time),
		strings.Compare(cmp.Or(a.Priority, "B"), cmp.Or(b.Priority, "B")),
		strings.Compare(a.ID, b.ID),
	)
}

var weekdays = []string{"日", "月", "火", "水", "木", "金", "土"}

func dayLabel(d time.Time, offset int) string {
	label := fmt.Sprintf("%s (%s)", d.Format("1/2"), weekdays[d.Weekday()])
	switch offset {
	case 0:
		label += " 今日"
	case 1:
		label += " 明日"
	}
	return label
}

func agendaHandler(load func(http.ResponseWriter) map[string]*tasklog.Task, now func() time.Time) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tasks := load(w)
		if tasks == nil {
			return
		}
		render(w, agendaTemplate, buildAgenda(tasks, now()))
	}
}

const itemTemplate = `{{define "item"}}<li>{{if .Time}}{{.Time}} {{end}}<span class="note">{{.Note}}</span> {{if .State}}<span class="state">{{.State}}</span> {{end}}{{if .Priority}}[#{{.Priority}}] {{end}}<a href="/task/{{.ID}}">{{.Title}}</a> <span class="tag">{{.List}}</span>{{range .Tags}} <span class="tag">:{{.}}:</span>{{end}}</li>
{{end}}`

var agendaTemplate = template.Must(template.New("agenda").Parse(head + itemTemplate + `
<p><a href="/">一覧</a></p><h1>予定</h1>
{{if .Overdue}}<h2>期限切れ ({{len .Overdue}})</h2><ul>
{{range .Overdue}}{{template "item" .}}{{end}}</ul>{{end}}
{{range .Days}}<h2>{{.Label}}</h2>{{if .Items}}<ul>
{{range .Items}}{{template "item" .}}{{end}}</ul>{{end}}{{end}}</body></html>`))
