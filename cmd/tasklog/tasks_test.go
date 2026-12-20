package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Warashi/brainium-tools/internal/orglint"
)

func TestTodoClosesAndRepeats(t *testing.T) {
	c := newRepo(t)
	a := strings.TrimSpace(call(t, c, "本文\n", "capture", "-title", "a"))
	r := strings.TrimSpace(call(t, c, "本文\n", "capture", "-title", "r"))
	call(t, c, "", "set", r, "scheduled=<2026-12-12 Sat ++1w>", "state=TODO")
	call(t, c, "", "todo", a, "DONE")
	call(t, c, "", "todo", r, "DONE")
	if got := call(t, c, "", "show", a); !strings.Contains(got, "closed: [2026-12-13 Sun 16:00]\n") || !strings.Contains(got, "state: DONE\n") {
		t.Errorf("a:\n%s", got)
	}
	if got := call(t, c, "", "show", r); !strings.Contains(got, "scheduled: <2026-12-19 Sat ++1w>\n") || !strings.Contains(got, "state: TODO\n") {
		t.Errorf("r:\n%s", got)
	}
}

func TestMovePlacesAtTheEndOrBesideATask(t *testing.T) {
	c := newRepo(t)
	var ids []string
	for _, title := range []string{"a", "b", "c", "d"} {
		ids = append(ids, strings.TrimSpace(call(t, c, "本文\n", "capture", "-title", title)))
	}
	a, b, cc, d := ids[0], ids[1], ids[2], ids[3]
	call(t, c, "", "move", a, "Someday")
	call(t, c, "", "move", b, "Someday")
	call(t, c, "", "move", cc, "Someday", "-before", a)
	call(t, c, "", "move", d, "Someday", "-after", cc)
	var got []string
	for _, line := range strings.Split(strings.TrimSpace(call(t, c, "", "list", "Someday")), "\n") {
		got = append(got, strings.Split(line, "\t")[4])
	}
	if strings.Join(got, " ") != "c d a b" {
		t.Fatalf("Someday = %v, want c d a b", got)
	}
}

func TestMoveAndSetRejectUnknownLists(t *testing.T) {
	c := newRepo(t)
	a := strings.TrimSpace(call(t, c, "本文\n", "capture", "-title", "a"))
	for _, args := range [][]string{{"move", a, "Nxet"}, {"set", a, "list=Nxet"}} {
		cc := *c
		cc.in, cc.out = strings.NewReader(""), &strings.Builder{}
		if err := execute(&cc, args); err == nil {
			t.Errorf("%v accepted", args)
		}
	}
	call(t, c, "", "move", a, "discarded")
}

func TestJournalLeavesAnotherSessionsDraftAlone(t *testing.T) {
	c := newRepo(t)
	a := strings.TrimSpace(call(t, c, "本文\n", "capture", "-title", "a"))
	note := filepath.Join(c.root, "journal", "2026", "2026-12-13.org")
	os.MkdirAll(filepath.Dir(note), 0o755)
	os.WriteFile(note, []byte("書きかけ\n"), 0o644)
	cc := *c
	cc.in, cc.out = strings.NewReader(""), &strings.Builder{}
	if err := execute(&cc, []string{"journal", a}); err == nil {
		t.Fatal("journal wrote over an uncommitted daily note")
	}
	if b, _ := os.ReadFile(note); string(b) != "書きかけ\n" {
		t.Fatalf("daily note = %q", b)
	}
}

func TestJournalWritesTheEntryAsOrglintWrapsIt(t *testing.T) {
	c := newRepo(t)
	body := strings.Repeat("capture の本文を折り返さずに 1 行で書いた。", 6) + "\n"
	a := strings.TrimSpace(call(t, c, body, "capture", "-title", "a"))
	call(t, c, "", "journal", a)
	problems, err := orglint.Run(os.DirFS(c.root), "journal/2026/2026-12-13.org")
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("orglint: %v", problems)
	}
	if st, _ := c.git("status", "--porcelain"); st != "" {
		t.Fatalf("uncommitted changes remain: %s", st)
	}
	if n, _ := c.git("rev-list", "--count", "HEAD"); n != "3" {
		t.Fatalf("commits = %s, want init, capture and one refile", n)
	}
}

func TestWorkMarksTheTask(t *testing.T) {
	c := newRepo(t)
	a := strings.TrimSpace(call(t, c, "本文\n", "capture", "-title", "a"))
	call(t, c, "", "work", a)
	if got := call(t, c, "", "show", a); !strings.Contains(got, "prop:WORKING: [2026-12-13 Sun 16:00]\n") {
		t.Fatalf("show:\n%s", got)
	}
}

func TestJournalWritesTheEntryIntoTheDailyNote(t *testing.T) {
	c := newRepo(t)
	a := strings.TrimSpace(call(t, c, "今日のこと\n", "capture", "-title", "a"))
	call(t, c, "", "journal", a)
	b, err := os.ReadFile(filepath.Join(c.root, "journal", "2026", "2026-12-13.org"))
	if err != nil {
		t.Fatal(err)
	}
	want := "* a\n:PROPERTIES:\n:ID:       " + a + "\n:CAPTURED: [2026-12-13 Sun 16:00]\n:END:\n今日のこと\n"
	if !strings.HasSuffix(string(b), want) || !strings.Contains(string(b), "#+title: 2026-12-13\n") {
		t.Fatalf("daily note:\n%s", b)
	}
	if got := call(t, c, "", "list", "inbox"); got != "" {
		t.Fatalf("inbox still lists: %q", got)
	}
	if st, _ := c.git("status", "--porcelain"); st != "" {
		t.Fatalf("uncommitted changes remain: %s", st)
	}
	if n, _ := c.git("rev-list", "--count", "HEAD"); n != "3" {
		t.Fatalf("commits = %s, want init, capture and one refile", n)
	}
}
