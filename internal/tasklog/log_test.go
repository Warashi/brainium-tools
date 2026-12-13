package tasklog_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Warashi/brainium-tools/internal/tasklog"
)

var dec = time.Date(2026, 12, 13, 7, 0, 0, 0, time.UTC)

func TestAppendWritesToTheReplicaWeekFile(t *testing.T) {
	root := t.TempDir()
	log := tasklog.Log{Root: root, Replica: "athena"}
	path, err := log.Append(dec, tasklog.Clock{}, []tasklog.Write{{Task: "a", Key: "state", Value: "TODO"}})
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(root, "tasks", "events", "athena", "2026-W50.jsonl"); path != want {
		t.Fatalf("path = %s, want %s", path, want)
	}
	b, _ := os.ReadFile(path)
	if want := `{"t":"a","k":"state","v":"TODO","w":` + strconv.FormatInt(dec.UnixMilli(), 10) + `,"c":0,"r":"athena"}` + "\n"; string(b) != want {
		t.Fatalf("file = %q, want %q", b, want)
	}
}

func TestAppendOrdersAfterTheLastWriteAndTheSeenClock(t *testing.T) {
	log := tasklog.Log{Root: t.TempDir(), Replica: "athena"}
	seen := tasklog.Clock{Wall: dec.UnixMilli() + 500, Count: 3, Replica: "hestia"}
	if _, err := log.Append(dec, seen, []tasklog.Write{{Task: "a", Key: "state", Value: "TODO"}, {Task: "a", Key: "title", Value: "x"}}); err != nil {
		t.Fatal(err)
	}
	// 時計が戻っても前の書き込みより後になる
	if _, err := log.Append(dec.Add(-time.Hour), tasklog.Clock{}, []tasklog.Write{{Task: "a", Key: "state", Value: "DONE"}}); err != nil {
		t.Fatal(err)
	}
	events, _, err := log.Scan(nil)
	if err != nil {
		t.Fatal(err)
	}
	var clocks []tasklog.Clock
	for _, e := range events {
		clocks = append(clocks, e.Clock)
	}
	w := seen.Wall
	want := []tasklog.Clock{{Wall: w, Count: 4, Replica: "athena"}, {Wall: w, Count: 5, Replica: "athena"}, {Wall: w, Count: 6, Replica: "athena"}}
	if !reflect.DeepEqual(clocks, want) {
		t.Fatalf("clocks = %v, want %v", clocks, want)
	}
}

func TestScanReadsAllReplicasAndResumesFromOffsets(t *testing.T) {
	root := t.TempDir()
	a, h := tasklog.Log{Root: root, Replica: "athena"}, tasklog.Log{Root: root, Replica: "hestia"}
	mustAppend(t, a, "a", "state", "TODO")
	mustAppend(t, h, "b", "state", "TODO")
	events, offsets, err := a.Scan(nil)
	if err != nil || len(events) != 2 {
		t.Fatalf("events = %v, err = %v", events, err)
	}
	mustAppend(t, h, "b", "state", "DONE")
	events, _, err = a.Scan(offsets)
	if err != nil || len(events) != 1 || events[0].Value != "DONE" {
		t.Fatalf("resumed events = %v, err = %v", events, err)
	}
}

func TestScanLeavesAnUnterminatedLineForLater(t *testing.T) {
	root := t.TempDir()
	log := tasklog.Log{Root: root, Replica: "athena"}
	path := mustAppend(t, log, "a", "state", "TODO")
	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString(`{"t":"a","k":"st`)
	f.Close()
	events, offsets, err := log.Scan(nil)
	if err != nil || len(events) != 1 {
		t.Fatalf("events = %v, err = %v", events, err)
	}
	if fi, _ := os.Stat(path); offsets[path] >= fi.Size() {
		t.Fatalf("offset %d passed the unterminated line", offsets[path])
	}
}

func TestAppendDropsATornLineLeftByACrashedWriter(t *testing.T) {
	log := tasklog.Log{Root: t.TempDir(), Replica: "athena"}
	path := mustAppend(t, log, "a", "state", "TODO")
	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString(`{"t":"a","k":"st`)
	f.Close()
	mustAppend(t, log, "a", "state", "DONE")
	events, _, err := log.Scan(nil)
	if err != nil || len(events) != 2 || events[1].Value != "DONE" {
		t.Fatalf("events = %v, err = %v", events, err)
	}
}

func TestAppendCommitsTheFileWhileHoldingTheLock(t *testing.T) {
	// flock は race detector から見えないので、重なりは atomic で数える
	var inside, committed atomic.Int32
	log := tasklog.Log{Root: t.TempDir(), Replica: "athena", Commit: func(string) error {
		if inside.Add(1) != 1 {
			t.Error("commits overlapped")
		}
		time.Sleep(time.Millisecond)
		committed.Add(1)
		inside.Add(-1)
		return nil
	}}
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() { mustAppend(t, log, "a", "state", "TODO") })
	}
	wg.Wait()
	if n := committed.Load(); n != 5 {
		t.Fatalf("committed %d times", n)
	}
}

func TestConcurrentAppendsKeepWholeLines(t *testing.T) {
	log := tasklog.Log{Root: t.TempDir(), Replica: "athena"}
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() { mustAppend(t, log, "a", "body", "x") })
	}
	wg.Wait()
	events, _, err := log.Scan(nil)
	if err != nil || len(events) != 20 {
		t.Fatalf("events = %d, err = %v", len(events), err)
	}
}

func TestAppendRejectsReplicaNamesThatAreNotPathSegments(t *testing.T) {
	for _, r := range []string{"", "../x", "a/b", "A"} {
		if _, err := (tasklog.Log{Root: t.TempDir(), Replica: r}).Append(dec, tasklog.Clock{}, nil); err == nil {
			t.Errorf("replica %q accepted", r)
		}
	}
}

func mustAppend(t *testing.T, log tasklog.Log, task, key, value string) string {
	t.Helper()
	path, err := log.Append(dec, tasklog.Clock{}, []tasklog.Write{{Task: task, Key: key, Value: value}})
	if err != nil {
		t.Error(err)
	}
	return path
}
