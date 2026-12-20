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
	"github.com/Warashi/brainium-tools/internal/taskpick"
)

// topicKey は task の主題を書くキー。prop:REPO は作業するリポジトリで、
// 1 つのリポジトリに複数の主題が入り、リポジトリの外の task にも主題は
// あるので、主題には使わない。
const topicKey = "prop:TOPIC"

// noTopic は主題の無い task をまとめる欄の名前。
const noTopic = "主題なし"

type topic struct {
	Name string
	// Rows は主題の task。Note に一覧のどの欄にあるかと、期限切れか今日の
	// 予定ならその注記を入れる。
	Rows []row
	// rank は本人の対応が要る度合い。小さいほど先に出す。
	rank int
}

// topicRank は主題の中で最も対応が要る task のある欄の順位を返す。期限
// 切れ・今日の予定、手作業待ち、進行中、Next、Waiting の順で、Someday
// と先送りだけの主題が最後。
func topicRank(b board) int {
	needs := []bool{len(b.Overdue)+len(b.Today) > 0, len(b.Handoff) > 0, len(b.Working) > 0}
	for _, s := range b.Lists {
		needs = append(needs, s.List != taskpick.SomedayList && len(s.Rows) > 0)
	}
	if i := slices.Index(needs, true); i >= 0 {
		return i
	}
	return len(needs)
}

// buildTopics は list にある task を主題ごとに分け、topicRank の順に並べ
// る。同じ順位なら主題の名前の順で、主題の無いものを最後にする。どの欄に
// あるかを一覧と食い違わせないよう、主題ごとに buildBoard で分けて欄の
// 順に並べる。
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
		tp := topic{Name: cmp.Or(name, noTopic), rank: topicRank(b)}
		due := dueNotes(b, now)
		add := func(note string, rows []row) {
			for _, r := range rows {
				r.Note = strings.Join(strings.Fields(note+" "+r.Note+" "+due[r.ID]), " ")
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
	slices.SortStableFunc(topics, func(a, b topic) int { return cmp.Compare(a.rank, b.rank) })
	return topics
}

// dueNotes は期限切れと今日の予定の注記を task の ID で引けるようにする。
// 主題が先頭に来た理由を、その行で読めるようにするためのもの。
func dueNotes(b board, now time.Time) map[string]string {
	today := now.Format("2006-01-02")
	notes := map[string]string{}
	for _, it := range slices.Concat(b.Overdue, b.Today) {
		note := it.Note
		if it.date == today {
			note = "今日の" + note
		}
		notes[it.ID] = strings.TrimSpace(notes[it.ID] + " " + note)
	}
	return notes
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
