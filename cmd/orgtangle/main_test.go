package main

import (
	"os"
	"testing"
)

func fixture(t *testing.T, source string) {
	t.Helper()
	t.Chdir(t.TempDir())
	if err := os.Mkdir("notes", 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("notes/test.org", []byte(source), 0644); err != nil {
		t.Fatal(err)
	}
}
func TestTangle(t *testing.T) {
	fixture(t, `#+begin_src sh :tangle ../out/x :mkdirp yes :eval never :tangle-mode (identity #o755)
  #!/bin/sh
#+end_src
#+begin_src sh :tangle ../out/x :padline no
  echo ok
#+end_src
#+begin_src text :tangle ../out/x
  ,* heading
#+end_src
#+begin_src sh :tangle no
echo skip
#+end_src
`)
	for range 2 {
		if err := tangle("notes/test.org"); err != nil {
			t.Fatal(err)
		}
	}
	b, err := os.ReadFile("out/x")
	if err != nil || string(b) != "#!/bin/sh\necho ok\n\n* heading\n" {
		t.Fatalf("%q %v", b, err)
	}
	info, err := os.Stat("out/x")
	if err != nil || info.Mode().Perm() != 0755 {
		t.Fatalf("%v %v", info, err)
	}
}
func TestRejectBeforeWriting(t *testing.T) {
	for _, args := range []string{"yes", "../../escape", "out :tangle-mode (shell-command x)", "out :var a=1", "out :padline maybe"} {
		t.Run(args, func(t *testing.T) {
			fixture(t, "#+begin_src sh :tangle x\na\n#+end_src\n#+begin_src sh :tangle "+args+"\nb\n#+end_src\n")
			if err := tangle("notes/test.org"); err == nil {
				t.Fatal("accepted unsupported header")
			}
			if _, err := os.Stat("notes/x"); !os.IsNotExist(err) {
				t.Fatal("partial output")
			}
		})
	}
}
