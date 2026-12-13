package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 13, 16, 0, 0, 0, time.FixedZone("JST", 9*3600))

func newRepo(t *testing.T, replica string) *context {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git が PATH に無い")
	}
	n := 0
	c := &context{root: t.TempDir(), now: func() time.Time { return now }, newID: func() string { n++; return fmt.Sprintf("id-%d", n) }}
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
	if replica != "" {
		if _, err := c.git("config", "tasklog.replica", replica); err != nil {
			t.Fatal(err)
		}
	}
	return c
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

func TestCaptureSetAndShowRoundTripThroughCommits(t *testing.T) {
	c := newRepo(t, "athena")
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
}

func TestListOrdersByListThenOrder(t *testing.T) {
	c := newRepo(t, "athena")
	a := strings.TrimSpace(call(t, c, "", "capture", "-title", "a"))
	b := strings.TrimSpace(call(t, c, "", "capture", "-title", "b"))
	call(t, c, "", "set", a, "list=Next", "order=2", "state=TODO")
	call(t, c, "", "set", b, "list=Next", "order=1", "state=WIP", "priority=A", "tag:x=t", "tag:a=t")
	got := call(t, c, "", "list", "Next")
	want := b + "\tNext\tWIP\tA\tb\ta x\n" + a + "\tNext\tTODO\t\ta\t\n"
	if got != want {
		t.Fatalf("list =\n%q\nwant\n%q", got, want)
	}
}

func TestImportOrgWritesOnceAndCommits(t *testing.T) {
	c := newRepo(t, "")
	src := "#+todo: TODO | DONE\n* Next\n** TODO a\n:PROPERTIES:\n:ID:       t-a\n:CAPTURED: [2026-12-01 Tue 09:00]\n:END:\n"
	for name, s := range map[string]string{"tasks.org": src, "inbox.org": "", "tasks.org_archive": ""} {
		if err := os.WriteFile(filepath.Join(c.root, name), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got := call(t, c, "", "import-org"); got != "5 events, 1 tasks, 1 files\n" {
		t.Fatalf("import-org = %q", got)
	}
	if st, _ := c.git("status", "--porcelain", "tasks"); st != "" {
		t.Fatalf("uncommitted: %s", st)
	}
	if got := call(t, c, "", "list"); got != "t-a\tNext\tTODO\t\ta\t\n" {
		t.Fatalf("list = %q", got)
	}
	cc := *c
	cc.in, cc.out = strings.NewReader(""), &strings.Builder{}
	if err := execute(&cc, []string{"import-org"}); err == nil {
		t.Fatal("second import accepted")
	}
}

func TestWritesNeedAReplicaName(t *testing.T) {
	c := newRepo(t, "")
	c.in, c.out = strings.NewReader(""), &strings.Builder{}
	if err := execute(c, []string{"capture", "-title", "x"}); err == nil || !strings.Contains(err.Error(), "tasklog.replica") {
		t.Fatalf("err = %v", err)
	}
}

func TestSetRejectsUnknownKeysAndTasks(t *testing.T) {
	c := newRepo(t, "athena")
	id := strings.TrimSpace(call(t, c, "", "capture", "-title", "a"))
	for _, args := range [][]string{{"set", id, "color=red"}, {"set", "nope", "state=TODO"}, {"set", id, "tag:a b=t"}} {
		cc := *c
		cc.in, cc.out = strings.NewReader(""), &strings.Builder{}
		if err := execute(&cc, args); err == nil {
			t.Errorf("%v accepted", args)
		}
	}
}

func TestConcurrentWritersInOneTreeAllCommit(t *testing.T) {
	c := newRepo(t, "athena")
	id := strings.TrimSpace(call(t, c, "", "capture", "-title", "a"))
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
