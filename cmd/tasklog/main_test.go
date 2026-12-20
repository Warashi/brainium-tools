package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Warashi/brainium-tools/internal/tasklog"
)

var now = time.Date(2026, 12, 13, 16, 0, 0, 0, time.FixedZone("JST", 9*3600))

func newRepo(t *testing.T) *context {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git が PATH に無い")
	}
	var n atomic.Int64
	c := &context{root: t.TempDir(), now: func() time.Time { return now }, newID: func() string { return fmt.Sprintf("id-%d", n.Add(1)) }}
	for _, args := range [][]string{
		{"init", "-q"},
		{"config", "user.name", "t"},
		{"config", "user.email", "t@example.com"},
		{"config", "commit.gpgsign", "false"},
		{"commit", "-q", "--allow-empty", "-m", "init"},
	} {
		if _, err := c.git(args...); err != nil {
			t.Fatal(err)
		}
	}
	return c
}

// cloneRepo は a を h.root に clone し、コミットできるよう名前を設定する。
func cloneRepo(t *testing.T, a, h *context) {
	t.Helper()
	if out, err := exec.Command("git", "clone", "-q", a.root, h.root).CombinedOutput(); err != nil {
		t.Fatalf("clone: %v: %s", err, out)
	}
	for _, args := range [][]string{{"config", "user.name", "t"}, {"config", "user.email", "t@example.com"}, {"config", "commit.gpgsign", "false"}} {
		if _, err := h.git(args...); err != nil {
			t.Fatal(err)
		}
	}
}

func call(t *testing.T, c *context, stdin string, args ...string) string {
	t.Helper()
	var out strings.Builder
	cc := *c
	cc.in, cc.out = strings.NewReader(stdin), &out
	if err := execute(&cc, args); err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	return out.String()
}

func TestSetWritesADeadline(t *testing.T) {
	c := newRepo(t)
	id := strings.TrimSpace(call(t, c, "本文\n", "capture", "-title", "申請する"))
	call(t, c, "", "set", id, "deadline=<2026-12-20 Sun -3d>")
	if got := call(t, c, "", "show", id); !strings.Contains(got, "\ndeadline: <2026-12-20 Sun -3d>\n") {
		t.Fatalf("show =\n%s\nwant a deadline line", got)
	}
}

func TestCaptureSetAndShowRoundTripThroughCommits(t *testing.T) {
	c := newRepo(t)
	id := strings.TrimSpace(call(t, c, "本文\n", "capture", "-title", "記事を書く"))
	call(t, c, "", "set", id, "list=Next", "state=TODO", "tag:weekend=t")
	call(t, c, "書き換えた本文\n", "set", id, "body=-")
	got := call(t, c, "", "show", id)
	want := "id: id-1\nlist: Next\nprop:CAPTURED: [2026-12-13 Sun 16:00]\nstate: TODO\ntag:weekend: t\ntitle: 記事を書く\n\n書き換えた本文\n"
	if got != want {
		t.Fatalf("show =\n%s\nwant\n%s", got, want)
	}
	if st, _ := c.git("status", "--porcelain"); st != "" {
		t.Fatalf("uncommitted changes remain: %s", st)
	}
	if n, _ := c.git("rev-list", "--count", "HEAD"); n != "4" {
		t.Fatalf("commits = %s, want init + 3", n)
	}
	if attr, _ := c.git("check-attr", "merge", "--", "tasks/events/2026-W50.jsonl"); !strings.HasSuffix(attr, ": merge: union") {
		t.Fatalf("check-attr = %q", attr)
	}
}

func TestTwoClonesMergeTheirCapturesWithoutConflict(t *testing.T) {
	a := newRepo(t)
	h := *a
	h.root = t.TempDir()
	cloneRepo(t, a, &h)
	ida := strings.TrimSpace(call(t, a, "本文\n", "capture", "-title", "athena の"))
	call(t, a, "", "set", ida, "state=TODO")
	idh := strings.TrimSpace(call(t, &h, "本文\n", "capture", "-title", "hestia の"))
	for _, args := range [][]string{{"fetch", "-q", h.root, "HEAD:refs/heads/hestia"}, {"merge", "-q", "--no-edit", "hestia"}} {
		if _, err := a.git(args...); err != nil {
			t.Fatal(err)
		}
	}
	got := call(t, a, "", "list")
	for _, id := range []string{ida, idh} {
		if !strings.Contains(got, id) {
			t.Fatalf("list lacks %s:\n%s", id, got)
		}
	}
}

func TestCaptureWaitsForAnotherGitHoldingTheIndex(t *testing.T) {
	c := newRepo(t)
	c.lockWait = 5 * time.Second
	lock := filepath.Join(c.root, ".git", "index.lock")
	if err := os.WriteFile(lock, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	go func() { time.Sleep(300 * time.Millisecond); os.Remove(lock) }()
	call(t, c, "本文\n", "capture", "-title", "a")
	if st, _ := c.git("status", "--porcelain"); st != "" {
		t.Fatalf("uncommitted changes remain: %s", st)
	}
}

func TestWritesCommitAlongsideAnotherGitCommittingNotes(t *testing.T) {
	c := newRepo(t)
	c.lockWait = 10 * time.Second
	var wg sync.WaitGroup
	wg.Go(func() {
		for i := range 10 {
			name := fmt.Sprintf("note%d.org", i)
			os.WriteFile(filepath.Join(c.root, name), []byte("x\n"), 0o644)
			for _, args := range [][]string{{"add", "--", name}, {"commit", "-q", "-m", name, "--", name}} {
				deadline := time.Now().Add(10 * time.Second)
				for {
					_, err := c.git(args...)
					if err == nil {
						break
					}
					if time.Now().After(deadline) {
						t.Errorf("outside git: %v", err)
						return
					}
					time.Sleep(10 * time.Millisecond)
				}
			}
		}
	})
	for range 10 {
		wg.Go(func() { call(t, c, "本文\n", "capture", "-title", "a") })
	}
	wg.Wait()
	if st, _ := c.git("status", "--porcelain"); st != "" {
		t.Fatalf("uncommitted changes remain: %s", st)
	}
	if n, _ := c.git("rev-list", "--count", "HEAD"); n != "21" {
		l, _ := c.git("log", "--stat", "--format=%s")
		t.Fatalf("commits = %s, want init + 10 notes + 10 captures\n%s", n, l)
	}
}

func TestCaptureRefusesABodyThatIsEmptyOrOnlySpace(t *testing.T) {
	c := newRepo(t)
	for _, stdin := range []string{"", " \n\t\n"} {
		var out strings.Builder
		cc := *c
		cc.in, cc.out = strings.NewReader(stdin), &out
		if err := execute(&cc, []string{"capture", "-title", "a"}); err == nil || out.String() != "" {
			t.Errorf("stdin %q: err = %v, out = %q", stdin, err, out.String())
		}
	}
	if n, _ := c.git("rev-list", "--count", "HEAD"); n != "1" {
		t.Errorf("commits = %s, want only init", n)
	}
	if st, _ := c.git("status", "--porcelain"); st != "" {
		t.Errorf("something was written: %s", st)
	}
}

func TestCaptureStillPrintsTheIDWhenTheCommitFails(t *testing.T) {
	c := newRepo(t)
	lock := filepath.Join(c.root, ".git", "index.lock")
	if err := os.WriteFile(lock, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	cc := *c
	cc.in, cc.out = strings.NewReader("本文\n"), &out
	err := execute(&cc, []string{"capture", "-title", "a"})
	var uncommitted *tasklog.UncommittedError
	if !errors.As(err, &uncommitted) || strings.TrimSpace(out.String()) != "id-1" {
		t.Fatalf("err = %v, out = %q", err, out.String())
	}
	// 次の書き込みのコミットが、残った行も一緒に入れる
	os.Remove(lock)
	call(t, c, "", "set", "id-1", "state=TODO")
	if st, _ := c.git("status", "--porcelain"); st != "" {
		t.Fatalf("uncommitted changes remain: %s", st)
	}
	if got := call(t, c, "", "list"); got != "id-1\tinbox\tTODO\t\ta\t\n" {
		t.Fatalf("list = %q", got)
	}
}

func TestCapturesInBothClonesSurviveCherryPickAndRebase(t *testing.T) {
	// 両方の clone が同じ週のファイルを新しく作る(週の初め)
	for _, carry := range [][]string{{"cherry-pick", "hestia"}, {"rebase", "-q", "hestia"}} {
		t.Run(carry[0], func(t *testing.T) {
			a := newRepo(t)
			h := *a
			h.root = t.TempDir()
			cloneRepo(t, a, &h)
			ida := strings.TrimSpace(call(t, a, "本文\n", "capture", "-title", "athena の"))
			idh := strings.TrimSpace(call(t, &h, "本文\n", "capture", "-title", "hestia の"))
			for _, args := range [][]string{{"fetch", "-q", h.root, "HEAD:refs/heads/hestia"}, carry} {
				if _, err := a.git(args...); err != nil {
					t.Fatal(err)
				}
			}
			got := call(t, a, "", "list")
			for _, id := range []string{ida, idh} {
				if !strings.Contains(got, id) {
					t.Fatalf("list lacks %s:\n%s", id, got)
				}
			}
		})
	}
}

func TestALineLeftUncommittedInLastWeekIsCommittedByTheNextWrite(t *testing.T) {
	c := newRepo(t)
	lock := filepath.Join(c.root, ".git", "index.lock")
	os.WriteFile(lock, nil, 0o644)
	cc := *c
	cc.in, cc.out = strings.NewReader("本文\n"), &strings.Builder{}
	if err := execute(&cc, []string{"capture", "-title", "a"}); err == nil {
		t.Fatal("commit succeeded while the index was locked")
	}
	os.Remove(lock)
	c.now = func() time.Time { return now.AddDate(0, 0, 7) }
	call(t, c, "本文\n", "capture", "-title", "b")
	if st, _ := c.git("status", "--porcelain"); st != "" {
		t.Fatalf("uncommitted changes remain: %s", st)
	}
}

func TestListOrdersByListThenOrder(t *testing.T) {
	c := newRepo(t)
	a := strings.TrimSpace(call(t, c, "本文\n", "capture", "-title", "a"))
	b := strings.TrimSpace(call(t, c, "本文\n", "capture", "-title", "b"))
	call(t, c, "", "set", a, "list=Next", "order=2", "state=TODO")
	call(t, c, "", "set", b, "list=Next", "order=1", "state=WIP", "priority=A", "tag:x=t", "tag:a=t")
	got := call(t, c, "", "list", "Next")
	want := b + "\tNext\tWIP\tA\tb\ta x\n" + a + "\tNext\tTODO\t\ta\t\n"
	if got != want {
		t.Fatalf("list =\n%q\nwant\n%q", got, want)
	}
}

func TestSetRejectsUnknownKeysAndTasks(t *testing.T) {
	c := newRepo(t)
	id := strings.TrimSpace(call(t, c, "本文\n", "capture", "-title", "a"))
	for _, args := range [][]string{{"set", id, "color=red"}, {"set", "nope", "state=TODO"}, {"set", id, "tag:a b=t"}} {
		cc := *c
		cc.in, cc.out = strings.NewReader(""), &strings.Builder{}
		if err := execute(&cc, args); err == nil {
			t.Errorf("%v accepted", args)
		}
	}
}

func TestSetKeepsTheBodyWhenStandardInputIsEmpty(t *testing.T) {
	c := newRepo(t)
	id := strings.TrimSpace(call(t, c, "本文\n", "capture", "-title", "a"))
	for _, stdin := range []string{"", "\n"} {
		cc := *c
		cc.in, cc.out = strings.NewReader(stdin), &strings.Builder{}
		if err := execute(&cc, []string{"set", id, "state=TODO", "body=-"}); err == nil {
			t.Errorf("body=- accepted the standard input %q", stdin)
		}
	}
	if got := call(t, c, "", "show", id); !strings.HasSuffix(got, "\n\n本文\n") || strings.Contains(got, "state:") {
		t.Fatalf("show =\n%s\nwant the body kept and no state written", got)
	}
}

func TestSetWritesADashToKeysOtherThanTheBody(t *testing.T) {
	c := newRepo(t)
	id := strings.TrimSpace(call(t, c, "本文\n", "capture", "-title", "a"))
	call(t, c, "", "set", id, "prop:REPO=-")
	if got := call(t, c, "", "show", id); !strings.Contains(got, "\nprop:REPO: -\n") {
		t.Fatalf("show =\n%s\nwant prop:REPO: -", got)
	}
}

func TestConcurrentWritersInOneTreeAllCommit(t *testing.T) {
	c := newRepo(t)
	id := strings.TrimSpace(call(t, c, "本文\n", "capture", "-title", "a"))
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() { call(t, c, "", "set", id, fmt.Sprintf("prop:N%d=%d", i, i)) })
	}
	wg.Wait()
	if st, _ := c.git("status", "--porcelain"); st != "" {
		t.Fatalf("uncommitted changes remain: %s", st)
	}
	out := call(t, c, "", "show", id)
	for i := range 8 {
		if !strings.Contains(out, fmt.Sprintf("prop:N%d: %d", i, i)) {
			t.Fatalf("write %d lost:\n%s", i, out)
		}
	}
}
