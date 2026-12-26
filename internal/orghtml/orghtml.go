// Package orghtml は org の文章を、internal/org の木から HTML に組む。
package orghtml

import (
	"fmt"
	"html"
	"html/template"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Warashi/brainium-tools/internal/org"
	"github.com/Warashi/brainium-tools/internal/textwidth"
)

// Render は source を HTML に組む。段落・リスト・表・見出し・コード表記・
// 強調・link・src block を組み、それ以外の要素は元の文字のまま pre で、object は元の
// 文字のまま出す。id の link は resolveID が返す行き先への a にし、解決で
// きなければ説明文だけを出す。
func Render(source string, resolveID func(id string) (string, bool)) template.HTML {
	tree := org.Parse(source)
	r := &renderer{src: source, resolveID: resolveID, names: org.NamedSources(tree)}
	r.elements(tree.Children)
	return template.HTML(r.b.String())
}

type renderer struct {
	src       string
	names     map[string]*org.Source
	resolveID func(string) (string, bool)
	b         strings.Builder
}

func (r *renderer) elements(nodes []*org.Node) {
	for i, n := range nodes {
		if n.Type == org.TypeKeyword && n.Key == "NAME" && i+1 < len(nodes) && nodes[i+1].Source != nil && nodes[i+1].Source.Name != "" {
			continue
		}
		r.element(n)
	}
}

func (r *renderer) element(n *org.Node) {
	switch n.Type {
	case org.TypeSection:
		r.elements(n.Children)
	case org.TypeHeadline:
		r.headline(n)
	case org.TypeParagraph:
		r.b.WriteString("<p>")
		r.inline(n.ContentsBegin, n.ContentsEnd, n.Children)
		r.b.WriteString("</p>\n")
	case org.TypePlainList:
		r.list(n)
	case org.TypeTable:
		r.table(n)
	case org.TypeSrcBlock:
		r.source(n.Source)
	case org.TypePropertyDrawer:
	default:
		r.b.WriteString("<pre>")
		r.b.WriteString(html.EscapeString(strings.TrimRight(r.src[n.Begin:n.End], " \t\n")))
		r.b.WriteString("</pre>\n")
	}
}

// headline は見出しの行を TODO キーワードやタグも含めて h に組む。
// :ID: があれば link の行き先にできるよう id 属性にする。
func (r *renderer) headline(n *org.Node) {
	tag := fmt.Sprintf("h%d", min(n.Level+1, 6))
	r.b.WriteString("<" + tag)
	if p := org.HeadlineProperties(n); p != nil {
		if id := org.PropertyID(p); id != "" {
			fmt.Fprintf(&r.b, ` id="%s"`, html.EscapeString(id))
		}
	}
	r.b.WriteString(">")
	line := r.src[n.Begin+n.Level : r.lineEnd(n.Begin)]
	r.inline(r.lineEnd(n.Begin)-len(strings.TrimLeft(line, " \t")), r.lineEnd(n.Begin), n.Secondary)
	r.b.WriteString("</" + tag + ">\n")
	r.elements(n.Children)
}

// list は item の箇条書きの記号の後から中身の前まで(checkbox や説明
// リストの語)を li の先頭に出す。item の最初の段落は p で囲まず、行間
// の詰まったリストにする。
func (r *renderer) list(n *org.Node) {
	tag := "ul"
	if len(n.Children) > 0 && strings.ContainsAny(n.Children[0].Bullet, ".)") {
		tag = "ol"
	}
	r.b.WriteString("<" + tag + ">\n")
	for i, item := range n.Children {
		// 番号は ol が振り直すので、連番から外れたときだけ書いてある番号を残す
		if v, err := strconv.Atoi(strings.TrimRight(strings.TrimSpace(item.Bullet), ".)")); err == nil && v != i+1 {
			fmt.Fprintf(&r.b, `<li value="%d">`, v)
		} else {
			r.b.WriteString("<li>")
		}
		line := r.src[item.Begin:r.lineEnd(item.Begin)]
		begin := item.Begin + len(line) - len(strings.TrimLeft(line, " \t")) + len(item.Bullet)
		end := r.lineEnd(item.Begin)
		if item.ContentsBegin >= 0 && item.ContentsBegin < end {
			end = item.ContentsBegin
		}
		if strings.TrimSpace(r.src[begin:end]) != "" {
			r.inline(begin, end, item.Secondary)
			r.b.WriteString(" ")
		}
		children := item.Children
		if len(children) > 0 && children[0].Type == org.TypeParagraph {
			r.inline(children[0].ContentsBegin, children[0].ContentsEnd, children[0].Children)
			children = children[1:]
		}
		r.elements(children)
		r.b.WriteString("</li>\n")
	}
	r.b.WriteString("</" + tag + ">\n")
}

func (r *renderer) table(n *org.Node) {
	r.b.WriteString("<table>\n")
	for _, row := range n.Children {
		if row.ContentsBegin < 0 {
			continue
		}
		r.b.WriteString("<tr>")
		for _, cell := range row.Children {
			r.b.WriteString("<td>")
			r.inline(cell.ContentsBegin, cell.ContentsEnd, cell.Children)
			r.b.WriteString("</td>")
		}
		r.b.WriteString("</tr>\n")
	}
	r.b.WriteString("</table>\n")
}

// lineEnd は pos を含む行の改行の位置を返す。
func (r *renderer) lineEnd(pos int) int {
	if i := strings.IndexByte(r.src[pos:], '\n'); i >= 0 {
		return pos + i
	}
	return len(r.src)
}

// inline は [begin, end) を、objects とその間の地の文として組む。木は地
// の文を節点にしないので、object の間は source から切り出す。
func (r *renderer) inline(begin, end int, objects []*org.Node) {
	end = begin + len(strings.TrimRight(r.src[begin:end], " \t\n"))
	pos := begin
	prev, _ := utf8.DecodeLastRuneInString(r.src[:begin])
	for _, o := range objects {
		if o.Begin < pos || o.Begin >= end {
			continue
		}
		b, e := r.shown(o)
		next, _ := utf8.DecodeRuneInString(r.src[b:])
		r.text(pos, o.Begin, prev, next)
		r.object(o)
		prev, _ = utf8.DecodeLastRuneInString(r.src[:e])
		// object の後ろの空白は object の範囲に含まれるので、地の文とし
		// て出し直す
		pos = o.End - o.PostBlank
	}
	if pos < end {
		next, _ := utf8.DecodeRuneInString(r.src[end:])
		r.text(pos, end, prev, next)
	}
}

// shown は object のうち画面に出る文字の範囲を返す。link は説明文か行
// き先、コード表記は印の内側。
func (r *renderer) shown(o *org.Node) (int, int) {
	end := o.End - o.PostBlank
	switch {
	case o.ContentsBegin >= 0:
		return o.ContentsBegin, o.ContentsEnd
	case o.Type == org.TypeLink && strings.HasPrefix(r.src[o.Begin:end], "[["):
		return o.Begin + 2, end - 2
	case o.Type == org.TypeCode || o.Type == org.TypeVerbatim:
		return o.Begin + 1, end - 1
	}
	return o.Begin, end
}

// lineBreakRe は fill で折り返した行の境目と、次の行の字下げ。
var lineBreakRe = regexp.MustCompile(`[ \t]*\n[ \t]*`)

// text は地の文を escape して出す。行の境目は、前後に画面に出る文字が
// どちらも全角なら詰め、それ以外は空白にする。Emacs の fill は空白の位置
// か全角の文字の境目で折り返し、空白の位置で折り返すと空白を消すため。
// prev と next は範囲の直前と直後に画面に出る文字。
func (r *renderer) text(begin, end int, prev, next rune) {
	s := r.src[begin:end]
	var b strings.Builder
	last := 0
	for _, m := range lineBreakRe.FindAllStringIndex(s, -1) {
		b.WriteString(s[last:m[0]])
		before, after := prev, next
		if m[0] > 0 {
			before, _ = utf8.DecodeLastRuneInString(s[:m[0]])
		}
		if m[1] < len(s) {
			after, _ = utf8.DecodeRuneInString(s[m[1]:])
		}
		if textwidth.Rune(before) != 2 || textwidth.Rune(after) != 2 {
			b.WriteString(" ")
		}
		last = m[1]
	}
	b.WriteString(s[last:])
	r.b.WriteString(html.EscapeString(b.String()))
}

func (r *renderer) object(o *org.Node) {
	raw := r.src[o.Begin : o.End-o.PostBlank]
	switch o.Type {
	case org.TypeBold:
		r.b.WriteString("<b>")
		r.inline(o.ContentsBegin, o.ContentsEnd, o.Children)
		r.b.WriteString("</b>")
	case org.TypeCode, org.TypeVerbatim:
		r.b.WriteString("<code>" + html.EscapeString(raw[1:len(raw)-1]) + "</code>")
	case org.TypeLink:
		r.link(o)
	default:
		r.b.WriteString(html.EscapeString(raw))
	}
}

// link は解決できた id と http・https の link だけを a にする。説明が無
// い括弧の link は、Emacs の表示と同じく行き先を出す。
func (r *renderer) link(o *org.Node) {
	var href string
	var ok bool
	switch strings.ToLower(o.LinkType) {
	case "id":
		href, ok = r.resolveID(o.Path)
	case "http", "https":
		href, ok = o.LinkType+":"+o.Path, true
	}
	if ok {
		fmt.Fprintf(&r.b, `<a href="%s">`, html.EscapeString(href))
	}
	b, e := r.shown(o)
	r.inline(b, e, o.Children)
	if ok {
		r.b.WriteString("</a>")
	}
}
