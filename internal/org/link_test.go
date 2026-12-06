package org

import "testing"

func TestLinkTextsShowsBracketLinksAsEmacsDisplaysThem(t *testing.T) {
	for _, tc := range []struct{ source, want string }{
		{"[[id:0000][前のノート]]を受けて読む\n", "前のノートを受けて読む\n"},
		{"[[https://example.com]] を読む\n", "https://example.com を読む\n"},
		{"https://example.com と <https://example.org> は残す\n", "https://example.com と <https://example.org> は残す\n"},
		{"[[id:x][a]] と [[id:y][b]]\n", "a と b\n"},
	} {
		root := Parse(tc.source)
		if got := LinkTexts(tc.source, root, 0, len(tc.source)); got != tc.want {
			t.Errorf("LinkTexts(%q) = %q, want %q", tc.source, got, tc.want)
		}
	}
}
