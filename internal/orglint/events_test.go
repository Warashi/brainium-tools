package orglint

import (
	"strings"
	"testing"
)

func TestLinksToEventLogTasksResolve(t *testing.T) {
	events := strings.Join([]string{
		`{"t":"task-1","k":"list","v":"Next","w":1,"c":0}`,
		`{"t":"sent","k":"list","v":"inbox","w":1,"c":1}`,
		`{"t":"sent","k":"list","v":"journal","w":2,"c":0}`,
		`{"t":"gone","k":"list","v":"discarded","w":2,"c":1}`,
	}, "\n") + "\n"
	note := validNote + "\n[[id:task-1][task]] と [[id:sent][送った entry]] と [[id:gone][捨てた entry]]。\n"
	problems := run(t, map[string]string{"notes/a.org": note, "tasks/events/2026-W50.jsonl": events})
	for _, p := range problems {
		if strings.Contains(p.Message, "task-1") {
			t.Errorf("link to an event-log task reported: %v", p)
		}
	}
	// journal へ送った entry の ID は journal の org が持つ
	assertProblem(t, problems, "notes/a.org", "リンク先 ID sent が存在しない")
	assertProblem(t, problems, "notes/a.org", "リンク先 ID gone が存在しない")
}
