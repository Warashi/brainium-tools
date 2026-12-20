package taskweb

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Warashi/brainium-tools/internal/tasklog"
)

func TestPostsRunTasklog(t *testing.T) {
	l := tasklog.Log{Root: t.TempDir()}
	now := time.Date(2026, 12, 14, 7, 0, 0, 0, time.UTC)
	if _, err := l.Append(now, tasklog.Clock{}, []tasklog.Write{
		{Task: "a", Key: "list", Value: "Next"}, {Task: "a", Key: "title", Value: "書く"}, {Task: "a", Key: "state", Value: "TODO"},
		{Task: "r", Key: "list", Value: "Next"}, {Task: "r", Key: "title", Value: "毎週"}, {Task: "r", Key: "state", Value: "TODO"},
		{Task: "r", Key: "scheduled", Value: "<2026-12-14 Mon +1w>"},
		{Task: "i", Key: "list", Value: "inbox"}, {Task: "i", Key: "title", Value: "思い付き"},
	}); err != nil {
		t.Fatal(err)
	}
	type call struct {
		Stdin string
		Args  []string
	}
	var calls []call
	h := handler(l, func() time.Time { return now }, func(stdin string, args ...string) error {
		calls = append(calls, call{stdin, args})
		return nil
	})
	post := func(path string, header http.Header, kv ...string) *httptest.ResponseRecorder {
		calls = nil
		form := url.Values{}
		for i := 0; i < len(kv); i += 2 {
			form.Set(kv[i], kv[i+1])
		}
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		for k, v := range header {
			req.Header[k] = v
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	for _, c := range []struct {
		name, path string
		form       []string
		code       int
		location   string
		calls      []call
	}{
		{"完了は archive へ送る", "/task/a", []string{"do", "done"}, 303, "/", []call{{"", []string{"todo", "a", "DONE"}}, {"", []string{"move", "a", "archive"}}}},
		{"中止も archive へ送る", "/task/a", []string{"do", "cancel"}, 303, "/", []call{{"", []string{"todo", "a", "CANCELLED"}}, {"", []string{"move", "a", "archive"}}}},
		{"repeater は次の回に進むので archive へ送らない", "/task/r", []string{"do", "done"}, 303, "/", []call{{"", []string{"todo", "r", "DONE"}}}},
		{"list を移す", "/task/a", []string{"move", "Waiting", "back", "/task/a"}, 303, "/task/a", []call{{"", []string{"move", "a", "Waiting"}}}},
		{"優先度を付ける", "/task/a", []string{"do", "priority", "priority", "A"}, 303, "/", []call{{"", []string{"set", "a", "priority=A"}}}},
		{"優先度を消す", "/task/a", []string{"do", "priority", "priority", ""}, 303, "/", []call{{"", []string{"set", "a", "priority="}}}},
		{"先送りは SCHEDULED を書く", "/task/a", []string{"do", "snooze", "date", "2026-12-21"}, 303, "/", []call{{"", []string{"set", "a", "scheduled=<2026-12-21 Mon>"}}}},
		{"capture する", "/capture", []string{"title", "買い物", "body", "牛乳\r\n卵"}, 303, "/", []call{{"牛乳\n卵", []string{"capture", "-title", "買い物"}}}},
		{"よそへは戻さない", "/task/a", []string{"move", "Waiting", "back", "https://example.com/"}, 303, "/", []call{{"", []string{"move", "a", "Waiting"}}}},
		{"archive へは直接移せない", "/task/a", []string{"move", "archive"}, 400, "", nil},
		{"優先度は A・B・C だけ", "/task/a", []string{"do", "priority", "priority", "Z"}, 400, "", nil},
		{"日付でなければ先送りしない", "/task/a", []string{"do", "snooze", "date", "来週"}, 400, "", nil},
		{"repeater の SCHEDULED は書き換えない", "/task/r", []string{"do", "snooze", "date", "2026-12-21"}, 400, "", nil},
		{"inbox の entry は操作しない", "/task/i", []string{"do", "done"}, 400, "", nil},
		{"無い task", "/task/none", []string{"do", "done"}, 404, "", nil},
		{"題の無い capture", "/capture", []string{"title", " ", "body", "牛乳"}, 400, "", nil},
		{"本文の無い capture", "/capture", []string{"title", "買い物", "body", " \r\n"}, 400, "", nil},
	} {
		rec := post(c.path, nil, c.form...)
		if rec.Code != c.code || rec.Header().Get("Location") != c.location || !reflect.DeepEqual(calls, c.calls) {
			t.Errorf("%s: %d %q %v\n%s", c.name, rec.Code, rec.Header().Get("Location"), calls, rec.Body)
		}
	}
	if rec := post("/task/a", http.Header{"Sec-Fetch-Site": {"cross-site"}}, "do", "done"); rec.Code != http.StatusForbidden || calls != nil {
		t.Errorf("よそのページからの POST: %d %v", rec.Code, calls)
	}

	get := func(h http.Handler, path string) string {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec.Body.String()
	}
	if body := get(h, "/task/a"); !strings.Contains(body, `<form class="actions" method="post" action="/task/a">`) || !strings.Contains(body, `value="2026-12-15"`) {
		t.Errorf("task のページに操作が無い:\n%s", body)
	}
	if body := get(h, "/task/i"); strings.Contains(body, "<form") {
		t.Errorf("inbox の entry に操作がある:\n%s", body)
	}
	if body := get(h, "/"); !strings.Contains(body, `action="/capture"`) || !strings.Contains(body, `<textarea name="body" required`) {
		t.Errorf("一覧に capture が無いか、本文が必須でない:\n%s", body)
	}

	readOnly := handler(l, func() time.Time { return now }, nil)
	rec := httptest.NewRecorder()
	readOnly.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/task/a", strings.NewReader("do=done")))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("読み取り専用への POST = %d", rec.Code)
	}
	if body := get(readOnly, "/task/a") + get(readOnly, "/"); strings.Contains(body, "<form") {
		t.Errorf("読み取り専用のページに操作がある:\n%s", body)
	}
}
