package tasklog_test

import (
	"errors"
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

func TestAppendWritesToTheWeekFile(t *testing.T) {
	root := t.TempDir()
	path, err := tasklog.Log{Root: root}.Append(dec, tasklog.Clock{}, []tasklog.Write{{Task: "a", Key: "state", Value: "TODO"}})
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(root, "tasks", "events", "2026-W50.jsonl"); path != want {
		t.Fatalf("path = %s, want %s", path, want)
	}
	b, _ := os.ReadFile(path)
	if want := `{"t":"a","k":"state","v":"TODO","w":` + strconv.FormatInt(dec.UnixMilli(), 10) + `,"c":0}` + "\n"; string(b) != want {
		t.Fatalf("file = %q, want %q", b, want)
	}
}

func TestAppendPlacesUnionMergeAttributesAndCommitsThem(t *testing.T) {
	root := t.TempDir()
	var commits [][]string
	log := tasklog.Log{Root: root, Commit: func(paths ...string) error { commits = append(commits, paths); return nil }}
	mustAppend(t, log, "a", "state", "TODO")
	mustAppend(t, log, "a", "state", "DONE")
	attrs := filepath.Join(root, "tasks", "events", ".gitattributes")
	if b, _ := os.ReadFile(attrs); string(b) != tasklog.Attributes {
		t.Fatalf(".gitattributes = %q", b)
	}
	week := filepath.Join(root, "tasks", "events", "2026-W50.jsonl")
	if want := [][]string{{attrs, week}, {attrs, week}}; !reflect.DeepEqual(commits, want) {
		t.Fatalf("commits = %v, want %v", commits, want)
	}
}

func TestAppendOrdersAfterTheFileAndTheSeenClock(t *testing.T) {
	log := tasklog.Log{Root: t.TempDir()}
	seen := tasklog.Clock{Wall: dec.UnixMilli() + 500, Count: 3}
	if _, err := log.Append(dec, seen, []tasklog.Write{{Task: "a", Key: "state", Value: "TODO"}, {Task: "a", Key: "title", Value: "x"}}); err != nil {
		t.Fatal(err)
	}
	// 時計が戻っても、同じ週のファイルにある書き込みより後になる
	if _, err := log.Append(dec.Add(-time.Minute), tasklog.Clock{}, []tasklog.Write{{Task: "a", Key: "state", Value: "DONE"}}); err != nil {
		t.Fatal(err)
	}
	events, err := log.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var clocks []tasklog.Clock
	for _, e := range events {
		clocks = append(clocks, e.Clock)
	}
	w := seen.Wall
	if want := []tasklog.Clock{{Wall: w, Count: 4}, {Wall: w, Count: 5}, {Wall: w, Count: 6}}; !reflect.DeepEqual(clocks, want) {
		t.Fatalf("clocks = %v, want %v", clocks, want)
	}
}

func TestAppendOrdersAfterTheLatestClockEvenWhenAMergeReorderedLines(t *testing.T) {
	root := t.TempDir()
	log := tasklog.Log{Root: root}
	path := mustAppend(t, log, "a", "state", "TODO")
	// union merge で、時計の後の行が前に来た
	later := `{"t":"a","k":"state","v":"WIP","w":` + strconv.FormatInt(dec.UnixMilli()+1000, 10) + `,"c":0}` + "\n"
	b, _ := os.ReadFile(path)
	os.WriteFile(path, append([]byte(later), b...), 0o644)
	mustAppend(t, log, "a", "state", "DONE")
	events, _ := log.ReadAll()
	if got := tasklog.Fold(events)["a"].Fields["state"]; got != "DONE" {
		t.Fatalf("state = %q, want the new write to win", got)
	}
}

func TestReadFileLeavesAnUnterminatedLineForLater(t *testing.T) {
	path := mustAppend(t, tasklog.Log{Root: t.TempDir()}, "a", "state", "TODO")
	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString(`{"t":"a","k":"st`)
	f.Close()
	events, read, err := tasklog.ReadFile(path)
	if err != nil || len(events) != 1 {
		t.Fatalf("events = %v, err = %v", events, err)
	}
	if fi, _ := os.Stat(path); int64(len(read)) >= fi.Size() {
		t.Fatalf("read %d bytes, past the unterminated line", len(read))
	}
}

func TestAppendDropsATornLineLeftByACrashedWriter(t *testing.T) {
	log := tasklog.Log{Root: t.TempDir()}
	path := mustAppend(t, log, "a", "state", "TODO")
	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString(`{"t":"a","k":"st`)
	f.Close()
	mustAppend(t, log, "a", "state", "DONE")
	events, err := log.ReadAll()
	if err != nil || len(events) != 2 || events[1].Value != "DONE" {
		t.Fatalf("events = %v, err = %v", events, err)
	}
}

func TestAppendReportsALineWrittenButNotCommitted(t *testing.T) {
	log := tasklog.Log{Root: t.TempDir(), Commit: func(...string) error { return errors.New("index.lock") }}
	path, err := log.Append(dec, tasklog.Clock{}, []tasklog.Write{{Task: "a", Key: "state", Value: "TODO"}})
	var u *tasklog.UncommittedError
	if !errors.As(err, &u) || u.Path != path {
		t.Fatalf("err = %v, path = %s", err, path)
	}
	if events, _ := log.ReadAll(); len(events) != 1 {
		t.Fatalf("events = %v, want the line kept", events)
	}
}

func TestAppendCommitsTheFileWhileHoldingTheLock(t *testing.T) {
	// flock は race detector から見えないので、重なりは atomic で数える
	var inside, committed atomic.Int32
	log := tasklog.Log{Root: t.TempDir(), Commit: func(...string) error {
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
	log := tasklog.Log{Root: t.TempDir()}
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() { mustAppend(t, log, "a", "body", "x") })
	}
	wg.Wait()
	events, err := log.ReadAll()
	if err != nil || len(events) != 20 {
		t.Fatalf("events = %d, err = %v", len(events), err)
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
