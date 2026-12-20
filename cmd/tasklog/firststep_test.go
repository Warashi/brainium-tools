package main

import (
	"strings"
	"testing"
)

func TestFirstStepHandsOneStepAtATime(t *testing.T) {
	c := newRepo(t)
	a := strings.TrimSpace(call(t, c, "本文 a\n", "capture", "-title", "a"))
	b := strings.TrimSpace(call(t, c, "本文\n", "capture", "-title", "b"))
	for _, id := range []string{a, b} {
		call(t, c, "", "set", id, "state=TODO", "prop:REPO=github.com/x/"+id)
		call(t, c, "", "move", id, "Next")
	}
	if got := call(t, c, "", "next"); !strings.HasPrefix(got, "status: candidate\nid: "+a+"\n") || !strings.HasSuffix(got, "\n本文 a\n") {
		t.Fatalf("next:\n%s", got)
	}
	call(t, c, "", "step", a, "a を開く")
	call(t, c, "", "step", b, "b を開く")
	if got := call(t, c, "", "current"); !strings.HasPrefix(got, "status: current\ncurrent_step: b を開く\nid: "+b+"\n") {
		t.Fatalf("current:\n%s", got)
	}
	if got := call(t, c, "", "done"); !strings.HasPrefix(got, "status: done\nid: "+b+"\n") {
		t.Fatalf("done:\n%s", got)
	}
	if got := call(t, c, "", "current"); got != "status: none\n" {
		t.Fatalf("current after done = %q", got)
	}
	inbox := call(t, c, "", "list", "inbox")
	if !strings.Contains(inbox, "\tb を開く\t") {
		t.Fatalf("the finished step is not captured:\n%s", inbox)
	}
	if got := call(t, c, "", "list"); strings.Contains(got, firstStep) {
		t.Fatalf("list shows the reserved ID:\n%s", got)
	}
}

func TestFirstStepClaudeMarksWorkingAndSkipsTheTask(t *testing.T) {
	c := newRepo(t)
	a := strings.TrimSpace(call(t, c, "本文\n", "capture", "-title", "a"))
	call(t, c, "", "set", a, "state=TODO", "list=Next")
	call(t, c, "", "step", a, "Claude に打つ")
	cc := *c
	cc.in, cc.out = strings.NewReader(""), &strings.Builder{}
	if err := execute(&cc, []string{"claude"}); err == nil || !strings.Contains(err.Error(), "prop:REPO") {
		t.Fatalf("claude without a repo: %v", err)
	}
	call(t, c, "", "set", a, "prop:REPO=github.com/x/a")
	call(t, c, "", "claude")
	if got := call(t, c, "", "show", a); !strings.Contains(got, "prop:WORKING: [2026-12-13 Sun 16:00]") {
		t.Fatalf("show:\n%s", got)
	}
	if got := call(t, c, "", "next"); got != "status: none\n" {
		t.Fatalf("next = %q", got)
	}
}

func TestFirstStepRaisesASomedayTaskToTheEndOfNext(t *testing.T) {
	c := newRepo(t)
	s := strings.TrimSpace(call(t, c, "本文\n", "capture", "-title", "s"))
	call(t, c, "", "set", s, "state=TODO")
	call(t, c, "", "move", s, "Someday")
	if got := call(t, c, "", "next"); !strings.HasPrefix(got, "status: need-repo\nid: "+s+"\nlist: Next\n") {
		t.Fatalf("next:\n%s", got)
	}
}

func TestFirstStepRepeatingTaskIsNotCaptured(t *testing.T) {
	c := newRepo(t)
	r := strings.TrimSpace(call(t, c, "本文\n", "capture", "-title", "r"))
	call(t, c, "", "set", r, "state=TODO", "list=Next", "scheduled=<2026-12-12 Sat ++1w>")
	call(t, c, "", "step", r, "回す")
	call(t, c, "", "done")
	if got := call(t, c, "", "list", "inbox"); got != "" {
		t.Fatalf("inbox = %q", got)
	}
}
