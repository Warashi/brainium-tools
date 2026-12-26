package main

import (
	"os"
	"testing"
)

func TestNoweb(t *testing.T) {
	fixture(t, `#+begin_src python :tangle a.py :noweb yes :eval never
if True:
    <<init>>
    print(x)
#+end_src
#+name: init
#+begin_src python
x = 1
y = 2
#+end_src
`)
	if err := tangle("notes/test.org"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile("notes/a.py")
	if err != nil || string(b) != "if True:\n    x = 1\n    y = 2\n    print(x)\n" {
		t.Fatalf("%q %v", b, err)
	}
}

func TestInvalidNoweb(t *testing.T) {
	for _, ref := range []string{"<<missing>>", "<<x()>>", "<<x>>", "a <<x>>"} {
		t.Run(ref, func(t *testing.T) {
			fixture(t, "#+name: x\n#+begin_src sh :tangle a :noweb yes\n"+ref+"\n#+end_src\n")
			if tangle("notes/test.org") == nil {
				t.Fatal("accepted invalid reference")
			}
		})
	}
}
