package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// commit は paths(ファイルかディレクトリ)の今の内容を、HEAD の上の 1
// つのコミットにする。
//
// git commit -- <path> は使わない。同じ作業ツリーで別のセッションが
// git add と git commit -- <path> を並行して呼ぶと、どちらかの add が
// index から消えることがある(git 2.47.3 で再現)。そこで自分専用の
// index でコミットを作って HEAD を比較つきで進め、共有の index には最後
// に dir の行を合わせるだけにする。
func (c *context) commit(message string, paths ...string) error {
	gitDir, err := c.git("rev-parse", "--absolute-git-dir")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(gitDir, "tasklog"), 0o755); err != nil {
		return err
	}
	index, err := os.CreateTemp(filepath.Join(gitDir, "tasklog"), "index-*")
	if err != nil {
		return err
	}
	index.Close()
	defer os.Remove(index.Name())
	// git は空のファイルを index として読めないので、read-tree に作らせる
	os.Remove(index.Name())
	env := []string{"GIT_INDEX_FILE=" + index.Name()}
	deadline := time.Now().Add(c.lockWait)
	if err := retry(deadline, func() error { return c.commitOnce(env, message, paths) }); err != nil {
		return err
	}
	// 共有の index の paths を HEAD に合わせる。古いままだと、status が
	// paths を「HEAD から戻す変更」として出す。
	return retry(deadline, func() error { _, err := c.git(append([]string{"add", "--"}, paths...)...); return err })
}

// retry は、別の git がロックを持っている間 deadline まで fn をやり直す。
func retry(deadline time.Time, fn func() error) error {
	for {
		err := fn()
		if err == nil || !errors.Is(err, errHeadMoved) && !lockBusy(err) || time.Now().After(deadline) {
			return err
		}
		time.Sleep(50 * time.Millisecond)
	}
}

var errHeadMoved = errors.New("HEAD moved")

func (c *context) commitOnce(env []string, message string, paths []string) error {
	head, err := c.git("rev-parse", "--verify", "HEAD")
	if err != nil {
		return err
	}
	if _, err := c.gitEnv(env, "read-tree", head); err != nil {
		return err
	}
	if _, err := c.gitEnv(env, append([]string{"add", "--"}, paths...)...); err != nil {
		return err
	}
	tree, err := c.gitEnv(env, "write-tree")
	if err != nil {
		return err
	}
	// 同じ作業ツリーの別の書き手が先にコミットに含めていれば、差分は無い
	if old, err := c.git("rev-parse", head+"^{tree}"); err != nil || old == tree {
		return err
	}
	commit, err := c.git("commit-tree", tree, "-p", head, "-m", message)
	if err != nil {
		return err
	}
	if _, err := c.git("update-ref", "-m", "tasklog: "+message, "HEAD", commit, head); err != nil {
		if strings.Contains(err.Error(), "cannot lock ref") {
			return errHeadMoved
		}
		return err
	}
	return nil
}

// lockBusy は err が別の git の持つロックによる失敗かを返す。
func lockBusy(err error) bool {
	s := err.Error()
	return strings.Contains(s, "index.lock") || strings.Contains(s, "cannot lock ref")
}
