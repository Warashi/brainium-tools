package tasklog_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"

	"github.com/Warashi/brainium-tools/internal/tasklog"
)

func TestOpenViewMatchesAFullFoldAcrossIncrementalLoads(t *testing.T) {
	root := t.TempDir()
	cache := filepath.Join(t.TempDir(), "view.json")
	log := tasklog.Log{Root: root}
	mustAppend(t, log, "a", "state", "TODO")
	if _, err := tasklog.OpenView(cache, log); err != nil {
		t.Fatal(err)
	}
	mustAppend(t, log, "a", "state", "DONE")
	mustAppend(t, log, "b", "title", "x")
	v, err := tasklog.OpenView(cache, log)
	if err != nil {
		t.Fatal(err)
	}
	all, _ := log.ReadAll()
	if want := tasklog.Fold(all); !reflect.DeepEqual(v.Tasks, want) {
		t.Fatalf("view %v, want %v", v.Tasks, want)
	}
	if v.Seen.Wall == 0 {
		t.Fatalf("seen clock is not tracked: %v", v.Seen)
	}
}

func TestOpenViewPicksUpLinesAUnionMergeInsertedBeforeTheEnd(t *testing.T) {
	root := t.TempDir()
	cache := filepath.Join(t.TempDir(), "view.json")
	log := tasklog.Log{Root: root}
	path := mustAppend(t, log, "a", "state", "TODO")
	mustAppend(t, log, "a", "title", "x")
	if _, err := tasklog.OpenView(cache, log); err != nil {
		t.Fatal(err)
	}
	// もう一方の clone の行が、こちらの 2 行の間に入った
	b, _ := os.ReadFile(path)
	first := indexAfterFirstLine(b)
	theirs := `{"t":"a","k":"state","v":"DONE","w":` + strconv.FormatInt(dec.UnixMilli()+1000, 10) + `,"c":0}` + "\n"
	os.WriteFile(path, append(append(append([]byte{}, b[:first]...), theirs...), b[first:]...), 0o644)
	v, err := tasklog.OpenView(cache, log)
	if err != nil {
		t.Fatal(err)
	}
	if s := v.Tasks["a"].Fields["state"]; s != "DONE" {
		t.Fatalf("state = %q, want the merged line", s)
	}
}

func TestOpenViewRebuildsWhenALogShrinks(t *testing.T) {
	root := t.TempDir()
	cache := filepath.Join(t.TempDir(), "view.json")
	log := tasklog.Log{Root: root}
	path := mustAppend(t, log, "a", "state", "TODO")
	mustAppend(t, log, "a", "state", "DONE")
	if _, err := tasklog.OpenView(cache, log); err != nil {
		t.Fatal(err)
	}
	// 古いコミットへの checkout でログが短くなった
	b, _ := os.ReadFile(path)
	os.WriteFile(path, b[:indexAfterFirstLine(b)], 0o644)
	v, err := tasklog.OpenView(cache, log)
	if err != nil {
		t.Fatal(err)
	}
	if s := v.Tasks["a"].Fields["state"]; s != "TODO" {
		t.Fatalf("state = %q, want TODO after the rebuild", s)
	}
}

func TestOpenViewIgnoresABrokenCache(t *testing.T) {
	cache := filepath.Join(t.TempDir(), "view.json")
	os.WriteFile(cache, []byte("{"), 0o644)
	log := tasklog.Log{Root: t.TempDir()}
	mustAppend(t, log, "a", "state", "TODO")
	v, err := tasklog.OpenView(cache, log)
	if err != nil || v.Tasks["a"].Fields["state"] != "TODO" {
		t.Fatalf("view = %v, err = %v", v, err)
	}
}

func indexAfterFirstLine(b []byte) int {
	for i, c := range b {
		if c == '\n' {
			return i + 1
		}
	}
	return len(b)
}
