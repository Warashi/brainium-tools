package orgedit

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Warashi/brainium-tools/internal/org"
)

// Entry は :ID: で引いた見出しかファイル 1 つと、それを含むファイル。
type Entry struct {
	// Path はリポジトリルートからの相対パス。
	Path string
	Src  string
	Root *org.Node
	// Node は見出し。ID がファイル先頭のドロワーのものなら Root。
	Node *org.Node
}

// IsFile は、引いた ID がファイル先頭のドロワーのものかを返す。
func (e *Entry) IsFile() bool { return e.Node.Type == org.TypeOrgData }

// Find はリポジトリの org ファイルから、:ID: が id の見出しかファイルを
// 探す。無いか、2 つ以上あればエラーにする。
func Find(f *Files, id string) (*Entry, error) {
	if id == "" {
		return nil, fmt.Errorf("ID が空")
	}
	var found []*Entry
	err := filepath.WalkDir(f.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != f.root && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".org") {
			return nil
		}
		// 全ファイルを解析すると遅いので、ID の文字列を含むものだけを読む
		data, err := os.ReadFile(p)
		if err != nil || !strings.Contains(string(data), id) {
			return err
		}
		rel, err := filepath.Rel(f.root, p)
		if err != nil {
			return err
		}
		src, _, err := f.Read(rel)
		if err != nil {
			return err
		}
		root := org.Parse(src)
		for _, n := range nodesWithID(root, id) {
			found = append(found, &Entry{Path: rel, Src: src, Root: root, Node: n})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	switch len(found) {
	case 0:
		return nil, fmt.Errorf("ID %s の見出しもファイルも無い", id)
	case 1:
		return found[0], nil
	}
	var where []string
	for _, e := range found {
		where = append(where, e.Path)
	}
	return nil, fmt.Errorf("ID %s が複数ある: %s", id, strings.Join(where, ", "))
}

// nodesWithID は :ID: が id の節点を文書の順に返す。ファイル先頭のドロ
// ワーの ID は root で表す。
func nodesWithID(root *org.Node, id string) []*org.Node {
	var ns []*org.Node
	match := func(n *org.Node) {
		if v, ok := property(n, "ID"); ok && v == id {
			ns = append(ns, n)
		}
	}
	match(root)
	walkHeadlines(root, match)
	return ns
}

// walkHeadlines は n 配下の見出しを文書の順にたどる。
func walkHeadlines(n *org.Node, fn func(*org.Node)) {
	for _, c := range n.Children {
		if c.Type == org.TypeHeadline {
			fn(c)
			walkHeadlines(c, fn)
		}
	}
}

// properties は見出しかファイル(org-data)n の PROPERTIES ドロワーを返す。
// 無ければ nil。
func properties(n *org.Node) *org.Node {
	if n.Type == org.TypeOrgData {
		return org.FileProperties(n)
	}
	return org.HeadlineProperties(n)
}

// property は見出しかファイル n の PROPERTIES ドロワーにある key の値を
// 返す。org と同じく key の大文字・小文字は区別しない。
func property(n *org.Node, key string) (string, bool) {
	drawer := properties(n)
	if drawer == nil {
		return "", false
	}
	for _, p := range drawer.Children {
		if strings.EqualFold(p.Key, key) {
			return p.Value, true
		}
	}
	return "", false
}
