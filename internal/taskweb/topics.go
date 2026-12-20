package taskweb

import (
	"cmp"
	"html/template"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Warashi/brainium-tools/internal/tasklog"
)

// topicKey は task の主題を書くキー。prop:REPO は作業するリポジトリで、
// 1 つのリポジトリに複数の主題が入り、リポジトリの外の task にも主題は
// あるので、主題には使わない。
const topicKey = "prop:TOPIC"

// noTopic は主題の無い task をまとめる欄の名前。
const noTopic = "主題なし"

type topic struct {
	Name string
	// Rows は主題の task。Note に一覧のどの欄にあるかを入れる。
	Rows []row
}

// buildTopics は list にある task を主題ごとに分け、主題の名前の順に、主
// 題の無いものを最後に並べる。どの欄にあるかを一覧と食い違わせないよう、
// 主題ごとに buildBoard で分けて欄の順に並べる。
func buildTopics(tasks map[string]*tasklog.Task, now time.Time) []topic {
	byTopic := map[string]map[string]*tasklog.Task{}
	for id, t := range tasks {
		name := strings.TrimSpace(t.Fields[topicKey])
		if byTopic[name] == nil {
			byTopic[name] = map[string]*tasklog.Task{}
		}
		byTopic[name][id] = t
	}
	names := slices.Sorted(maps.Keys(byTopic))
	if len(names) > 0 && names[0] == "" {
		names = append(names[1:], "")
	}
	var topics []topic
	for _, name := range names {
		b := buildBoard(byTopic[name], now)
		tp := topic{Name: cmp.Or(name, noTopic)}
		add := func(note string, rows []row) {
			for _, r := range rows {
				r.Note = strings.TrimSpace(note + " " + r.Note)
				tp.Rows = append(tp.Rows, r)
			}
		}
		add("手作業待ち", b.Handoff)
		add("進行中", b.Working)
		for _, s := range b.Lists {
			add(s.List, s.Rows)
		}
		add("先送り", b.Later)
		if len(tp.Rows) > 0 {
			topics = append(topics, tp)
		}
	}
	return topics
}

func topicsHandler(load func(http.ResponseWriter) map[string]*tasklog.Task, now func() time.Time) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tasks := load(w)
		if tasks == nil {
			return
		}
		render(w, topicsPage, buildTopics(tasks, now()))
	}
}

var topicsPage = template.Must(template.New("topics").Parse(head + rowTemplates + `
<p><a href="/">一覧</a></p><h1>主題</h1>
{{range .}}<h2>{{.Name}} ({{len .Rows}})</h2>{{template "rows" .Rows}}
{{end}}` + keysScript + `</body></html>`))
