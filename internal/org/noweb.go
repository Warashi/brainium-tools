package org

import (
	"fmt"
	"regexp"
	"strings"
)

// NamedSources はファイル内で一意に参照できる定義を引く。重複は nil。
func NamedSources(root *Node) map[string]*Source {
	names := map[string]*Source{}
	var visit func(*Node)
	visit = func(n *Node) {
		if s := n.Source; s != nil && s.Name != "" {
			if _, ok := names[s.Name]; ok {
				names[s.Name] = nil
			} else {
				names[s.Name] = s
			}
		}
		for _, child := range n.Children {
			visit(child)
		}
	}
	visit(root)
	return names
}

var nowebLine = regexp.MustCompile(`^[ \t]*<<([a-zA-Z0-9_.-]+)>>[ \t]*\n?$`)
var nowebAny = regexp.MustCompile(`<<[^<>\n]+>>`)

// NowebName は独立した行の単純な参照だけを認める。
func NowebName(line string) string {
	if m := nowebLine.FindStringSubmatch(line); m != nil {
		return m[1]
	}
	return ""
}

func (s *Source) Expand(names map[string]*Source) (string, error) {
	if s.Args["noweb"] != "yes" {
		return s.Body, nil
	}
	var b strings.Builder
	for line := range strings.Lines(s.Body) {
		if !nowebAny.MatchString(line) {
			b.WriteString(line)
			continue
		}
		name := NowebName(line)
		if name == "" {
			return "", fmt.Errorf("unsupported noweb reference: %s", strings.TrimSpace(line))
		}
		ref := names[name]
		if ref == nil {
			return "", fmt.Errorf("missing or ambiguous noweb reference: %s", name)
		}
		if nowebAny.MatchString(ref.Body) {
			return "", fmt.Errorf("nested noweb reference: %s", name)
		}
		indent := line[:strings.Index(line, "<<")]
		for part := range strings.Lines(ref.Body) {
			b.WriteString(indent)
			b.WriteString(part)
		}
	}
	return b.String(), nil
}
