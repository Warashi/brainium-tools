package orghtml

import (
	"strings"
	"testing"
)

func TestNowebLink(t *testing.T) {
	got := string(Render("#+name: init\n#+begin_src sh\necho hi\n#+end_src\n#+begin_src sh :noweb yes\n  <<init>>\n<<missing>>\n#+end_src\n", nil))
	if strings.Contains(got, "#+name:") || !strings.Contains(got, `id="src-init"`) || !strings.Contains(got, `  <a href="#src-init">&lt;&lt;init&gt;&gt;</a>`) || strings.Contains(got, `href="#src-missing"`) {
		t.Fatal(got)
	}
}

func TestSource(t *testing.T) {
	got := string(Render(`#+begin_src python :tangle dir/a.py :mkdirp yes
def f(): # <tag>
    return "if & else"
#+end_src
#+begin_src other
<script>if</script>
#+end_src
`, nil))
	for _, part := range []string{`<summary>python · a.py</summary>`, `<summary>展開設定</summary><pre>:tangle dir/a.py :mkdirp yes</pre>`, `<span class="kw">def</span>`, `<span class="comment"># &lt;tag&gt;</span>`, `<span class="str">&#34;if &amp; else&#34;</span>`, `<pre>&lt;script&gt;if&lt;/script&gt;</pre>`} {
		if !strings.Contains(got, part) {
			t.Errorf("missing %s in %s", part, got)
		}
	}
}
