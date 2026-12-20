package orgedit

import (
	"fmt"
	"strings"

	"github.com/Warashi/brainium-tools/internal/org"
)

// SetTags は :ID: が id の見出しのタグを tags にする。org-set-tags と同
// じく、タグを org-tags-column に揃える。tags が空ならタグを外す。ファ
// イルのタグ(#+filetags:)は扱わないので、id がファイルを指せば断る。
func SetTags(root, id string, tags []string) ([]string, error) {
	for _, t := range tags {
		if !org.IsTag(t) {
			return nil, fmt.Errorf("タグ %q に使えない文字がある", t)
		}
	}
	return Update(root, func(f *Files) error {
		e, err := Find(f, id)
		if err != nil {
			return err
		}
		if e.IsFile() {
			return fmt.Errorf("ID %s は見出しでなくファイル %s を指す", id, e.Path)
		}
		f.Write(e.Path, withTags(e.Src, e.Node, tags))
		return nil
	})
}

// withTags は見出し h のタグを tags に替えた src を返す。
func withTags(src string, h *org.Node, tags []string) string {
	_, end := lineBounds(src, h.Begin)
	headEnd := end
	if h.TagsBegin < h.TagsEnd {
		headEnd = h.TagsBegin
	}
	head := strings.TrimRight(src[h.Begin:headEnd], " \t")
	if len(tags) > 0 {
		head = alignTags(head, ":"+strings.Join(tags, ":")+":")
	}
	return src[:h.Begin] + head + src[end:]
}
