package orglint

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
)

// placeDirs はノートの置き場と、その下に許すサブディレクトリの段数。
// work/ は task ごとに作業ファイルをまとめる 1 段だけを許す。
var placeDirs = []struct {
	name  string
	depth int
}{
	{"notes", 0},
	{"work", 1},
}

var dirSlugRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// subdirDepth は top に許すサブディレクトリの段数を返す。
func subdirDepth(top string) int {
	for _, d := range placeDirs {
		if d.name == top {
			return d.depth
		}
	}
	return 0
}

// subdirMessage は top の下で段数を超えたサブディレクトリへの指摘。
func subdirMessage(top string) string {
	depth := subdirDepth(top)
	if depth == 0 {
		return top + "/ にサブディレクトリは作らない"
	}
	return fmt.Sprintf("%s/ のサブディレクトリは %d 段までにする", top, depth)
}

// checkFlatDirs は placeDirs の下で、許す段数を超えたディレクトリと
// kebab-case でないディレクトリ名を報告する。org を含まないディレクト
// リは org ファイルの配置の検査に現れないので、ファイルの一覧ではなく
// ディレクトリそのものを見る。
func checkFlatDirs(fsys fs.FS) ([]Problem, error) {
	var problems []Problem
	for _, d := range placeDirs {
		ps, err := checkSubdirs(fsys, d.name, d.name, d.depth)
		if err != nil {
			return nil, err
		}
		problems = append(problems, ps...)
	}
	return problems, nil
}

func checkSubdirs(fsys fs.FS, top, dir string, depth int) ([]Problem, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var problems []Problem
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		p := path.Join(dir, e.Name())
		switch {
		case depth == 0:
			problems = append(problems, Problem{Path: p, Message: subdirMessage(top)})
		case !dirSlugRe.MatchString(e.Name()):
			problems = append(problems, Problem{Path: p, Message: top + "/ のサブディレクトリ名は英語 kebab-case スラグにする"})
		default:
			ps, err := checkSubdirs(fsys, top, p, depth-1)
			if err != nil {
				return nil, err
			}
			problems = append(problems, ps...)
		}
	}
	return problems, nil
}
