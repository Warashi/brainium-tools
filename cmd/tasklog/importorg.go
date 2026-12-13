package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Warashi/brainium-tools/internal/orgimport"
	"github.com/Warashi/brainium-tools/internal/tasklog"
)

func init() {
	commands["import-org"] = importOrgCommand
	order = append(order, "import-org")
}

// firstSeen は heading の行を file に足したコミットの時刻を返す。
func (c *context) firstSeen(file, heading string) (time.Time, error) {
	out, err := c.git("log", "--reverse", "--format=%at", "-S", heading, "--", file)
	if err != nil {
		return time.Time{}, err
	}
	first, _, _ := strings.Cut(out, "\n")
	if first == "" {
		return time.Time{}, errors.New("git の履歴にも無い")
	}
	sec, err := strconv.ParseInt(first, 10, 64)
	return time.Unix(sec, 0), err
}

// importOrgCommand は移行で 1 回だけ使う。移行が済めば orgimport と一緒
// に捨てる。
var importOrgCommand = command{
	usage: "import-org  tasks.org・inbox.org・tasks.org_archive の task を tasks/events/ に移してコミットする。移したファイルは消さない",
	run: func(c *context, args []string) error {
		if len(args) != 0 {
			return errUsage
		}
		dir := tasklog.Dir(c.root)
		if _, err := os.Stat(dir); err == nil {
			return fmt.Errorf("%s が既にある。移行はイベントログを書き始める前に 1 回だけ行う", dir)
		}
		events, err := orgimport.Events(c.root, c.firstSeen)
		if err != nil {
			return err
		}
		slices.SortStableFunc(events, func(a, b tasklog.Event) int { return a.Clock.Compare(b.Clock) })
		files := map[string]*bytes.Buffer{}
		for _, e := range events {
			year, week := time.UnixMilli(e.Wall).UTC().ISOWeek()
			name := fmt.Sprintf("%04d-W%02d.jsonl", year, week)
			if files[name] == nil {
				files[name] = &bytes.Buffer{}
			}
			b, err := json.Marshal(e)
			if err != nil {
				return err
			}
			files[name].Write(append(b, '\n'))
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		files[".gitattributes"] = bytes.NewBufferString(tasklog.Attributes)
		for name, buf := range files {
			if err := os.WriteFile(filepath.Join(dir, name), buf.Bytes(), 0o644); err != nil {
				return err
			}
		}
		if _, err := c.git("add", "--", dir); err != nil {
			return err
		}
		if _, err := c.git("commit", "-q", "-m", "task: org の task・inbox・archive をイベントログに移す", "--", dir); err != nil {
			return err
		}
		_, err = fmt.Fprintf(c.out, "%d events, %d tasks, %d files\n", len(events), len(tasklog.Fold(events)), len(files)-1)
		return err
	},
}
