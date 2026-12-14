// Package taskorg は tasklog の task を org の subtree に書き出す。
// journal への refile と、org で読む閲覧に使う。
package taskorg

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Warashi/brainium-tools/internal/tasklog"
	"github.com/Warashi/brainium-tools/internal/textwidth"
)

// tagsColumn は org-tags-column の既定値。負の値はタグの右端の桁。
const tagsColumn = -77

// Render は t を深さ level の見出しの subtree にする。見出し・計画行・
// PROPERTIES ドロワー(ID と prop: のキーを名前の順)・LOGBOOK・本文の順
// に並べ、末尾は改行 1 つで終える。
func Render(t *tasklog.Task, level int) string {
	f := t.Fields
	var b strings.Builder
	b.WriteString(headline(t, level))
	b.WriteByte('\n')
	var planning []string
	if v := f["closed"]; v != "" {
		planning = append(planning, "CLOSED: "+v)
	}
	if v := f["deadline"]; v != "" {
		planning = append(planning, "DEADLINE: "+v)
	}
	if v := f["scheduled"]; v != "" {
		planning = append(planning, "SCHEDULED: "+v)
	}
	if len(planning) > 0 {
		b.WriteString(strings.Join(planning, " ") + "\n")
	}
	b.WriteString(":PROPERTIES:\n")
	b.WriteString(property("ID", t.ID))
	for _, k := range slices.Sorted(func(yield func(string) bool) {
		for k := range f {
			if name, ok := strings.CutPrefix(k, "prop:"); ok && !yield(name) {
				return
			}
		}
	}) {
		b.WriteString(property(k, f["prop:"+k]))
	}
	b.WriteString(":END:\n")
	for _, k := range []string{"logbook", "body"} {
		if v := f[k]; v != "" {
			b.WriteString(strings.TrimRight(v, "\n") + "\n")
		}
	}
	return b.String()
}

// Tags は t のタグを名前の順に返す。
func Tags(t *tasklog.Task) []string {
	var tags []string
	for k := range t.Fields {
		if name, ok := strings.CutPrefix(k, "tag:"); ok {
			tags = append(tags, name)
		}
	}
	slices.Sort(tags)
	return tags
}

func headline(t *tasklog.Task, level int) string {
	parts := []string{strings.Repeat("*", level)}
	if s := t.Fields["state"]; s != "" {
		parts = append(parts, s)
	}
	if p := t.Fields["priority"]; p != "" {
		parts = append(parts, "[#"+p+"]")
	}
	parts = append(parts, t.Fields["title"])
	head := strings.Join(parts, " ")
	tags := Tags(t)
	if len(tags) == 0 {
		return head
	}
	s := ":" + strings.Join(tags, ":") + ":"
	col := textwidth.String(head)
	to := max(-tagsColumn-textwidth.String(s), col+1)
	return head + strings.Repeat(" ", to-col) + s
}

// property は org-property-format の既定値 "%-10s %s" で 1 行を作る。
func property(key, value string) string {
	return fmt.Sprintf("%-10s %s\n", ":"+key+":", value)
}
