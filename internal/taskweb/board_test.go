package taskweb

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Warashi/brainium-tools/internal/tasklog"
)

func TestIndexPutsWhatNeedsTheUserFirst(t *testing.T) {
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
	add("1", "Next", "ふつうの task")
	add("2", "Next", "急ぎの task", "priority", "A")
	add("3", "Next", "push を頼む", "tag:handoff", "t")
	add("4", "Waiting", "Claude が進めている", "prop:WORKING", "[2026-12-14 Mon 06:00]")
	add("5", "Someday", "期限を過ぎた", "deadline", "<2026-12-12 Sat>")
	add("6", "Next", "今日の予定", "scheduled", "<2026-12-14 Mon 09:00>")
	add("7", "inbox", "思い付き")
	add("8", "Next", "進め終えた handoff", "tag:handoff", "t", "prop:WORKING", "[2026-12-14 Mon 06:00]")
	add("9", "Next", "来月の handoff", "tag:handoff", "t", "scheduled", "<2027-01-10 Sun>")
	if _, err := l.Append(now, tasklog.Clock{}, writes); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	handler(l, func() time.Time { return now }, nil).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	body := rec.Body.String()
	at := 0
	for _, want := range []string{
		"<h2>期限切れ・今日</h2>", "締切を 2 日過ぎた", "09:00 ",
		"<h2>手作業待ち (1)</h2>", ">push を頼む</a>",
		"<h2>進行中 (2)</h2>", ">進め終えた handoff</a>", ">Claude が進めている</a>",
		"<h2>Next (3)</h2>", ">急ぎの task</a>", ">ふつうの task</a>", ">今日の予定</a>",
		"<h2>Waiting (0)</h2>",
		"<details><summary>Someday (1)</summary>", ">期限を過ぎた</a>",
		"<details><summary>先送り (1)</summary>", `<span class="note">2027-01-10</span>`, ">来月の handoff</a>",
		"<details><summary>inbox (1)</summary>", ">思い付き</a>",
	} {
		i := strings.Index(body[at:], want)
		if i < 0 {
			t.Fatalf("%q が順に出ない:\n%s", want, body)
		}
		at += i + len(want)
	}
	if !strings.Contains(body, "<script>") || !strings.Contains(body, `<dialog id="keys">`) {
		t.Errorf("キー操作の script が無い")
	}
	for _, once := range []string{">push を頼む</a>", ">Claude が進めている</a>", ">進め終えた handoff</a>", ">来月の handoff</a>"} {
		if n := strings.Count(body, once); n != 1 {
			t.Errorf("%q が %d 回出る", once, n)
		}
	}
}
