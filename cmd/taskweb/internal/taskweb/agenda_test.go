package taskweb

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Warashi/brainium-tools/internal/tasklog"
)

// monday は予定を見る時刻。
var monday = time.Date(2026, 12, 14, 9, 0, 0, 0, time.Local)

func fold(kv map[string][]string) map[string]*tasklog.Task {
	var events []tasklog.Event
	for id, fields := range kv {
		events = append(events, tasklog.Event{Task: id, Key: "title", Value: id})
		for i := 0; i+1 < len(fields); i += 2 {
			events = append(events, tasklog.Event{Task: id, Key: fields[i], Value: fields[i+1]})
		}
	}
	return tasklog.Fold(events)
}

// entries は項目を「ID 時刻 注記」の文字列にする。
func entries(items []agendaItem) []string {
	out := []string{}
	for _, it := range items {
		out = append(out, strings.Join(strings.Fields(it.ID+" "+it.Time+" "+it.Note), " "))
	}
	return out
}

func TestAgendaListsOverdueAndTheNextSevenDays(t *testing.T) {
	open := func(kv ...string) []string { return append([]string{"state", "TODO", "list", "Next"}, kv...) }
	a := buildAgenda(fold(map[string][]string{
		"late":      open("scheduled", "<2026-12-11 Fri>"),
		"missed":    open("deadline", "<2026-12-13 Sun>"),
		"today-pm":  open("scheduled", "<2026-12-14 Mon 15:00>"),
		"today-am":  open("scheduled", "<2026-12-14 Mon 9:30-10:00>"),
		"today":     open("scheduled", "<2026-12-14 Mon>"),
		"waiting":   {"state", "WIP", "list", "Waiting", "scheduled", "<2026-12-15 Tue>"},
		"someday":   {"state", "TODO", "list", "Someday", "deadline", "<2026-12-16 Wed>"},
		"daily":     open("scheduled", "<2026-12-15 Tue .+1d>"),
		"last-day":  open("scheduled", "<2026-12-20 Sun>"),
		"next-week": open("scheduled", "<2026-12-21 Mon>"),
		"warned":    open("deadline", "<2026-12-28 Mon>"),
		"far":       open("deadline", "<2026-12-29 Tue>"),
		"done":      {"state", "DONE", "list", "archive", "scheduled", "<2026-12-14 Mon>"},
		"plain":     open(),
	}), monday)

	if got, want := entries(a.Overdue), []string{"late 予定から 3 日", "missed 締切を 1 日過ぎた"}; !reflect.DeepEqual(got, want) {
		t.Errorf("期限切れ = %q, want %q", got, want)
	}
	want := map[string][]string{
		"2026-12-14": {"today-am 09:30-10:00 予定", "today-pm 15:00 予定", "today 予定", "someday 締切まであと 2 日", "warned 締切まであと 14 日"},
		"2026-12-15": {"daily 予定", "waiting 予定"},
		"2026-12-16": {"someday 締切"},
		"2026-12-20": {"last-day 予定"},
	}
	if len(a.Days) != 7 || a.Days[0].Date != "2026-12-14" || a.Days[6].Date != "2026-12-20" {
		t.Fatalf("days = %+v", a.Days)
	}
	for _, d := range a.Days {
		if got := entries(d.Items); !reflect.DeepEqual(got, append([]string{}, want[d.Date]...)) {
			t.Errorf("%s = %q, want %q", d.Date, got, want[d.Date])
		}
	}
}

func TestAgendaOrdersOverdueByDateBeforeTime(t *testing.T) {
	a := buildAgenda(fold(map[string][]string{
		"timed": {"state", "TODO", "list", "Next", "scheduled", "<2026-12-12 Sat 10:00>"},
		"older": {"state", "TODO", "list", "Next", "scheduled", "<2026-12-10 Thu>"},
	}), monday)
	if got, want := entries(a.Overdue), []string{"older 予定から 4 日", "timed 10:00 予定から 2 日"}; !reflect.DeepEqual(got, want) {
		t.Errorf("期限切れ = %q, want %q", got, want)
	}
}

func TestAgendaPageLinksTasksAndIsLinkedFromTheIndex(t *testing.T) {
	l := tasklog.Log{Root: t.TempDir()}
	if _, err := l.Append(monday, tasklog.Clock{}, []tasklog.Write{
		{Task: "a", Key: "list", Value: "Next"}, {Task: "a", Key: "title", Value: "<申請>する"},
		{Task: "a", Key: "state", Value: "TODO"}, {Task: "a", Key: "deadline", Value: "<2026-12-14 Mon>"},
	}); err != nil {
		t.Fatal(err)
	}
	h := handler(l, func() time.Time { return monday }, nil)
	get := func(path string) (int, string) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec.Code, rec.Body.String()
	}
	code, body := get("/agenda")
	if code != 200 || !strings.Contains(body, `<a href="/task/a">&lt;申請&gt;する</a>`) || !strings.Contains(body, "締切") {
		t.Fatalf("agenda %d:\n%s", code, body)
	}
	if _, body := get("/"); !strings.Contains(body, `href="/agenda"`) {
		t.Fatalf("index does not link the agenda:\n%s", body)
	}
}
