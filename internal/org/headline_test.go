package org_test

import (
	"testing"

	"github.com/Warashi/brainium-tools/internal/org"
)

func TestIsTagAcceptsWhatAHeadlineReadsAsATag(t *testing.T) {
	for _, c := range []struct {
		tag  string
		want bool
	}{
		{"handoff", true},
		{"a_@#%1", true},
		{"日本語", true},
		{"が", true},
		{"x²", false},
		{"a-b", false},
		{"a b", false},
		{"", false},
	} {
		if got := org.IsTag(c.tag); got != c.want {
			t.Errorf("IsTag(%q) = %v, want %v", c.tag, got, c.want)
		}
		headline := org.Parse("* 見出し :" + c.tag + ":\n").Children[0]
		if got := headline.TagsBegin < headline.TagsEnd; got != c.want {
			t.Errorf("* 見出し :%s: に tag があるか = %v, want %v", c.tag, got, c.want)
		}
	}
	if org.IsTag("a:b") {
		t.Error("IsTag は tag の区切りの : を含む名前を受け付けた")
	}
}
