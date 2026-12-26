package orghtml

import (
	"strings"
	"testing"
)

func resolve(id string) (string, bool) {
	if id == "known" {
		return "/task/known", true
	}
	return "", false
}

func TestRender(t *testing.T) {
	for _, tc := range []struct{ name, source, want string }{
		{
			name:   "fill の改行は前後が全角同士なら詰め、それ以外は空白にする",
			source: "日本語の\n文章です。\nfoo\nbar と\n  続く\n",
			want:   "<p>日本語の文章です。 foo bar と続く</p>\n",
		},
		{
			name:   "link の前後の改行は説明文の文字で詰めるかを決める",
			source: "根拠は\n[[id:known][作業ファイル]]\nにある。[[id:known][a]]\nは\n",
			want:   "<p>根拠は<a href=\"/task/known\">作業ファイル</a>にある。<a href=\"/task/known\">a</a> は</p>\n",
		},
		{
			name:   "空行で段落を分ける",
			source: "一つ目\n\n二つ目\n",
			want:   "<p>一つ目</p>\n<p>二つ目</p>\n",
		},
		{
			name:   "コード表記と強調を組み、それ以外の文字は escape する",
			source: "=a<b>= と ~c~ と *強い =d=* と <script>&\n",
			want:   "<p><code>a&lt;b&gt;</code> と <code>c</code> と <b>強い <code>d</code></b> と &lt;script&gt;&amp;</p>\n",
		},
		{
			name:   "順序の無いリストを入れ子にし、item の最初の段落は p で囲まない",
			source: "- a\n  続き\n- b\n  - c\n",
			want:   "<ul>\n<li>a 続き</li>\n<li>b<ul>\n<li>c</li>\n</ul>\n</li>\n</ul>\n",
		},
		{
			name:   "順序付きのリスト",
			source: "1. a\n2. b\n",
			want:   "<ol>\n<li>a</li>\n<li>b</li>\n</ol>\n",
		},
		{
			name:   "連番から外れた番号は value で残す",
			source: "8) a\n9) b\n11) c\n",
			want:   "<ol>\n<li value=\"8\">a</li>\n<li value=\"9\">b</li>\n<li value=\"11\">c</li>\n</ol>\n",
		},
		{
			name:   "item の checkbox と語は item の先頭に残す",
			source: "- [X] 済んだ\n- 語 :: 説明\n",
			want:   "<ul>\n<li>[X] 済んだ</li>\n<li>語 :: 説明</li>\n</ul>\n",
		},
		{
			name:   "解決できた id と http の link だけを a にする",
			source: "[[id:known][既知の =task=]] と [[id:unknown][未知]] と [[id:known]] と https://example.com/a?b=1&c と [[file:x.org][ファイル]]\n",
			want:   "<p><a href=\"/task/known\">既知の <code>task</code></a> と 未知 と <a href=\"/task/known\">id:known</a> と <a href=\"https://example.com/a?b=1&amp;c\">https://example.com/a?b=1&amp;c</a> と ファイル</p>\n",
		},
		{
			name:   "表の罫線の行は飛ばす",
			source: "| a | =b= |\n|---+---|\n| c | d |\n",
			want:   "<table>\n<tr><td>a</td><td><code>b</code></td></tr>\n<tr><td>c</td><td>d</td></tr>\n</table>\n",
		},
		{
			name:   "見出しは ID を anchor にし、PROPERTIES ドロワーは出さない",
			source: "* TODO 見出し =x=\n:PROPERTIES:\n:ID:       abc\n:END:\n本文\n** 子\n",
			want:   "<h2 id=\"abc\">TODO 見出し <code>x</code></h2>\n<p>本文</p>\n<h3>子</h3>\n",
		},
		{
			name:   "組まない要素は元の文字のまま pre で出す",
			source: "#+begin_src sh\necho <a>\n#+end_src\n\n: 固定幅\n",
			want:   `<details class="src"><summary>sh</summary><pre><span class="kw">echo</span> &lt;a&gt;</pre></details>` + "\n<pre>: 固定幅</pre>\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := string(Render(tc.source, resolve)); got != tc.want {
				t.Errorf("Render(%q)\n got: %q\nwant: %q", tc.source, got, tc.want)
			}
		})
	}
}

func TestRenderKeepsEveryCharacterOfUnhandledObjects(t *testing.T) {
	source := "a_b と <2026-12-14 Mon> と $x$\n"
	got := string(Render(source, resolve))
	for _, s := range []string{"a_b", "&lt;2026-12-14 Mon&gt;", "$x$"} {
		if !strings.Contains(got, s) {
			t.Errorf("Render(%q) = %q, want it to contain %q", source, got, s)
		}
	}
}
