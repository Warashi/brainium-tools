package tasklog_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Warashi/brainium-tools/internal/tasklog"
)

func TestOpenViewMatchesAFullFoldAcrossIncrementalLoads(t *testing.T) {
	root := t.TempDir()
	cache := filepath.Join(t.TempDir(), "view.json")
	a, h := tasklog.Log{Root: root, Replica: "athena"}, tasklog.Log{Root: root, Replica: "hestia"}
	mustAppend(t, a, "a", "state", "TODO")
	if _, err := tasklog.OpenView(cache, a); err != nil {
		t.Fatal(err)
	}
	mustAppend(t, h, "a", "state", "DONE")
	mustAppend(t, a, "b", "title", "x")
	v, err := tasklog.OpenView(cache, a)
	if err != nil {
		t.Fatal(err)
	}
	all, _, _ := a.Scan(nil)
	want := tasklog.Fold(all)
	if !reflect.DeepEqual(v.Tasks, want) {
		t.Fatalf("view %v, want %v", v.Tasks, want)
	}
	if v.Seen.Replica == "" {
		t.Fatalf("seen clock is not tracked: %v", v.Seen)
	}
}

func TestOpenViewRebuildsWhenALogShrinks(t *testing.T) {
	root := t.TempDir()
	cache := filepath.Join(t.TempDir(), "view.json")
	a := tasklog.Log{Root: root, Replica: "athena"}
	path := mustAppend(t, a, "a", "state", "TODO")
	mustAppend(t, a, "a", "state", "DONE")
	if _, err := tasklog.OpenView(cache, a); err != nil {
		t.Fatal(err)
	}
	// 古いコミットへの checkout でログが短くなった
	b, _ := os.ReadFile(path)
	os.WriteFile(path, b[:indexAfterFirstLine(b)], 0o644)
	v, err := tasklog.OpenView(cache, a)
	if err != nil {
		t.Fatal(err)
	}
	if s := v.Tasks["a"].Fields["state"]; s != "TODO" {
		t.Fatalf("state = %q, want TODO after the rebuild", s)
	}
}

func TestOpenViewIgnoresABrokenCache(t *testing.T) {
	root := t.TempDir()
	cache := filepath.Join(t.TempDir(), "view.json")
	os.WriteFile(cache, []byte("{"), 0o644)
	a := tasklog.Log{Root: root, Replica: "athena"}
	mustAppend(t, a, "a", "state", "TODO")
	v, err := tasklog.OpenView(cache, a)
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
