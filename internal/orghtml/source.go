package orghtml

import (
	"fmt"
	"html"
	"path"
	"regexp"
	"strings"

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
	fmt.Fprintf(&r.b, `<details class="src"><summary>%s</summary>`, html.EscapeString(title))
	if s.Header != "" {
		fmt.Fprintf(&r.b, `<details><summary>展開設定</summary><pre>%s</pre></details>`, html.EscapeString(s.Header))
	}
	r.b.WriteString("<pre>")
	highlight(&r.b, strings.ToLower(s.Language), strings.TrimSuffix(s.Body, "\n"))
	r.b.WriteString("</pre></details>\n")
}

// 文字列とコメントを先にまとめて拾い、その中の単語には色を付けない。
var lexers = map[string]*regexp.Regexp{
	"python": lexer(`(?s:""".*?"""|'''.*?''')|#[^\n]*`, "and as assert async await break class continue def del elif else except False finally for from global if import in is lambda None nonlocal not or pass raise return True try while with yield"),
	"sh":     lexer(`#[^\n]*|\$[\w@#?]+`, "break case cd continue do done echo elif else esac eval exec exit export fi for function if in local printf read return set then trap unset until while"),
	"rust":   lexer(`//[^\n]*|(?s:/\*.*?\*/)`, "as async await break const continue crate dyn else enum extern false fn for if impl in let loop match mod move mut pub ref return self Self static struct super trait true type unsafe use where while"),
	"c++":    lexer(`//[^\n]*|(?s:/\*.*?\*/)|#\w+`, "auto bool break case char class const constexpr continue default double else enum false float for if int long namespace new private public return short static struct switch template true typename unsigned using void while"),
	"toml":   lexer(`#[^\n]*`, "true false"),
	"json":   lexer(`null`, "true false null"),
	"lean":   lexer(`--[^\n]*|(?s:/-.*?-/)`, "by def do else end example false for fun have if import in inductive let match namespace open return simp structure theorem then true where with"),
}

func lexer(extra, words string) *regexp.Regexp {
	return regexp.MustCompile(extra + `|"(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*'|\b(?:` + strings.ReplaceAll(words, " ", "|") + `)\b|\b[0-9]+(?:\.[0-9]+)?\b`)
}

func highlight(b *strings.Builder, lang, code string) {
	if lang == "bash" || lang == "shell" {
		lang = "sh"
	}
	re := lexers[lang]
	if re != nil {
		for {
			m := re.FindStringIndex(code)
			if m == nil {
				break
			}
			b.WriteString(html.EscapeString(code[:m[0]]))
			token := code[m[0]:m[1]]
			class := "kw"
			switch token[0] {
			case '#', '/', '-':
				class = "comment"
			case '\'', '"':
				class = "str"
			case '0', '1', '2', '3', '4', '5', '6', '7', '8', '9', '$':
				class = "value"
			}
			fmt.Fprintf(b, `<span class="%s">%s</span>`, class, html.EscapeString(token))
			code = code[m[1]:]
		}
	}
	b.WriteString(html.EscapeString(code))
}
