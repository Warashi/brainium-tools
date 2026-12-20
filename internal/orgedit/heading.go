package orgedit

import (
	"strings"

	"github.com/Warashi/brainium-tools/internal/org"
	"github.com/Warashi/brainium-tools/internal/textwidth"
)

// tagsColumn は org-tags-column の既定値。負なので、タグの右端をこの桁
// の絶対値に揃える。
const tagsColumn = -77

// alignTags は org--align-tags-here と同じく、タグの右端を tagsColumn に
// 揃え、見出しとの間を空白 1 個以上空ける。
func alignTags(head, tags string) string {
	col := textwidth.String(head)
	to := max(-tagsColumn-textwidth.String(tags), col+1)
	return head + strings.Repeat(" ", to-col) + tags
}

// realignTags は見出し h のタグの前の空白だけを揃え直した src を返す。
// タグが無ければそのまま返す。
func realignTags(src string, h *org.Node) string {
	if h.TagsBegin == h.TagsEnd {
		return src
	}
	_, end := lineBounds(src, h.Begin)
	head := strings.TrimRight(src[h.Begin:h.TagsBegin], " \t")
	return src[:h.Begin] + alignTags(head, src[h.TagsBegin:end]) + src[end:]
}
