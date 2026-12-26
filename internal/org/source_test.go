package org

import "testing"

func TestSource(t *testing.T) {
	root := Parse("#+name: init\n#+BEGIN_SRC python :tangle a.py :tangle-mode (identity #o755)\n  print(1)\n  ,#+end_src\n  ,,* title\n#+end_src\n\n#+begin_src sh\n#+end_src\n")
	ns := root.Children[0].Children
	s := ns[1].Source
	if s == nil || s.Name != "init" || s.Language != "python" || s.Args["tangle"] != "a.py" || s.Args["tangle-mode"] != "(identity #o755)" || s.Body != "print(1)\n#+end_src\n,* title\n" {
		t.Fatalf("%+v", s)
	}
	if s := ns[2].Source; s == nil || s.Name != "" || s.Body != "" {
		t.Fatalf("%+v", s)
	}
}
