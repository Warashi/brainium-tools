// Command tasklog は task と inbox を、clone ごとの追記ログのイベント
// として読み書きする。書き込みは replica のロックの中で追記とコミットま
// で行うので、同じ作業ツリーの複数のセッションが並行して呼べる。
//
//	tasklog [-C DIR] <subcommand> [args]
//
// 追記はできたがコミットできなかったときは終了コード 3 で終わる。書き込
// みは済んでいるので、やり直さない。
package main

import (
	"cmp"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Warashi/brainium-tools/internal/repo"
	"github.com/Warashi/brainium-tools/internal/tasklog"
	"github.com/Warashi/brainium-tools/internal/taskorg"
	"github.com/Warashi/brainium-tools/internal/taskpick"
)

// context はサブコマンドが共有する実行時の値。
type context struct {
	root  string
	now   func() time.Time
	newID func() string
	in    io.Reader
	out   io.Writer
	// lockWait は、別の git が index か HEAD のロックを持っている間、コ
	// ミットを待つ長さ。
	lockWait time.Duration
}

type command struct {
	usage string
	run   func(c *context, args []string) error
}

var commands = map[string]command{
	"capture": captureCommand,
	"set":     setCommand,
	"show":    showCommand,
	"list":    listCommand,
}

var order = []string{"capture", "set", "show", "list"}

func main() {
	err := run(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "tasklog:", err)
	}
	var uncommitted *tasklog.UncommittedError
	switch {
	case errors.As(err, &uncommitted):
		os.Exit(3)
	case err != nil:
		os.Exit(2)
	}
}

func run(args []string) error {
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	if len(args) >= 2 && args[0] == "-C" {
		dir, args = args[1], args[2:]
	}
	root, err := repo.Root(dir)
	if err != nil {
		return err
	}
	return execute(&context{root: root, now: time.Now, newID: newUUID, in: os.Stdin, out: os.Stdout, lockWait: 10 * time.Second}, args)
}

func execute(c *context, args []string) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "help" {
		fmt.Fprintln(c.out, "使い方: tasklog [-C DIR] <subcommand> [args]")
		for _, name := range order {
			fmt.Fprintf(c.out, "  %s\n", commands[name].usage)
		}
		return nil
	}
	cmd, ok := commands[args[0]]
	if !ok {
		return fmt.Errorf("サブコマンド %q は無い。tasklog help で一覧を出す", args[0])
	}
	if err := cmd.run(c, args[1:]); errors.Is(err, errUsage) {
		return fmt.Errorf("引数が違う。使い方: %s", cmd.usage)
	} else {
		return err
	}
}

var errUsage = errors.New("usage")

// git は root で git を実行し、標準出力を返す。
func (c *context) git(args ...string) (string, error) {
	return c.gitEnv(nil, args...)
}

// gitEnv は env を足した環境で git を実行する。
func (c *context) gitEnv(env []string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", c.root}, args...)...)
	// 読むだけの git が index を書き戻して、その間に別のセッションが add
	// した内容を消さないように。
	cmd.Env = append(append(os.Environ(), "GIT_OPTIONAL_LOCKS=0"), env...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(string(out)), nil
}

// log は、書いたログと also(ほかに書いたファイル)を message で 1 つの
// コミットにする Log を返す。
func (c *context) log(message string, also ...string) tasklog.Log {
	return tasklog.Log{Root: c.root, Commit: func(dir string) error { return c.commit(message, append(also, dir)...) }}
}

// view は投影を clone ごとのキャッシュから開く。
func (c *context) view() (*tasklog.View, error) {
	cache, err := c.git("rev-parse", "--git-path", "tasklog/view.json")
	if err != nil {
		return nil, err
	}
	if !filepath.IsAbs(cache) {
		cache = filepath.Join(c.root, cache)
	}
	return tasklog.OpenView(cache, tasklog.Log{Root: c.root})
}

// write は writes を 1 回の追記とコミットにする。also は同じコミットに
// 入れる、ほかに書いたファイル。
func (c *context) write(message string, writes []tasklog.Write, also ...string) error {
	v, err := c.view()
	if err != nil {
		return err
	}
	_, err = c.log(message, also...).Append(c.now(), v.Seen, writes)
	return err
}

var captureCommand = command{
	usage: "capture -title TITLE < BODY  inbox に entry を足してコミットし、新しい ID を出す。BODY が空か空白だけなら何も書かない",
	run: func(c *context, args []string) error {
		if len(args) != 2 || args[0] != "-title" || strings.TrimSpace(args[1]) == "" {
			return errUsage
		}
		body, err := io.ReadAll(c.in)
		if err != nil {
			return err
		}
		if strings.TrimSpace(string(body)) == "" {
			return errors.New("本文が無い。本文は標準入力で渡す")
		}
		id := c.newID()
		err = c.write("inbox: 「"+args[1]+"」を capture する", []tasklog.Write{
			{Task: id, Key: "list", Value: "inbox"},
			{Task: id, Key: "title", Value: args[1]},
			{Task: id, Key: "prop:CAPTURED", Value: c.now().Format("[2006-01-02 Mon 15:04]")},
			{Task: id, Key: "body", Value: strings.TrimRight(string(body), "\n")},
		})
		var uncommitted *tasklog.UncommittedError
		if err != nil && !errors.As(err, &uncommitted) {
			return err
		}
		if _, werr := fmt.Fprintln(c.out, id); werr != nil {
			return werr
		}
		return err
	},
}

// fixedKeys は tag: と prop: 以外に書けるキー。
var fixedKeys = []string{"title", "state", "priority", "scheduled", "deadline", "closed", "body", "list", "order"}

func validKey(k string) bool {
	if name, ok := strings.CutPrefix(k, "tag:"); ok {
		return name != "" && !strings.ContainsAny(name, " \t\n:")
	}
	if name, ok := strings.CutPrefix(k, "prop:"); ok {
		return name != "" && !strings.ContainsAny(name, " \t\n:")
	}
	return slices.Contains(fixedKeys, k)
}

var setCommand = command{
	usage: "set ID KEY=VALUE...  キーを書いてコミットする。VALUE が空なら消す。body=- は本文を標準入力から読む。KEY は " + strings.Join(fixedKeys, "・") + "・tag:<名前>・prop:<名前>",
	run: func(c *context, args []string) error {
		if len(args) < 2 {
			return errUsage
		}
		id := args[0]
		v, err := c.view()
		if err != nil {
			return err
		}
		t, ok := v.Tasks[id]
		if !ok {
			return fmt.Errorf("ID %s の task が無い", id)
		}
		var writes []tasklog.Write
		var keys []string
		for _, kv := range args[1:] {
			k, val, ok := strings.Cut(kv, "=")
			if !ok || !validKey(k) {
				return fmt.Errorf("%q は KEY=VALUE でないか、書けないキー", kv)
			}
			if k == "list" && !slices.Contains(tasklog.Lists, val) {
				return fmt.Errorf("list %q は無い。%s のどれか", val, strings.Join(tasklog.Lists, "・"))
			}
			if k == "body" && val == "-" {
				b, err := io.ReadAll(c.in)
				if err != nil {
					return err
				}
				val = strings.TrimRight(string(b), "\n")
				if val == "" {
					return errors.New("body=- の標準入力が空。本文を消すなら body= と書く")
				}
			}
			writes = append(writes, tasklog.Write{Task: id, Key: k, Value: val})
			keys = append(keys, k)
		}
		return c.write(fmt.Sprintf("task: 「%s」の %s を書き換える", t.Fields["title"], strings.Join(keys, "・")), writes)
	},
}

var showCommand = command{
	usage: "show ID  task のキーを 1 行ずつ出し、最後に本文を出す",
	run: func(c *context, args []string) error {
		if len(args) != 1 {
			return errUsage
		}
		v, err := c.view()
		if err != nil {
			return err
		}
		t, ok := v.Tasks[args[0]]
		if !ok {
			return fmt.Errorf("ID %s の task が無い", args[0])
		}
		_, err = io.WriteString(c.out, showTask(t))
		return err
	},
}

// showTask は task のキーを「キー: 値」の行で名前の順に並べ、最後に空
// 行と本文を置く。
func showTask(t *tasklog.Task) string {
	var b strings.Builder
	fmt.Fprintf(&b, "id: %s\n", t.ID)
	keys := slices.Sorted(func(yield func(string) bool) {
		for k := range t.Fields {
			if k != "body" && !yield(k) {
				return
			}
		}
	})
	for _, k := range keys {
		fmt.Fprintf(&b, "%s: %s\n", k, t.Fields[k])
	}
	if body := t.Fields["body"]; body != "" {
		fmt.Fprintf(&b, "\n%s\n", body)
	}
	return b.String()
}

var listCommand = command{
	usage: "list [LIST...]  task を「ID list state priority title tags」のタブ区切りで、list・order・ID の順に出す。LIST で絞る",
	run: func(c *context, args []string) error {
		v, err := c.view()
		if err != nil {
			return err
		}
		var ts []*tasklog.Task
		for _, t := range v.Tasks {
			if strings.HasPrefix(t.ID, tasklog.ReservedPrefix) {
				continue
			}
			if len(args) == 0 || slices.Contains(args, t.Fields["list"]) {
				ts = append(ts, t)
			}
		}
		slices.SortFunc(ts, func(a, b *tasklog.Task) int {
			return cmp.Or(strings.Compare(a.Fields["list"], b.Fields["list"]), taskpick.ByOrder(a, b))
		})
		var b strings.Builder
		for _, t := range ts {
			f := t.Fields
			fmt.Fprintf(&b, "%s\t%s\t%s\t%s\t%s\t%s\n", t.ID, f["list"], f["state"], f["priority"], f["title"], strings.Join(taskorg.Tags(t), " "))
		}
		_, err = io.WriteString(c.out, b.String())
		return err
	},
}

// newUUID は小文字の UUID v4 を返す。org-id と同じ形にして、notes から
// [[id:...]] で引けるようにする。
func newUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
