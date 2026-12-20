package orgedit

import (
	"strings"
	"testing"

	"github.com/Warashi/brainium-tools/internal/org"
)

// noteOrg は、ファイル先頭の PROPERTIES ドロワーに ID を持つ恒久ノート。
const noteOrg = `:PROPERTIES:
:ID:       note-1
:STATUS:   draft
:END:
#+title: ノート

本文。

* 節
:PROPERTIES:
:ID:       note-1-sec
:END:
`

// bareNoteOrg は、ファイル先頭のドロワーが ID だけで、見出しの無いノート。
const bareNoteOrg = `:PROPERTIES:
:ID:       note-2
:END:
#+title: ノート

本文。
`

func TestSetPropertyMatchesEmacs(t *testing.T) {
	put := func(name, id, key, value string) emacsCase {
		return emacsCase{
			name:  name,
			files: map[string]string{"tasks.org": tasksOrg},
			run: func(root string, _ Env) error {
				_, err := SetProperty(root, id, key, value)
				return err
			},
			elisp: `(edit-goto-id "tasks.org" "` + id + `") (org-entry-put nil "` + key + `" "` + value + `")`,
		}
	}
	del := func(name, id, key string) emacsCase {
		return emacsCase{
			name:  name,
			files: map[string]string{"tasks.org": tasksOrg},
			run: func(root string, _ Env) error {
				_, err := SetProperty(root, id, key, "")
				return err
			},
			elisp: `(edit-goto-id "tasks.org" "` + id + `") (org-entry-delete nil "` + key + `")`,
		}
	}
	// ファイル先頭のドロワーは、最初の見出しより前に点を置いて操作する
	file := func(name, path, src, id, key, value string) emacsCase {
		form := `(org-entry-put nil "` + key + `" "` + value + `")`
		if value == "" {
			form = `(org-entry-delete nil "` + key + `")`
		}
		return emacsCase{
			name:  name,
			files: map[string]string{path: src},
			run: func(root string, _ Env) error {
				_, err := SetProperty(root, id, key, value)
				return err
			},
			elisp: `(find-file "` + path + `") (goto-char (point-min)) ` + form,
		}
	}
	runEmacsCases(t, []emacsCase{
		file("ファイル先頭のドロワーに足す", "notes/n.org", noteOrg, "note-1", "VERIFIED", "2026-12-21"),
		file("ファイル先頭のドロワーで置き換える", "notes/n.org", noteOrg, "note-1", "STATUS", "stable"),
		file("ファイル先頭のドロワーから消す", "notes/n.org", noteOrg, "note-1", "STATUS", ""),
		file("見出しの無いファイルの先頭のドロワーに足す", "notes/n.org", bareNoteOrg, "note-2", "STATUS", "draft"),
		file("ファイル先頭のドロワーの最後の 1 つを消すとドロワーも消える", "notes/n.org", bareNoteOrg, "note-2", "ID", ""),
		file("見出しのあるファイルの先頭のドロワーに足す", "tasks.org", tasksOrg, "file-tasks", "STATUS", "draft"),
		put("足す", "t-tag", "WORKING", "[2026-11-16 Mon 21:15]"),
		put("計画行のある見出しに足す", "t-sched", "CURRENT_STEP", "Claude に「テストを足して」と打つ"),
		put("置き換える", "t-logged", "CURRENT_STEP", "別の一手"),
		put("小文字の key で置き換える", "t-logged", "current_step", "別の一手"),
		put("長い key", "t-tag", "ARCHIVE_CATEGORY", "Next"),
		put("ファイル末尾の見出し", "t-last", "WORKING", "[2026-11-16 Mon 21:15]"),
		del("消す", "t-logged", "CURRENT_STEP"),
		del("最後の 1 つを消すとドロワーも消える", "t-last", "ID"),
		func() emacsCase { c := del("無い key", "t-tag", "WORKING"); c.unchanged = true; return c }(),
	})
}

func TestSetPropertyOfAFile(t *testing.T) {
	root := writeRepo(t, t.TempDir(), map[string]string{"notes/n.org": noteOrg})
	paths, err := SetProperty(root, "note-1", "STATUS", "stable")
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != 1 || paths[0] != "notes/n.org" {
		t.Errorf("書いたファイル = %v, want [notes/n.org]", paths)
	}
	want := strings.Replace(noteOrg, ":STATUS:   draft", ":STATUS:   stable", 1)
	if got := readRepo(t, root)["notes/n.org"]; got != want {
		t.Errorf("notes/n.org:\n%s", got)
	}
}

func TestFindRejectsAnIDSharedByAFileAndAHeading(t *testing.T) {
	src := strings.Replace(noteOrg, "note-1-sec", "note-1", 1)
	root := writeRepo(t, t.TempDir(), map[string]string{"notes/n.org": src})
	_, err := SetProperty(root, "note-1", "STATUS", "stable")
	if err == nil || !strings.Contains(err.Error(), "複数ある") {
		t.Errorf("err = %v, want 複数ある", err)
	}
}

func TestPutPropertyDoesNotCreateTheDrawerOfAFile(t *testing.T) {
	src := "#+title: ノート\n"
	if got, err := PutProperty(src, org.Parse(src), "STATUS", "draft"); err == nil {
		t.Errorf("エラーにならない:\n%s", got)
	}
}
