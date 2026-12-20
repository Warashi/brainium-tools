package orgedit

import (
	"strings"
	"testing"

	"github.com/Warashi/brainium-tools/internal/org"
)

func TestSetTagsRefusesANameOrgDoesNotReadAsATag(t *testing.T) {
	for _, tag := range []string{"a-b", "a b", "x²", ""} {
		root := writeRepo(t, t.TempDir(), map[string]string{"tasks.org": tasksOrg})
		if _, err := SetTags(root, "t-tag", []string{tag}); err == nil {
			t.Errorf("SetTags は %q を受け付けた", tag)
		}
	}
}

func TestWithTagsReplacesOnlyWhatOrgReadsAsTags(t *testing.T) {
	combining := "が"
	for _, c := range []struct {
		name, line string
		tags       []string
		want       string
	}{
		{"結合文字を含む tag を替える", "* 見出し :" + combining + ":", []string{"a"}, "* 見出し" + strings.Repeat(" ", 77-len("* ")-2*len([]rune("見出し"))-len(":a:")) + ":a:"},
		{"上付き数字を含む語は tag でないので残す", "* 見出し :x²:", nil, "* 見出し :x²:"},
		{"tag だけの見出しから外す", "* :only:", nil, "*"},
	} {
		t.Run(c.name, func(t *testing.T) {
			src := "前の行\n" + c.line + "\n本文\n"
			h := org.Parse(src).Children[1]
			if got, want := withTags(src, h, c.tags), "前の行\n"+c.want+"\n本文\n"; got != want {
				t.Errorf("got  %q\nwant %q", got, want)
			}
		})
	}
}

func TestAlignFirstHeadingMovesTheTagsToTheTagsColumn(t *testing.T) {
	got := alignFirstHeading("* capture :a:b:\n本文 :x:\n** 子 :c:\n")
	want := "* capture" + strings.Repeat(" ", 77-len("* capture")-len(":a:b:")) + ":a:b:\n本文 :x:\n** 子 :c:\n"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	if text := "見出しでない :a:\n"; alignFirstHeading(text) != text {
		t.Errorf("見出しで始まらない text を変えた: %q", alignFirstHeading(text))
	}
}
