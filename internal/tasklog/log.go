package tasklog

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"syscall"
	"time"
)

// Log はリポジトリ Root の tasks/events/<Replica>/<YYYY-MM>.jsonl に積
// むイベントログ。Replica はこの clone の名前で、書くのは自分の名前の
// ディレクトリだけにする。
type Log struct {
	Root    string
	Replica string
}

// Write は Append に渡す 1 つの書き込み。時計は Append が振る。
type Write struct {
	Task, Key, Value string
}

var replicaName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

func (l Log) dir() string { return filepath.Join(l.Root, "tasks", "events") }

// Append は writes に時計を振り、now の月のファイルへ 1 行ずつ追記して、
// そのパスを返す。時計は、自分の最後の書き込みと seen(読んだ中で最も
// 後の時計)の両方より後にする。同じ clone の並行する書き手は replica
// のディレクトリの flock で直列にする。
func (l Log) Append(now time.Time, seen Clock, writes []Write) (string, error) {
	if !replicaName.MatchString(l.Replica) {
		return "", fmt.Errorf("replica 名 %q は英小文字・数字・ハイフンに限る", l.Replica)
	}
	dir := filepath.Join(l.dir(), l.Replica)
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
	last, err := l.lastClock(dir)
	if err != nil {
		return "", err
	}
	clock := Clock{Wall: now.UnixMilli(), Replica: l.Replica}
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
	path := filepath.Join(dir, now.UTC().Format("2006-01")+".jsonl")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return "", err
	}
	if _, err := f.Write(buf.Bytes()); err != nil {
		f.Close()
		return "", err
	}
	return path, f.Close()
}

// lastClock は dir の最新の月のファイルの最後のイベントの時計を返す。
func (l Log) lastClock(dir string) (Clock, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	if err != nil || len(files) == 0 {
		return Clock{}, err
	}
	events, _, err := readFrom(slices.Max(files), 0)
	if err != nil || len(events) == 0 {
		return Clock{}, err
	}
	return events[len(events)-1].Clock, nil
}

func latest(cs ...Clock) Clock {
	return slices.MaxFunc(cs, Clock.Compare)
}

// Scan は全 replica のログを、offsets(パスごとの読み終えたバイト位置)
// の続きから読む。読んだイベントと、進めた offsets を返す。改行で終わっ
// ていない末尾の行は書きかけとみなし、読まずに次回へ残す。
func (l Log) Scan(offsets map[string]int64) ([]Event, map[string]int64, error) {
	files, err := filepath.Glob(filepath.Join(l.dir(), "*", "*.jsonl"))
	if err != nil {
		return nil, nil, err
	}
	slices.Sort(files)
	next := maps.Clone(offsets)
	if next == nil {
		next = map[string]int64{}
	}
	var events []Event
	for _, path := range files {
		es, end, err := readFrom(path, next[path])
		if err != nil {
			return nil, nil, err
		}
		events = append(events, es...)
		next[path] = end
	}
	return events, next, nil
}

func readFrom(path string, offset int64) ([]Event, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return nil, 0, err
	}
	b, err := io.ReadAll(f)
	if err != nil {
		return nil, 0, err
	}
	b = b[:bytes.LastIndexByte(b, '\n')+1]
	var events []Event
	for i, line := range bytes.Split(bytes.TrimSuffix(b, []byte("\n")), []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var e Event
		if err := json.Unmarshal(line, &e); err != nil {
			return nil, 0, fmt.Errorf("%s: %d 行目(offset %d から): %w", path, i+1, offset, err)
		}
		events = append(events, e)
	}
	return events, offset + int64(len(b)), nil
}
