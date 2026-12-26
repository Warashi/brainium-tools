// orgtangle は Org の src block を評価せずにファイルへ展開する。
package main

import (
	"crypto/rand"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Warashi/brainium-tools/internal/org"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: orgtangle FILE.org")
		os.Exit(2)
	}
	if err := tangle(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type output struct {
	body  strings.Builder
	mode  os.FileMode
	mkdir bool
}

func tangle(file string) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	abs, err := filepath.Abs(file)
	if err != nil {
		return err
	}
	source := string(data)
	var blocks []*org.Node
	tree := org.Parse(source)
	names := org.NamedSources(tree)
	if err := collect(tree, &blocks); err != nil {
		return err
	}
	outputs := map[string]*output{}
	for _, n := range blocks {
		s := n.Source
		path, ok := s.Args["tangle"]
		if !ok || path == "no" {
			continue
		}
		name, err := destination(cwd, abs, path)
		if err != nil {
			return fmt.Errorf("%s:%d: %w", file, 1+strings.Count(source[:n.Begin], "\n"), err)
		}
		out := outputs[name]
		if out == nil {
			out = &output{}
			outputs[name] = out
		}
		if err := out.append(s, names); err != nil {
			return fmt.Errorf("%s:%d: %w", file, 1+strings.Count(source[:n.Begin], "\n"), err)
		}
	}
	root, err := os.OpenRoot(cwd)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, path := range slices.Sorted(maps.Keys(outputs)) {
		if err := outputs[path].write(root, path); err != nil {
			return err
		}
		fmt.Println(path)
	}
	return nil
}

func destination(cwd, file, path string) (string, error) {
	if path == "yes" || path == "" || filepath.IsAbs(path) || strings.ContainsAny(path, "\"\t ") || strings.HasPrefix(path, "~") {
		return "", fmt.Errorf("unsupported :tangle %q", path)
	}
	target := filepath.Join(filepath.Dir(file), path)
	name, err := filepath.Rel(cwd, target)
	if err != nil || !filepath.IsLocal(name) || name == "." || target == file {
		return "", fmt.Errorf("invalid destination %q", path)
	}
	return name, nil
}

func collect(n *org.Node, blocks *[]*org.Node) error {
	headerArgs := func(s string) bool { return strings.HasPrefix(strings.ToLower(s), "header-args") }
	if (n.Type == org.TypeKeyword && (n.Key == "HEADER" || n.Key == "HEADERS" || n.Key == "PROPERTY" && headerArgs(n.Value))) ||
		(n.Type == org.TypeNodeProperty && headerArgs(n.Key)) {
		return fmt.Errorf("unsupported header inheritance: %s", n.Key)
	}
	if n.Source != nil {
		*blocks = append(*blocks, n)
	}
	for _, c := range n.Children {
		if err := collect(c, blocks); err != nil {
			return err
		}
	}
	return nil
}

var modeExpr = regexp.MustCompile(`^\(identity #o([0-7]{3})\)$`)

func (o *output) append(s *org.Source, names map[string]*org.Source) error {
	if s.InvalidArgs {
		return fmt.Errorf("unsupported header: %s", s.Header)
	}
	for k, v := range s.Args {
		switch k {
		case "tangle":
			continue
		case "mkdirp", "padline", "noweb":
			if v == "yes" || v == "no" {
				continue
			}
		case "eval":
			if v == "never" {
				continue
			}
		case "tangle-mode":
			if m := modeExpr.FindStringSubmatch(v); m != nil {
				bits, _ := strconv.ParseUint(m[1], 8, 9)
				if bits != 0 {
					o.mode = os.FileMode(bits)
					continue
				}
			}
		}
		return fmt.Errorf("unsupported :%s %s", k, v)
	}
	body, err := s.Expand(names)
	if err != nil {
		return err
	}
	o.mkdir = o.mkdir || s.Args["mkdirp"] == "yes"
	if o.body.Len() > 0 && s.Args["padline"] != "no" {
		o.body.WriteByte('\n')
	}
	o.body.WriteString(strings.TrimRight(strings.TrimLeft(body, "\n"), " \t\n"))
	o.body.WriteByte('\n')
	return nil
}

func (o *output) write(root *os.Root, path string) error {
	dir := filepath.Dir(path)
	if o.mkdir {
		if err := root.MkdirAll(dir, 0755); err != nil {
			return err
		}
	}
	// 既存のリンク先や実行中のファイルに直接書き込まない。
	tmp := filepath.Join(dir, ".orgtangle-"+rand.Text())
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0666)
	if err != nil {
		return err
	}
	defer root.Remove(tmp)
	_, err = f.WriteString(o.body.String())
	if err == nil && o.mode != 0 {
		err = f.Chmod(o.mode)
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return root.Rename(tmp, path)
}
