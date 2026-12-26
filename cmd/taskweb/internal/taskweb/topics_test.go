package taskweb

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Warashi/brainium-tools/internal/tasklog"
)

func TestTopicsPageGroupsOpenTasksByTopicWithWhereTheyStand(t *testing.T) {
	l := tasklog.Log{Root: t.TempDir()}
	now := time.Date(2026, 12, 14, 7, 0, 0, 0, time.UTC)
	var writes []tasklog.Write
	add := func(id, list, title string, more ...string) {
		writes = append(writes,
			tasklog.Write{Task: id, Key: "list", Value: list},
			tasklog.Write{Task: id, Key: "title", Value: title},
			tasklog.Write{Task: id, Key: "state", Value: "TODO"},
			tasklog.Write{Task: id, Key: "order", Value: id},
		)
		for i := 0; i < len(more); i += 2 {
			writes = append(writes, tasklog.Write{Task: id, Key: more[i], Value: more[i+1]})
		}
	}
	add("1", "Next", "handoff の入口", "prop:TOPIC", "chelly")
	add("2", "Waiting", "外を待つ", "prop:TOPIC", "chelly")
	add("3", "Next", "push を頼む", "prop:TOPIC", "chelly", "tag:handoff", "t")
	add("4", "Someday", "Claude が進めている", "prop:TOPIC", "taskweb", "prop:WORKING", "[2026-12-14 Mon 06:00]")
	add("5", "Next", "来月にやる", "prop:TOPIC", "taskweb", "scheduled", "<2027-01-10 Sun>")
	add("6", "Next", "主題の無い task")
	add("7", "inbox", "思い付き")
	add("8", "archive", "済んだ task", "prop:TOPIC", "chelly")
	add("9", "archive", "済んだ主題の task", "prop:TOPIC", "wharf")
	add("10", "Someday", "放置でよい", "prop:TOPIC", "aaa")
	add("11", "Waiting", "待つだけ", "prop:TOPIC", "bbb")
	add("12", "Someday", "締切を過ぎた", "prop:TOPIC", "zzz", "deadline", "<2026-12-12 Sat>")
	add("13", "Next", "今日やる", "prop:TOPIC", "zzz", "scheduled", "<2026-12-14 Mon 09:00>")
	if _, err := l.Append(now, tasklog.Clock{}, writes); err != nil {
		t.Fatal(err)
	}
	h := handler(l, func() time.Time { return now }, nil)
	get := func(path string) string {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s = %d", path, rec.Code)
		}
		return rec.Body.String()
	}
	body := get("/topics")
	at := 0
	for _, want := range []string{
		"<h2>zzz (2)</h2>",
		`<span class="note">Next 今日の予定</span>`, ">今日やる</a>",
		`<span class="note">Someday 締切を 2 日過ぎた</span>`, ">締切を過ぎた</a>",
		"<h2>chelly (3)</h2>",
		`<span class="note">手作業待ち</span>`, ">push を頼む</a>",
		`<span class="note">Next</span>`, ">handoff の入口</a>",
		`<span class="note">Waiting</span>`, ">外を待つ</a>",
		"<h2>taskweb (2)</h2>",
		`<span class="note">進行中</span>`, ">Claude が進めている</a>",
		`<span class="note">先送り 2027-01-10</span>`, ">来月にやる</a>",
		"<h2>主題なし (1)</h2>", ">主題の無い task</a>",
		"<h2>bbb (1)</h2>", ">待つだけ</a>",
		"<h2>aaa (1)</h2>", ">放置でよい</a>",
	} {
		i := strings.Index(body[at:], want)
		if i < 0 {
			t.Fatalf("%q が順に出ない:\n%s", want, body)
		}
		at += i + len(want)
	}
	for _, not := range []string{"思い付き", "済んだ", "wharf"} {
		if strings.Contains(body, not) {
			t.Errorf("%q が出る:\n%s", not, body)
		}
	}
	if !strings.Contains(body, "<script>") {
		t.Errorf("キー操作の script が無い")
	}
	if !strings.Contains(get("/"), `href="/topics"`) {
		t.Errorf("一覧から主題のページへ行けない")
	}
}
