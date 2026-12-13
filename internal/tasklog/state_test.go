package tasklog_test

import (
	"math/rand/v2"
	"reflect"
	"testing"

	"github.com/Warashi/brainium-tools/internal/tasklog"
)

func ev(task, key, value string, wall int64, count int, replica string) tasklog.Event {
	return tasklog.Event{Task: task, Key: key, Value: value, Clock: tasklog.Clock{Wall: wall, Count: count, Replica: replica}}
}

func TestFoldTakesTheLatestWriteForEachKey(t *testing.T) {
	got := tasklog.Fold([]tasklog.Event{
		ev("a", "state", "TODO", 1, 0, "athena"),
		ev("a", "state", "DONE", 2, 0, "athena"),
		ev("a", "title", "x", 1, 0, "hestia"),
	})
	want := map[string]string{"state": "DONE", "title": "x"}
	if !reflect.DeepEqual(got["a"].Fields, want) {
		t.Fatalf("got %v, want %v", got["a"].Fields, want)
	}
}

func TestFoldBreaksClockTiesByCountThenReplica(t *testing.T) {
	got := tasklog.Fold([]tasklog.Event{
		ev("a", "state", "DONE", 5, 1, "athena"),
		ev("a", "state", "WIP", 5, 0, "hestia"),
		ev("a", "body", "from hestia", 5, 0, "hestia"),
		ev("a", "body", "from athena", 5, 0, "athena"),
	})
	if s := got["a"].Fields["state"]; s != "DONE" {
		t.Errorf("state = %q, want the higher count to win", s)
	}
	if b := got["a"].Fields["body"]; b != "from hestia" {
		t.Errorf("body = %q, want the later replica name to win an exact tie", b)
	}
}

func TestFoldDropsKeysSetToEmpty(t *testing.T) {
	got := tasklog.Fold([]tasklog.Event{
		ev("a", "tag:weekend", "t", 1, 0, "athena"),
		ev("a", "tag:weekend", "", 2, 0, "hestia"),
	})
	if _, ok := got["a"].Fields["tag:weekend"]; ok {
		t.Fatalf("tag:weekend remains: %v", got["a"].Fields)
	}
}

func TestFoldConvergesInAnyOrder(t *testing.T) {
	var events []tasklog.Event
	for i := range 200 {
		replica := []string{"athena", "hestia"}[i%2]
		events = append(events, ev([]string{"a", "b", "c"}[i%3], []string{"state", "body", "tag:x"}[i%5%3], string(rune('a'+i%26)), int64(i/4), i%3, replica))
	}
	want := tasklog.Fold(events)
	r := rand.New(rand.NewPCG(1, 2))
	for range 20 {
		shuffled := append([]tasklog.Event(nil), events...)
		r.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
		if got := tasklog.Fold(shuffled); !reflect.DeepEqual(got, want) {
			t.Fatalf("fold differs by order")
		}
	}
}

func TestFoldIgnoresDuplicatedEvents(t *testing.T) {
	e := []tasklog.Event{ev("a", "state", "TODO", 1, 0, "athena"), ev("a", "state", "DONE", 2, 0, "athena")}
	if got, want := tasklog.Fold(append(e, e...)), tasklog.Fold(e); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
