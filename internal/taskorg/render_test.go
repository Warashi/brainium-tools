package taskorg_test

import (
	"strings"
	"testing"

	"github.com/Warashi/brainium-tools/internal/tasklog"
	"github.com/Warashi/brainium-tools/internal/taskorg"
)

func task(fields map[string]string) *tasklog.Task {
	var events []tasklog.Event
	for k, v := range fields {
		events = append(events, tasklog.Event{Task: "t-1", Key: k, Value: v})
	}
	return tasklog.Fold(events)["t-1"]
}

func TestRenderWritesAnOrgSubtree(t *testing.T) {
	got := taskorg.Render(task(map[string]string{
		"title": "記事を書く", "state": "DONE", "priority": "A", "tag:weekend": "t", "tag:handoff": "t",
		"scheduled": "<2026-12-12 Sat ++1w>", "deadline": "<2026-12-18 Fri>", "closed": "[2026-12-13 Sun 10:00]",
		"prop:REPO": "github.com/x/y", "prop:CAPTURED": "[2026-12-01 Tue 09:00]",
		"logbook": ":LOGBOOK:\n- State \"DONE\"       from \"TODO\"       [2026-12-13 Sun 10:00]\n:END:",
		"body":    "本文\n*** 子",
		"list":    "Next", "order": "1",
	}), 2)
	// 見出しは 23 桁、タグは 17 桁で、タグの右端を 77 桁に揃える
	want := "** DONE [#A] 記事を書く" + strings.Repeat(" ", 77-17-23) + ":handoff:weekend:\n" +
		"CLOSED: [2026-12-13 Sun 10:00] DEADLINE: <2026-12-18 Fri> SCHEDULED: <2026-12-12 Sat ++1w>\n" +
		":PROPERTIES:\n:ID:       t-1\n:CAPTURED: [2026-12-01 Tue 09:00]\n:REPO:     github.com/x/y\n:END:\n" +
		":LOGBOOK:\n- State \"DONE\"       from \"TODO\"       [2026-12-13 Sun 10:00]\n:END:\n" +
		"本文\n*** 子\n"
	if got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestRenderOmitsEmptyParts(t *testing.T) {
	got := taskorg.Render(task(map[string]string{"title": "メモ"}), 1)
	if want := "* メモ\n:PROPERTIES:\n:ID:       t-1\n:END:\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
