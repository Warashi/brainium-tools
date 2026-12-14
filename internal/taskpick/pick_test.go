package taskpick_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/Warashi/brainium-tools/internal/tasklog"
	"github.com/Warashi/brainium-tools/internal/taskpick"
)

// wednesday は平日の操作の時刻。
var wednesday = time.Date(2026, 11, 18, 9, 0, 0, 0, time.Local)

// task は 1 つの task のキーと値。order が無ければ渡した順に振る。
type task map[string]string

func tasks(list string, ts ...task) map[string]*tasklog.Task {
	var events []tasklog.Event
	for i, t := range ts {
		if t["list"] == "" {
			t["list"] = list
		}
		if t["order"] == "" {
			t["order"] = fmt.Sprint(i + 1)
		}
		for k, v := range t {
			if k != "id" {
				events = append(events, tasklog.Event{Task: t["id"], Key: k, Value: v})
			}
		}
	}
	return tasklog.Fold(events)
}

func todo(id string, kv ...string) task {
	t := task{"id": id, "state": "TODO", "title": id}
	for i := 0; i+1 < len(kv); i += 2 {
		t[kv[i]] = kv[i+1]
	}
	return t
}

func TestChooseOrder(t *testing.T) {
	cases := []struct {
		name  string
		tasks []task
		want  string
	}{
		{"並び順", []task{todo("a"), todo("b")}, "a"},
		{"order は数で比べる", []task{todo("a", "order", "10"), todo("b", "order", "9.5")}, "b"},
		{"同じ order は ID の順", []task{todo("b", "order", "1"), todo("a", "order", "1")}, "a"},
		{"優先度 A が期日より先", []task{todo("due", "scheduled", "<2026-11-18 Wed>"), todo("prio", "priority", "A")}, "prio"},
		{"優先度の無い task は B", []task{todo("low", "priority", "C"), todo("plain")}, "plain"},
		{"SCHEDULED を期日とし、近いものが先", []task{todo("plain"), todo("later", "scheduled", "<2026-11-17 Tue>"), todo("sooner", "scheduled", "<2026-11-10 Tue>")}, "sooner"},
		{"DEADLINE を SCHEDULED より期日として先に見る", []task{todo("sched", "scheduled", "<2026-11-10 Tue>"), todo("dead", "scheduled", "<2026-11-01 Sun>", "deadline", "<2026-11-20 Fri>"), todo("soon", "deadline", "<2026-11-15 Sun>")}, "sched"},
		{"DEADLINE だけでも期日になる", []task{todo("plain"), todo("dead", "deadline", "<2026-11-30 Mon>")}, "dead"},
		{"WIP が TODO より先", []task{todo("a"), todo("b", "state", "WIP")}, "b"},
		{"WIP の次に本人の手が要るもの", []task{todo("a"), todo("b", "tag:handoff", "t")}, "b"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := taskpick.Choose(tasks("Next", c.tasks...), wednesday, nil)
			if got.Task == nil || got.Task.ID != c.want {
				t.Errorf("Choose = %s %v, want %s", got.Status, got.Task, c.want)
			}
		})
	}
}

func TestChooseSkips(t *testing.T) {
	cases := []struct {
		name  string
		tasks []task
	}{
		{"WORKING 付き", []task{todo("w", "prop:WORKING", "[2026-11-18 Wed 08:00]", "prop:REPO", "x")}},
		{"SCHEDULED が未来", []task{todo("s", "scheduled", "<2026-11-19 Thu>")}},
		{"SCHEDULED が今日の後の時刻", []task{todo("s", "scheduled", "<2026-11-18 Wed 14:00>")}},
		{"SCHEDULED の時刻の範囲が後", []task{todo("s", "scheduled", "<2026-11-18 Wed 9:30-10:00 .+1w>")}},
		{"SCHEDULED の時刻の範囲が今日終わった", []task{todo("s", "scheduled", "<2026-11-18 Wed 7:00-8:59>")}},
		{"SCHEDULED の時刻の範囲が前の日に終わった", []task{todo("s", "scheduled", "<2026-11-17 Tue 09:00-10:00 .+1d>")}},
		{"平日の weekend", []task{todo("we", "tag:weekend", "t")}},
		{"DONE", []task{todo("d", "state", "DONE")}},
		{"WORKING の task と REPO が重なる", []task{
			todo("w", "prop:WORKING", "[2026-11-18 Wed 08:00]", "prop:REPO", "github.com/x/a"),
			todo("same", "prop:REPO", "github.com/x/b github.com/x/a"),
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := taskpick.Choose(tasks("Next", append(c.tasks, todo("rest", "prop:REPO", "r"))...), wednesday, nil)
			if got.Status != taskpick.Candidate || got.Task.ID != "rest" {
				t.Errorf("Choose = %s %v, want candidate rest", got.Status, got.Task)
			}
		})
	}
}

func TestChooseTakesTasksScheduledAtAPassedTime(t *testing.T) {
	for _, ts := range []string{"<2026-11-18 Wed 9:00>", "<2026-11-18 Wed 08:30 .+1d>", "<2026-11-17 Tue 23:00>", "<2026-11-18 Wed 08:00-09:00>"} {
		got := taskpick.Choose(tasks("Next", todo("s", "scheduled", ts)), wednesday, nil)
		if got.Task == nil || got.Task.ID != "s" {
			t.Errorf("SCHEDULED: %s の Choose = %s %v, want s", ts, got.Status, got.Task)
		}
	}
}

func TestEndedListsOpenTasksWhoseScheduledRangeHasEnded(t *testing.T) {
	all := tasks("Next",
		todo("ended", "scheduled", "<2026-11-17 Tue 09:00-10:00 .+1d>"),
		todo("today", "scheduled", "<2026-11-18 Wed 7:00-8:59>"),
		todo("running", "scheduled", "<2026-11-18 Wed 08:00-09:00>"),
		todo("no-range", "scheduled", "<2026-11-17 Tue 09:00>"),
		todo("closed", "state", "DONE", "scheduled", "<2026-11-17 Tue 09:00-10:00>"),
		todo("working", "scheduled", "<2026-11-17 Tue 09:00-10:00>", "prop:WORKING", "[2026-11-18 Wed 08:00]"),
		todo("later", "list", "Someday", "scheduled", "<2026-11-16 Mon 13:00-14:00>"),
		todo("waiting", "list", "Waiting", "scheduled", "<2026-11-16 Mon 13:00-14:00>"),
	)
	var got []string
	for _, e := range taskpick.Ended(all, wednesday) {
		got = append(got, e.ID)
	}
	if want := []string{"ended", "today", "later"}; !slices.Equal(got, want) {
		t.Errorf("Ended = %v, want %v", got, want)
	}
}

func TestChooseTakesWeekendTasksOnWeekends(t *testing.T) {
	saturday := time.Date(2026, 11, 21, 9, 0, 0, 0, time.Local)
	got := taskpick.Choose(tasks("Next", todo("we", "tag:weekend", "t")), saturday, nil)
	if got.Status != taskpick.NeedRepo || got.Task.ID != "we" {
		t.Errorf("Choose = %s %v", got.Status, got.Task)
	}
}

func TestChooseIgnoresWorkingOnClosedTasks(t *testing.T) {
	got := taskpick.Choose(tasks("Next",
		todo("old", "state", "DONE", "prop:WORKING", "[2026-11-17 Tue 23:00]", "prop:REPO", "github.com/x/a"),
		todo("now", "state", "CANCELLED", "prop:WORKING", "[2026-11-18 Wed 08:00]", "prop:REPO", "github.com/x/a"),
		todo("same", "prop:REPO", "github.com/x/a"),
	), wednesday, nil)
	if got.Status != taskpick.Candidate || got.Task.ID != "same" {
		t.Errorf("Choose = %s %v, want candidate same", got.Status, got.Task)
	}
}

func TestChooseAsksAboutStaleWorking(t *testing.T) {
	all := tasks("Next", todo("a", "prop:REPO", "r"), todo("old", "prop:WORKING", "[2026-11-17 Tue 23:00]"))
	if got := taskpick.Choose(all, wednesday, nil); got.Status != taskpick.StaleWorking || got.Task.ID != "old" {
		t.Errorf("Choose = %s %v, want stale-working old", got.Status, got.Task)
	}
	if got := taskpick.Choose(all, wednesday, []string{"old"}); got.Status != taskpick.Candidate || got.Task.ID != "a" {
		t.Errorf("keep したときの Choose = %s %v, want candidate a", got.Status, got.Task)
	}
}

func TestChooseAsksForRepo(t *testing.T) {
	got := taskpick.Choose(tasks("Next", todo("a")), wednesday, nil)
	if got.Status != taskpick.NeedRepo || got.Task.ID != "a" {
		t.Errorf("Choose = %s %v, want need-repo a", got.Status, got.Task)
	}
}

func TestTasksWithoutRepositoriesDoNotConflict(t *testing.T) {
	got := taskpick.Choose(tasks("Next",
		todo("w", "prop:WORKING", "[2026-11-18 Wed 08:00]", "prop:REPO", taskpick.NoRepo),
		todo("free", "prop:REPO", taskpick.NoRepo),
	), wednesday, nil)
	if got.Status != taskpick.Candidate || got.Task.ID != "free" {
		t.Errorf("Choose = %s %v, want candidate free", got.Status, got.Task)
	}
}

func TestChooseFallsBackToSomeday(t *testing.T) {
	got := taskpick.Choose(tasks("Next",
		todo("w", "prop:WORKING", "[2026-11-18 Wed 08:00]", "prop:REPO", "r"),
		todo("s-second", "list", "Someday", "order", "2"),
		todo("s-first", "list", "Someday", "order", "1"),
	), wednesday, nil)
	if got.Status != taskpick.NeedRepo || got.Task.ID != "s-first" || !got.FromSomeday {
		t.Errorf("Choose = %+v", got)
	}
}

func TestChooseReportsNone(t *testing.T) {
	if got := taskpick.Choose(nil, wednesday, nil); got.Status != taskpick.None || got.Task != nil {
		t.Errorf("Choose = %+v", got)
	}
}

func TestRepeating(t *testing.T) {
	all := tasks("Next", todo("r", "scheduled", "<2026-11-18 Wed .+1d>"), todo("n", "scheduled", "<2026-11-18 Wed>"), todo("d", "deadline", "<2026-11-20 Fri +1w>"))
	if !taskpick.Repeating(all["r"]) || taskpick.Repeating(all["n"]) || !taskpick.Repeating(all["d"]) {
		t.Error("repeater の判定が違う")
	}
}
