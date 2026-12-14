package taskstate_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/Warashi/brainium-tools/internal/tasklog"
	"github.com/Warashi/brainium-tools/internal/taskstate"
)

var sunday = time.Date(2026, 12, 13, 10, 0, 0, 0, time.Local)

func task(kv ...string) *tasklog.Task {
	var events []tasklog.Event
	for i := 0; i+1 < len(kv); i += 2 {
		events = append(events, tasklog.Event{Task: "a", Key: kv[i], Value: kv[i+1]})
	}
	events = append(events, tasklog.Event{Task: "a", Key: "title", Value: "a"})
	return tasklog.Fold(events)["a"]
}

func fold(t *tasklog.Task, writes []tasklog.Write) map[string]string {
	events := []tasklog.Event{}
	for k, v := range t.Fields {
		events = append(events, tasklog.Event{Task: t.ID, Key: k, Value: v})
	}
	for i, w := range writes {
		events = append(events, tasklog.Event{Task: w.Task, Key: w.Key, Value: w.Value, Clock: tasklog.Clock{Wall: 1, Count: i}})
	}
	return tasklog.Fold(events)[t.ID].Fields
}

func TestDoneRecordsClosed(t *testing.T) {
	a := task("state", "TODO", "scheduled", "<2026-12-12 Sat>")
	w, err := taskstate.Writes(a, "DONE", sunday)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"title": "a", "state": "DONE", "scheduled": "<2026-12-12 Sat>", "closed": "[2026-12-13 Sun 10:00]"}
	if got := fold(a, w); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestReopeningClearsClosed(t *testing.T) {
	a := task("state", "DONE", "closed", "[2026-12-13 Sun 10:00]")
	w, _ := taskstate.Writes(a, "TODO", sunday)
	if got := fold(a, w); got["state"] != "TODO" || got["closed"] != "" {
		t.Fatalf("got %v", got)
	}
}

func TestDoneOnARepeaterShiftsScheduledAndReopens(t *testing.T) {
	cases := []struct{ scheduled, want string }{
		{"<2026-12-12 Sat ++1w>", "<2026-12-19 Sat ++1w>"},
		{"<2026-11-28 Sat ++1w>", "<2026-12-19 Sat ++1w>"},
		{"<2026-12-07 Mon .+1d>", "<2026-12-14 Mon .+1d>"},
		{"<2027-01-06 Wed .+1m>", "<2027-01-13 Wed .+1m>"},
		{"<2026-12-01 Tue 9:00-9:30 +1w>", "<2026-12-08 Tue 9:00-9:30 +1w>"},
	}
	for _, c := range cases {
		a := task("state", "TODO", "scheduled", c.scheduled)
		w, err := taskstate.Writes(a, "DONE", sunday)
		if err != nil {
			t.Fatal(err)
		}
		got := fold(a, w)
		if got["scheduled"] != c.want || got["state"] != "TODO" || got["closed"] != "" || got["prop:LAST_REPEAT"] != "[2026-12-13 Sun 10:00]" {
			t.Errorf("%s: got %v, want scheduled %s", c.scheduled, got, c.want)
		}
		if w[0].Key != "state" || w[0].Value != "DONE" {
			t.Errorf("%s: the DONE is not recorded first: %v", c.scheduled, w)
		}
	}
}

func TestDoneShiftsEachPlanningTimestampThatRepeats(t *testing.T) {
	cases := []struct{ name, scheduled, deadline, wantScheduled, wantDeadline string }{
		{"DEADLINE だけ", "", "<2026-12-12 Sat +1w>", "", "<2026-12-19 Sat +1w>"},
		{"両方", "<2026-12-10 Thu +1w>", "<2026-12-12 Sat +1w>", "<2026-12-17 Thu +1w>", "<2026-12-19 Sat +1w>"},
		{"SCHEDULED は repeater 無し", "<2026-12-10 Thu>", "<2026-12-12 Sat .+1d>", "<2026-12-10 Thu>", "<2026-12-14 Mon .+1d>"},
	}
	for _, c := range cases {
		a := task("state", "TODO", "scheduled", c.scheduled, "deadline", c.deadline)
		w, err := taskstate.Writes(a, "DONE", sunday)
		if err != nil {
			t.Fatal(err)
		}
		got := fold(a, w)
		if got["scheduled"] != c.wantScheduled || got["deadline"] != c.wantDeadline || got["state"] != "TODO" {
			t.Errorf("%s: got %v", c.name, got)
		}
	}
}

func TestRepeatToState(t *testing.T) {
	a := task("state", "WIP", "scheduled", "<2026-12-12 Sat +1d>", "prop:REPEAT_TO_STATE", "WIP")
	w, _ := taskstate.Writes(a, "DONE", sunday)
	if got := fold(a, w); got["state"] != "WIP" {
		t.Fatalf("got %v", got)
	}
}

func TestRejectsUnknownStatesAndHourRepeaters(t *testing.T) {
	if _, err := taskstate.Writes(task(), "LATER", sunday); err == nil {
		t.Error("LATER accepted")
	}
	if _, err := taskstate.Writes(task("scheduled", "<2026-12-12 Sat 10:00 +1h>"), "DONE", sunday); err == nil {
		t.Error("hour repeater accepted")
	}
}
