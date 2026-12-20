package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Warashi/brainium-tools/internal/orgedit"
)

const journalPath = "journal/2026/2026-11-16.org"

const journal = `:PROPERTIES:
:ID:       file-1116
:END:
#+title: 2026-11-16

* 作業
:PROPERTIES:
:ID:       entry
:END:

本文。
`

func newContext(t *testing.T) (*context, *strings.Builder) {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, filepath.Dir(journalPath)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, journalPath), []byte(journal), 0o644); err != nil {
		t.Fatal(err)
	}
	out := &strings.Builder{}
	env := orgedit.Env{
		Now:   time.Date(2026, 11, 16, 21, 8, 0, 0, time.UTC),
		NewID: func() string { return "new-id" },
	}
	return &context{root: root, env: env, out: out}, out
}

func read(t *testing.T, c *context) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(c.root, journalPath))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestSetsPropertiesAndTagsOfAHeading(t *testing.T) {
	c, out := newContext(t)
	for _, args := range [][]string{
		{"set-property", "entry", "WORKING", "x"},
		{"set-property", "entry", "REPO", "-"},
		{"delete-property", "entry", "WORKING"},
		{"set-tags", "entry", "handoff"},
	} {
		if err := execute(c, args); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
	if want := strings.Repeat(journalPath+"\n", 4); out.String() != want {
		t.Errorf("出力 = %q, want %q", out.String(), want)
	}
	// 表示幅 6 の見出しの後ろに、:handoff: の右端が 77 桁になるだけ空ける
	heading := "* 作業" + strings.Repeat(" ", 77-6-len(":handoff:")) + ":handoff:\n"
	want := strings.Replace(journal, "* 作業\n", heading, 1)
	want = strings.Replace(want, ":ID:       entry\n", ":ID:       entry\n:REPO:     -\n", 1)
	if got := read(t, c); got != want {
		t.Errorf("%s:\n%s", journalPath, got)
	}
}

func TestSetsPropertiesOfAFile(t *testing.T) {
	c, out := newContext(t)
	for _, args := range [][]string{
		{"set-property", "file-1116", "STATUS", "stable"},
		{"set-property", "file-1116", "VERIFIED", "2026-11-16"},
		{"delete-property", "file-1116", "STATUS"},
	} {
		if err := execute(c, args); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
	if want := strings.Repeat(journalPath+"\n", 3); out.String() != want {
		t.Errorf("出力 = %q, want %q", out.String(), want)
	}
	want := strings.Replace(journal, ":ID:       file-1116\n", ":ID:       file-1116\n:VERIFIED: 2026-11-16\n", 1)
	if got := read(t, c); got != want {
		t.Errorf("%s:\n%s", journalPath, got)
	}
}

func TestFlagsMayFollowTheID(t *testing.T) {
	c, _ := newContext(t)
	if err := execute(c, []string{"set-property", "entry", "WORKING", "-now"}); err != nil {
		t.Fatal(err)
	}
	if got := read(t, c); !strings.Contains(got, ":WORKING:  [2026-11-16 Mon 21:08]") {
		t.Errorf("%s:\n%s", journalPath, got)
	}
}

func TestArgumentErrors(t *testing.T) {
	for _, args := range [][]string{
		{"nope"},
		{"set-property", "entry", "KEY"},
		{"set-property", "entry", "KEY", ""},
		{"delete-property", "entry"},
		{"set-tags"},
		{"set-tags", "entry", "a b"},
		{"set-tags", "file-1116", "handoff"},
	} {
		c, _ := newContext(t)
		if err := execute(c, args); err == nil {
			t.Errorf("%v: エラーにならない", args)
		}
	}
}

func TestHelpListsEveryCommand(t *testing.T) {
	c, out := newContext(t)
	if err := execute(c, []string{"help"}); err != nil {
		t.Fatal(err)
	}
	for name := range commands {
		if !strings.Contains(out.String(), "  "+name) {
			t.Errorf("help に %s が無い", name)
		}
	}
}

func TestRunInAnotherRepository(t *testing.T) {
	c, _ := newContext(t)
	if err := os.MkdirAll(filepath.Join(c.root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"-C", c.root, "set-property", "entry", "WORKING", "x"}); err != nil {
		t.Fatal(err)
	}
	if got := read(t, c); !strings.Contains(got, ":WORKING:  x") {
		t.Errorf("%s:\n%s", journalPath, got)
	}
}
