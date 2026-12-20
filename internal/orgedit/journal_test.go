package orgedit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const journal1116 = `:PROPERTIES:
:ID:       file-1116
:CREATED:  [2026-11-16 Mon 09:00]
:END:
#+title: 2026-11-16

* 朝の作業
:PROPERTIES:
:ID:       j-early
:CAPTURED: [2026-11-16 Mon 09:00]
:END:

朝。

* 夜の作業
:PROPERTIES:
:ID:       j-late
:CAPTURED: [2026-11-16 Mon 22:00]
:END:

夜。
`

// newCapture は 20:26 の capture。journal1116 の朝と夜の間に入る。
const newCapture = `* 新しい capture
:PROPERTIES:
:ID:       c-new
:CAPTURED: [2026-11-16 Mon 20:26]
:END:

本文 1

** 子の見出し :tag:

`

func TestJournalPathReadsCapturedAsAnOrgTimestamp(t *testing.T) {
	for captured, want := range map[string]string{
		"[2026-11-16 Mon 20:26]":             "journal/2026/2026-11-16.org",
		"[2026-11-16 Mon]":                   "journal/2026/2026-11-16.org",
		"[2026-11-16]":                       "journal/2026/2026-11-16.org",
		"[2026-11-16 Mon 9:05]":              "journal/2026/2026-11-16.org",
		"2026-11-16":                         "",
		"[2026-13-01 Mon]":                   "",
		"[2026-11-16 Mon]--[2026-11-17 Tue]": "",
	} {
		got, err := JournalPath(captured)
		if got != want || (err == nil) != (want != "") {
			t.Errorf("JournalPath(%q) = %q, %v, want %q", captured, got, err, want)
		}
	}
}

func TestCapturedTimeOrdersByTheStartTime(t *testing.T) {
	for captured, want := range map[string]string{
		"[2026-11-16 Mon 20:26]":      "2026-11-16 20:26",
		"[2026-11-16 Mon 9:05]":       "2026-11-16 09:05",
		"[2026-11-16 Mon 9:05-10:00]": "2026-11-16 09:05",
		"[2026-11-16 Mon]":            "2026-11-16 00:00",
	} {
		got, err := capturedTime(captured)
		if err != nil || got.Format("2006-01-02 15:04") != want {
			t.Errorf("capturedTime(%q) = %v, %v, want %s", captured, got, err, want)
		}
	}
}

func TestJournalTextKeepsTheDailyNoteInCapturedOrder(t *testing.T) {
	early, late, _ := strings.Cut(journal1116, "* 夜の作業\n")
	late = "* 夜の作業\n" + late
	header := ":PROPERTIES:\n:ID:       " + testIDs[0] + "\n:CREATED:  [2026-11-16 Mon 20:26]\n:END:\n#+title: 2026-11-16\n\n"
	for _, c := range []struct {
		name, journal, want string
	}{
		{"後の capture の手前に置く", journal1116, early + newCapture + late},
		{"後の capture が無ければ末尾に置く", early, early + newCapture},
		{"デイリーノートが無ければ作る", "", header + newCapture},
	} {
		t.Run(c.name, func(t *testing.T) {
			const path = "journal/2026/2026-11-16.org"
			files := map[string]string{}
			if c.journal != "" {
				files[path] = c.journal
			}
			root := writeRepo(t, t.TempDir(), files)
			changed, err := JournalText(root, testEnv(), newCapture, "[2026-11-16 Mon 20:26]")
			if err != nil {
				t.Fatal(err)
			}
			if len(changed) != 1 || changed[0] != path {
				t.Fatalf("changed = %v", changed)
			}
			got, _ := os.ReadFile(filepath.Join(root, path))
			if string(got) != c.want {
				t.Errorf("デイリーノート:\n%s", lineDiff(string(got), c.want))
			}
		})
	}
}
