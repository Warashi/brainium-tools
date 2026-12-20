package taskweb

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Warashi/brainium-tools/internal/tasklog"
)

func TestPagesListTasksAndShowOne(t *testing.T) {
	l := tasklog.Log{Root: t.TempDir()}
	now := time.Date(2026, 12, 13, 7, 0, 0, 0, time.UTC)
	if _, err := l.Append(now, tasklog.Clock{}, []tasklog.Write{
		{Task: "a", Key: "list", Value: "Next"}, {Task: "a", Key: "title", Value: "<記事>を書く"},
		{Task: "a", Key: "state", Value: "TODO"}, {Task: "a", Key: "tag:weekend", Value: "t"},
		{Task: "a", Key: "body", Value: "本文は [[id:b][済んだ task]] と [[id:none][無い task]]\nを指す。[[id:n1][ノート]] と [[id:j1][日誌]]"},
		{Task: "b", Key: "list", Value: "archive"}, {Task: "b", Key: "title", Value: "済んだ"},
	}); err != nil {
		t.Fatal(err)
	}
	for p, s := range map[string]string{
		"notes/a-note.org":            ":PROPERTIES:\n:ID:       n1\n:END:\n#+title: <ノート>\n\n[[id:a][task]] を指す\n",
		"journal/2026/2026-12-14.org": "* 出来事\n:PROPERTIES:\n:ID:       j1\n:END:\n",
	} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(l.Root, p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(l.Root, p), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h := Handler(l, nil)
	get := func(path string) (int, string) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec.Code, rec.Body.String()
	}
	code, body := get("/")
	if code != 200 || !strings.Contains(body, `<a href="/task/a">&lt;記事&gt;を書く</a>`) || !strings.Contains(body, ":weekend:") || strings.Contains(body, "済んだ") {
		t.Fatalf("index %d:\n%s", code, body)
	}
	code, body = get("/task/a")
	if code != 200 || !strings.Contains(body, `<p>本文は <a href="/task/b">済んだ task</a> と 無い task を指す。<a href="/file/notes/a-note.org">ノート</a> と <a href="/file/journal/2026/2026-12-14.org#j1">日誌</a></p>`) || !strings.Contains(body, "<td>TODO</td>") || !strings.Contains(body, `<div class="detail"><table>`) {
		t.Fatalf("task %d:\n%s", code, body)
	}
	if code, _ := get("/task/none"); code != 404 {
		t.Fatalf("missing task = %d", code)
	}
	code, body = get("/file/notes/a-note.org")
	if code != 200 || !strings.Contains(body, "<h1>&lt;ノート&gt;</h1>") || !strings.Contains(body, `<a href="/task/a">task</a>`) {
		t.Fatalf("file %d:\n%s", code, body)
	}
	code, body = get("/file/journal/2026/2026-12-14.org")
	if code != 200 || !strings.Contains(body, `<h2 id="j1">出来事</h2>`) {
		t.Fatalf("journal %d:\n%s", code, body)
	}
	if code, _ := get("/file/notes/none.org"); code != 404 {
		t.Fatalf("missing file = %d", code)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST = %d", rec.Code)
	}
}
