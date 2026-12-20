package orgedit

import (
	"regexp"
	"strings"

	"github.com/Warashi/brainium-tools/internal/textwidth"
)

// tagsColumn は org-tags-column の既定値。負なので、タグの右端をこの桁
// の絶対値に揃える。
const tagsColumn = -77

var (
	starsRe = regexp.MustCompile(`^(\*+)[ \t]+`)
	// tagsRe は org-tag-line-re の、タグとその前の空白の部分。
	tagsRe = regexp.MustCompile(`(?:^|[ \t]+)(:[\p{L}\p{N}_@#%:]+:)[ \t]*$`)
)

// alignTags は org--align-tags-here と同じく、タグの右端を tagsColumn に
// 揃え、見出しとの間を空白 1 個以上空ける。
func alignTags(head, tags string) string {
	col := textwidth.String(head)
	to := max(-tagsColumn-textwidth.String(tags), col+1)
	return head + strings.Repeat(" ", to-col) + tags
}

// realignTags は見出しの行(改行なし)のタグの前の空白だけを揃え直す。
// タグが無ければそのまま返す。
func realignTags(line string) string {
	m := starsRe.FindStringIndex(line)
	if m == nil {
		return line
	}
	t := tagsRe.FindStringSubmatchIndex(line[m[1]:])
	if t == nil {
		return line
	}
	head := strings.TrimRight(line[:m[1]+t[2]], " \t")
	return alignTags(head, line[m[1]+t[2]:])
}
