package orgimport_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Warashi/brainium-tools/internal/orgimport"
	"github.com/Warashi/brainium-tools/internal/tasklog"
)

const tasksOrg = `:PROPERTIES:
:ID:       file-tasks
:END:
#+title: Tasks
#+todo: TODO(t!) WIP(w!) | DONE(d!) CANCELLED(c!)

* Next
:PROPERTIES:
:ID:       sec-next
:END:

** DONE [#A] 記事を書く :weekend:blog:
CLOSED: [2026-12-12 Sat 15:31] SCHEDULED: <2026-12-10 Thu>
:PROPERTIES:
:ID:       t-article
:CAPTURED: [2026-12-01 Tue 09:00]
:REPO:     github.com/x/blog
:END:
:LOGBOOK:
- State "DONE"       from "WIP"        [2026-12-12 Sat 15:31]
- State "WIP"        from "TODO"       [2026-12-05 Sat 10:00]
CLOCK: [2026-12-05 Sat 10:00]--[2026-12-05 Sat 11:00] =>  1:00
:END:

次の一手: 下書きを開く

* Someday
:PROPERTIES:
:ID:       sec-someday
:END:
** TODO いつか
`

const archiveOrg = `#+todo: TODO | DONE CANCELLED
* CANCELLED 取りやめた task
:PROPERTIES:
:ARCHIVE_TIME: 2026-07-03 Fri 09:30
:END:
* DONE 古い task
CLOSED: [2026-07-01 Wed 12:00]
:PROPERTIES:
:ARCHIVE_TIME: 2026-07-02 Thu 08:00
:END:
済んだ。
`

const inboxOrg = `:PROPERTIES:
:ID:       file-inbox
:END:
#+title: Inbox

* 思い付き
:PROPERTIES:
:ID:       c-idea
:CAPTURED: [2026-12-13 Sun 10:00]
:END:
本文
`

// firstSeen は時刻の無い task を git の履歴の代わりに固定の時刻で答える。
func firstSeen(file, heading string) (time.Time, error) {
	return time.Date(2026, 1, 1, 0, 0, 0, 0, orgimport.JST), nil
}

func newRoot(t *testing.T) string {
	root := t.TempDir()
	for name, src := range map[string]string{"tasks.org": tasksOrg, "tasks.org_archive": archiveOrg, "inbox.org": inboxOrg} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	os.Mkdir(filepath.Join(root, ".git"), 0o755)
	return root
}

func TestEventsFoldBackToTheOrgState(t *testing.T) {
	events, err := orgimport.Events(newRoot(t), firstSeen)
	if err != nil {
		t.Fatal(err)
	}
	tasks := tasklog.Fold(events)
	if len(tasks) != 5 {
		t.Fatalf("tasks = %d, want 5", len(tasks))
	}
	got := tasks["t-article"].Fields
	want := map[string]string{
		"list": "Next", "title": "記事を書く", "priority": "A", "order": "00001",
		"tag:weekend": "t", "tag:blog": "t",
		"prop:CAPTURED": "[2026-12-01 Tue 09:00]", "prop:REPO": "github.com/x/blog",
		"scheduled": "<2026-12-10 Thu>", "closed": "[2026-12-12 Sat 15:31]",
		"logbook": ":LOGBOOK:\n- State \"DONE\"       from \"WIP\"        [2026-12-12 Sat 15:31]\n- State \"WIP\"        from \"TODO\"       [2026-12-05 Sat 10:00]\nCLOCK: [2026-12-05 Sat 10:00]--[2026-12-05 Sat 11:00] =>  1:00\n:END:",
		"body":    "次の一手: 下書きを開く",
		"state":   "DONE",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("fields =\n%v\nwant\n%v", got, want)
	}
	if f := tasks["c-idea"].Fields; f["list"] != "inbox" || f["body"] != "本文" || f["title"] != "思い付き" {
		t.Errorf("inbox fields = %v", f)
	}
	if f := tasks["t-article"].Fields; f["list"] != "Next" {
		t.Errorf("list = %q", f["list"])
	}
}

func TestEventsKeepTheStateHistoryAtItsTimes(t *testing.T) {
	events, _ := orgimport.Events(newRoot(t), firstSeen)
	var states []string
	for _, e := range events {
		if e.Task == "t-article" && e.Key == "state" {
			states = append(states, time.UnixMilli(e.Wall).In(orgimport.JST).Format("01-02 15:04")+" "+e.Value)
		}
	}
	want := []string{"12-05 10:00 WIP", "12-12 15:31 DONE", "12-12 15:31 DONE"}
	if !reflect.DeepEqual(states, want) {
		t.Fatalf("states = %v, want %v", states, want)
	}
}

func TestEventsAskWhenATaskHasNoTime(t *testing.T) {
	var asked []string
	_, err := orgimport.Events(newRoot(t), func(file, heading string) (time.Time, error) {
		asked = append(asked, file+": "+heading)
		return time.Time{}, nil
	})
	if err != nil || len(asked) != 1 || asked[0] != "tasks.org: ** TODO いつか" {
		t.Fatalf("asked = %v, err = %v", asked, err)
	}
}

func TestEventsTakeTheArchiveTimeWithoutBrackets(t *testing.T) {
	events, _ := orgimport.Events(newRoot(t), firstSeen)
	for _, e := range events {
		if e.Key == "title" && e.Value == "取りやめた task" {
			if got := time.UnixMilli(e.Wall).In(orgimport.JST).Format("2006-01-02 15:04"); got != "2026-07-03 09:30" {
				t.Fatalf("time = %s, want the ARCHIVE_TIME", got)
			}
			return
		}
	}
	t.Fatal("the cancelled task was not imported")
}

func TestEventsGiveStableIDsToHeadingsWithoutOne(t *testing.T) {
	root := newRoot(t)
	a, _ := orgimport.Events(root, firstSeen)
	b, _ := orgimport.Events(root, firstSeen)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("events differ between runs")
	}
	var archived *tasklog.Task
	for id, task := range tasklog.Fold(a) {
		if task.Fields["list"] == "archive" && task.Fields["title"] == "古い task" {
			if len(id) != 36 {
				t.Errorf("id %q is not UUID shaped", id)
			}
			archived = task
		}
	}
	if archived == nil || archived.Fields["body"] != "済んだ。" || archived.Fields["state"] != "DONE" {
		t.Fatalf("archived = %+v", archived)
	}
}
