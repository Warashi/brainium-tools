package taskweb

import (
	"net/http"
	"net/http/httptest"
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
		{Task: "a", Key: "body", Value: "本文は [[id:b][済んだ task]] と [[id:none][無い task]]\nを指す"},
		{Task: "b", Key: "list", Value: "archive"}, {Task: "b", Key: "title", Value: "済んだ"},
	}); err != nil {
		t.Fatal(err)
	}
	h := Handler(l)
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
	if code != 200 || !strings.Contains(body, `<p>本文は <a href="/task/b">済んだ task</a> と 無い task を指す</p>`) || !strings.Contains(body, "<td>TODO</td>") {
		t.Fatalf("task %d:\n%s", code, body)
	}
	if code, _ := get("/task/none"); code != 404 {
		t.Fatalf("missing task = %d", code)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST = %d", rec.Code)
	}
}
