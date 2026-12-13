package orgedit_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Warashi/brainium-tools/internal/orgedit"
)

func TestListAllIncludesHeadingsWithoutID(t *testing.T) {
	root := t.TempDir()
	src := "* DONE 古い task\n* DONE 新しい task\n:PROPERTIES:\n:ID:       x\n:END:\n"
	if err := os.WriteFile(filepath.Join(root, "a.org"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	all, err := orgedit.ListAll(root, []string{"a.org"})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 || all[0].ID != "" || all[0].Title != "古い task" || all[1].ID != "x" {
		t.Fatalf("ListAll = %+v", all)
	}
	withID, err := orgedit.List(root, []string{"a.org"})
	if err != nil || len(withID) != 1 {
		t.Fatalf("List = %+v, err = %v", withID, err)
	}
}
