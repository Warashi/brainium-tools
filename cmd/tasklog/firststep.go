package main

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/Warashi/brainium-tools/internal/org"
	"github.com/Warashi/brainium-tools/internal/tasklog"
	"github.com/Warashi/brainium-tools/internal/taskpick"
)

func init() {
	for name, cmd := range map[string]command{
		"next":      nextCommand,
		"current":   currentCommand,
		"step":      stepCommand,
		"drop-step": dropStepCommand,
		"done":      doneCommand,
		"claude":    claudeCommand,
	} {
		commands[name] = cmd
	}
	order = append(order, "next", "current", "step", "drop-step", "done", "claude")
}

// firstStep は first-step が渡した一手を持つ予約した ID。一手は全体で 1
// つなので、task ごとのキーでなく 1 つのキー current に「task の ID・タ
// ブ・一手」を置く。task ごとに置くと、2 つの clone の一手が合流後に両
// 方残る。
const firstStep = tasklog.ReservedPrefix + "first-step"

// current は渡してある一手の task と一手を返す。無ければ t が nil。
func current(v *tasklog.View) (t *tasklog.Task, step string) {
	s, ok := v.Tasks[firstStep]
	if !ok {
		return nil, ""
	}
	id, step, _ := strings.Cut(s.Fields["current"], "\t")
	return v.Tasks[id], step
}

func (c *context) requireCurrent() (*tasklog.View, *tasklog.Task, string, error) {
	v, err := c.view()
	if err != nil {
		return nil, nil, "", err
	}
	t, step := current(v)
	if t == nil {
		return nil, nil, "", errors.New("渡してある一手が無い")
	}
	return v, t, step, nil
}

func setStep(t *tasklog.Task, step string) tasklog.Write {
	if t == nil {
		return tasklog.Write{Task: firstStep, Key: "current"}
	}
	return tasklog.Write{Task: firstStep, Key: "current", Value: t.ID + "\t" + step}
}

// printPicked は status と task を show の形で出す。extra は id の行の前
// に足す行。
func printPicked(w io.Writer, status string, t *tasklog.Task, step string, extra ...string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "status: %s\n", status)
	if step != "" {
		fmt.Fprintf(&b, "current_step: %s\n", step)
	}
	for _, line := range extra {
		b.WriteString(line + "\n")
	}
	b.WriteString(showTask(t))
	_, err := io.WriteString(w, b.String())
	return err
}

var nextCommand = command{
	usage: "next [-keep-working ID]...  一手を切り出す task を選んで出す。Next に候補が無ければ Someday の 1 件を Next の末尾に移してコミットする",
	run: func(c *context, args []string) error {
		var keep []string
		for len(args) > 0 {
			if len(args) < 2 || args[0] != "-keep-working" {
				return errUsage
			}
			keep, args = append(keep, args[1]), args[2:]
		}
		v, err := c.view()
		if err != nil {
			return err
		}
		var ended []string
		for _, t := range taskpick.Ended(v.Tasks, c.now()) {
			ended = append(ended, fmt.Sprintf("ended: %s %s", t.ID, t.Fields["title"]))
		}
		p := taskpick.Choose(v.Tasks, c.now(), keep)
		if p.Status == taskpick.None {
			_, err := fmt.Fprintln(c.out, strings.Join(append([]string{"status: none"}, ended...), "\n"))
			return err
		}
		if p.FromSomeday {
			order, err := place(taskpick.In(v.Tasks, taskpick.NextList), nil)
			if err != nil {
				return err
			}
			err = c.write(fmt.Sprintf("task: 「%s」を Someday から Next に上げる", p.Task.Fields["title"]), []tasklog.Write{
				{Task: p.Task.ID, Key: "list", Value: taskpick.NextList},
				{Task: p.Task.ID, Key: "order", Value: strconv.FormatFloat(order, 'f', -1, 64)},
			})
			if err != nil {
				return err
			}
			if v, err = c.view(); err != nil {
				return err
			}
			p.Task = v.Tasks[p.Task.ID]
		}
		return printPicked(c.out, string(p.Status), p.Task, "", ended...)
	},
}

var currentCommand = command{
	usage: "current  渡してある一手(current_step)とその task を出す。無ければ status: none",
	run: func(c *context, args []string) error {
		if len(args) != 0 {
			return errUsage
		}
		v, err := c.view()
		if err != nil {
			return err
		}
		t, step := current(v)
		if t == nil {
			_, err := fmt.Fprintln(c.out, "status: none")
			return err
		}
		return printPicked(c.out, "current", t, step)
	},
}

var stepCommand = command{
	usage: "step ID STEP  ID の task の一手を STEP にしてコミットする。渡してある一手は全体で 1 つなので、前の一手は置き換わる",
	run: func(c *context, args []string) error {
		if len(args) != 2 || strings.TrimSpace(args[1]) == "" || strings.ContainsAny(args[1], "\t\n") {
			return errUsage
		}
		_, t, err := c.task(args[0])
		if err != nil {
			return err
		}
		return c.write(fmt.Sprintf("task: 「%s」の一手を渡す", t.Fields["title"]), []tasklog.Write{setStep(t, args[1])})
	},
}

var dropStepCommand = command{
	usage: "drop-step  渡してある一手を取り下げてコミットする",
	run: func(c *context, args []string) error {
		if len(args) != 0 {
			return errUsage
		}
		_, t, _, err := c.requireCurrent()
		if err != nil {
			return err
		}
		return c.write(fmt.Sprintf("task: 「%s」の一手を取り下げる", t.Fields["title"]), []tasklog.Write{setStep(nil, "")})
	},
}

var doneCommand = command{
	usage: "done  渡してある一手を終え、終えた一手を inbox に capture してコミットし、その task を出す。repeater 付きの task は capture しない",
	run: func(c *context, args []string) error {
		if len(args) != 0 {
			return errUsage
		}
		_, t, step, err := c.requireCurrent()
		if err != nil {
			return err
		}
		writes := []tasklog.Write{setStep(nil, "")}
		if !taskpick.Repeating(t) {
			id := c.newID()
			writes = append(writes,
				tasklog.Write{Task: id, Key: "list", Value: "inbox"},
				tasklog.Write{Task: id, Key: "title", Value: step},
				tasklog.Write{Task: id, Key: "prop:CAPTURED", Value: stamp(c)},
				tasklog.Write{Task: id, Key: "body", Value: "[[id:" + t.ID + "][" + linkDescription(t.Fields["title"]) + "]] の一手。"},
			)
		}
		if err := c.write(fmt.Sprintf("task: 「%s」の一手を終える", t.Fields["title"]), writes); err != nil {
			return err
		}
		_, t, err = c.task(t.ID)
		if err != nil {
			return err
		}
		return printPicked(c.out, "done", t, "")
	},
}

var claudeCommand = command{
	usage: "claude  渡してある一手の task を Claude が進めているとして、一手を取り下げ prop:WORKING に今の時刻を書いてコミットする。prop:REPO が要る",
	run: func(c *context, args []string) error {
		if len(args) != 0 {
			return errUsage
		}
		_, t, _, err := c.requireCurrent()
		if err != nil {
			return err
		}
		if len(taskpick.Repos(t)) == 0 {
			return fmt.Errorf("「%s」の prop:REPO が無い。Claude を起動するリポジトリを tasklog set %s prop:REPO=<リポジトリ> で付けてから呼び直す", t.Fields["title"], t.ID)
		}
		return c.write(fmt.Sprintf("task: 「%s」を Claude に渡し、着手中の印を付ける", t.Fields["title"]), []tasklog.Write{
			setStep(nil, ""),
			{Task: t.ID, Key: "prop:WORKING", Value: stamp(c)},
		})
	},
}

// linkDescription は見出しをリンクの説明に入れられる形にする。リンクの
// 説明にリンクは入れられないので、見出しのリンクは Emacs が表示する文
// 字列に置き換え、残った [ ] を除く。
func linkDescription(heading string) string {
	src := "* " + heading
	s := org.LinkTexts(src, org.Parse(src), len("* "), len(src))
	return strings.NewReplacer("[", "", "]", "").Replace(s)
}
