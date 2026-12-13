package tasklog

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"time"
)

// Log はリポジトリ Root の tasks/events/<ISO 年>-W<週>.jsonl に積むイ
// ベントログ。全 clone が同じ週のファイルに追記し、clone 間の合流は同
// じディレクトリの .gitattributes の merge=union で両側の行を残す。週で
// 分けるのは、追記のたびにコミットされるファイルを小さく保つため。
type Log struct {
	Root string
	// Commit があれば、ログのディレクトリを渡してロックの中で呼ぶ。同じ
	// 作業ツリーの書き手の git 操作を直列にするため。ファイルでなくディ
	// レクトリを渡すのは、コミットに失敗して残った行が別の週のファイル
	// にあっても次の書き込みで入るように。
	Commit func(dir string) error
}

// Write は Append に渡す 1 つの書き込み。時計は Append が振る。
type Write struct {
	Task, Key, Value string
}

// Attributes は Log が初めて書くときに置く .gitattributes の中身。
const Attributes = "*.jsonl merge=union\n"

// Dir は root のイベントログのディレクトリを返す。
func Dir(root string) string { return filepath.Join(root, "tasks", "events") }

// Append は writes に時計を振り、now の週のファイルへ 1 行ずつ追記して、
// そのパスを返す。時計は、そのファイルの最も後の時計と seen(読んだ中で
// 最も後の時計)の両方より後にする。同じ作業ツリーの並行する書き手はロ
// グのディレクトリの flock で直列にする。
func (l Log) Append(now time.Time, seen Clock, writes []Write) (string, error) {
	dir := Dir(l.Root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	lock, err := os.Open(dir)
	if err != nil {
		return "", err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return "", err
	}
	attrs := filepath.Join(dir, ".gitattributes")
	if _, err := os.Stat(attrs); errors.Is(err, fs.ErrNotExist) {
		if err := os.WriteFile(attrs, []byte(Attributes), 0o644); err != nil {
			return "", err
		}
	}
	year, week := now.UTC().ISOWeek()
	path := filepath.Join(dir, fmt.Sprintf("%04d-W%02d.jsonl", year, week))
	last, err := l.lastClock()
	if err != nil {
		return "", err
	}
	clock := Clock{Wall: now.UnixMilli()}
	if base := latest(last, seen); clock.Wall <= base.Wall {
		clock.Wall, clock.Count = base.Wall, base.Count+1
	}
	var buf bytes.Buffer
	for _, w := range writes {
		b, err := json.Marshal(Event{Task: w.Task, Key: w.Key, Value: w.Value, Clock: clock})
		if err != nil {
			return "", err
		}
		buf.Write(b)
		buf.WriteByte('\n')
		clock.Count++
	}
	if err := dropTornLine(path); err != nil {
		return "", err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return "", err
	}
	if _, err := f.Write(buf.Bytes()); err != nil {
		f.Close()
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	if l.Commit != nil {
		if err := l.Commit(dir); err != nil {
			return path, &UncommittedError{Path: path, Err: err}
		}
	}
	return path, nil
}

// UncommittedError は、行は追記できたがコミットに失敗したことを表す。行
// はファイルに残り、次の書き込みのコミットに一緒に入る。
type UncommittedError struct {
	Path string
	Err  error
}

func (e *UncommittedError) Error() string {
	return fmt.Sprintf("%s に追記したがコミットできなかった。書き込みは済んでいるのでやり直さない(次の書き込みのコミットに入る): %v", e.Path, e.Err)
}

func (e *UncommittedError) Unwrap() error { return e.Err }

// dropTornLine は path の末尾にある改行で終わらない行を切り落とす。そ
// の行は落ちた書き手の書きかけで、続けて追記すると次の行と繋がって読め
// なくなる。ロックの中で呼ぶので、書いている途中の行ではない。
func dropTornLine(path string) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) || len(b) == 0 || b[len(b)-1] == '\n' {
		return nil
	}
	if err != nil {
		return err
	}
	return os.Truncate(path, int64(bytes.LastIndexByte(b, '\n')+1))
}

// lastClock は最新の週のファイルの中で最も後の時計を返す。union merge
// で行の順が入れ替わるので、末尾の行ではなく全体の最大を取る。
func (l Log) lastClock() (Clock, error) {
	files, err := l.Files()
	if err != nil || len(files) == 0 {
		return Clock{}, err
	}
	events, _, err := ReadFile(slices.Max(files))
	if err != nil {
		return Clock{}, err
	}
	var c Clock
	for _, e := range events {
		c = latest(c, e.Clock)
	}
	return c, nil
}

func latest(cs ...Clock) Clock {
	return slices.MaxFunc(cs, Clock.Compare)
}

// Files は全ての週のファイルを名前の順に返す。
func (l Log) Files() ([]string, error) {
	files, err := filepath.Glob(filepath.Join(Dir(l.Root), "*.jsonl"))
	slices.Sort(files)
	return files, err
}

// ReadAll は全ての週のファイルのイベントを返す。
func (l Log) ReadAll() ([]Event, error) {
	files, err := l.Files()
	if err != nil {
		return nil, err
	}
	var all []Event
	for _, path := range files {
		events, _, err := ReadFile(path)
		if err != nil {
			return nil, err
		}
		all = append(all, events...)
	}
	return all, nil
}

// ReadFile は path のイベントと、それを読んだ改行で終わる部分のバイト
// 列を返す。改行で終わっていない末尾の行は書きかけとみなして読まない。
func ReadFile(path string) ([]Event, []byte, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	b = b[:bytes.LastIndexByte(b, '\n')+1]
	events, err := Parse(path, b)
	return events, b, err
}

// Parse は 1 行 1 イベントの b を読む。path はエラーに出す名前。
func Parse(path string, b []byte) ([]Event, error) {
	var events []Event
	for i, line := range bytes.Split(bytes.TrimSuffix(b, []byte("\n")), []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var e Event
		if err := json.Unmarshal(line, &e); err != nil {
			return nil, fmt.Errorf("%s: %d 行目: %w", path, i+1, err)
		}
		events = append(events, e)
	}
	return events, nil
}
