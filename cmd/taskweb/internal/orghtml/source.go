package orghtml

import (
	"fmt"
	"html"
	"path"
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"

	"github.com/Warashi/brainium-tools/internal/org"
)

func (r *renderer) source(s *org.Source) {
	title := s.Language
	if title == "" {
		title = "src"
	}
	if s.Name != "" {
		title += " · " + s.Name
	}
	if file := s.Args["tangle"]; file != "" && file != "yes" && file != "no" {
		title += " · " + path.Base(file)
	}
	r.b.WriteString(`<details class="src"`)
	if r.names[s.Name] == s {
		fmt.Fprintf(&r.b, ` id="src-%s"`, html.EscapeString(s.Name))
	}
	fmt.Fprintf(&r.b, `><summary>%s</summary>`, html.EscapeString(title))
	if s.Header != "" {
		fmt.Fprintf(&r.b, `<details><summary>展開設定</summary><pre>%s</pre></details>`, html.EscapeString(s.Header))
	}
	r.b.WriteString("<pre>")
	lexer := lexers.Get(strings.ToLower(s.Language))
	body := strings.TrimSuffix(s.Body, "\n")
	if s.Args["noweb"] == "yes" {
		// 参照の間はまとめて解析し、複数行の文字列やコメントを保つ。
		start := 0
		for line := range strings.Lines(body) {
			name := org.NowebName(line)
			if r.names[name] == nil {
				start += len(line)
				continue
			}
			highlight(&r.b, lexer, body[:start])
			before, after, _ := strings.Cut(line, "<<"+name+">>")
			fmt.Fprintf(&r.b, `%s<a href="#src-%s">&lt;&lt;%s&gt;&gt;</a>%s`, before, name, name, after)
			body = body[start+len(line):]
			start = 0
		}
	}
	highlight(&r.b, lexer, body)
	r.b.WriteString("</pre></details>\n")
}

func highlight(b *strings.Builder, lexer chroma.Lexer, code string) {
	if lexer == nil || code == "" {
		b.WriteString(html.EscapeString(code))
		return
	}
	next, err := chroma.Coalesce(lexer).Tokenise(nil, code)
	if err != nil {
		b.WriteString(html.EscapeString(code))
		return
	}
	for tok := next(); tok != chroma.EOF; tok = next() {
		text := html.EscapeString(tok.Value)
		if class := tokenClass(tok.Type); class != "" {
			fmt.Fprintf(b, `<span class="%s">%s</span>`, class, text)
		} else {
			b.WriteString(text)
		}
	}
}

func tokenClass(t chroma.TokenType) string {
	switch {
	case t == chroma.KeywordType || t == chroma.NameClass:
		return "type"
	case t.InSubCategory(chroma.NameFunction) || t.InSubCategory(chroma.NameBuiltin):
		return "fn"
	case t.InSubCategory(chroma.LiteralNumber) || t == chroma.KeywordConstant || t == chroma.NameConstant:
		return "value"
	case t.InSubCategory(chroma.LiteralString):
		return "str"
	case t.InCategory(chroma.Keyword):
		return "kw"
	case t.InCategory(chroma.Comment):
		return "comment"
	case t.InCategory(chroma.Operator):
		return "op"
	}
	return ""
}
