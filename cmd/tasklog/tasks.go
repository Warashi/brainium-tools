package main

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Warashi/brainium-tools/internal/orgedit"
	"github.com/Warashi/brainium-tools/internal/tasklog"
	"github.com/Warashi/brainium-tools/internal/taskorg"
	"github.com/Warashi/brainium-tools/internal/taskpick"
	"github.com/Warashi/brainium-tools/internal/taskstate"
)

func init() {
	for _, name := range []string{"todo", "move", "work", "journal"} {
		order = append(order, name)
	}
	commands["todo"] = todoCommand
	commands["move"] = moveCommand
	commands["work"] = workCommand
	commands["journal"] = journalCommand
}

// task は view と ID の task を返す。
func (c *context) task(id string) (*tasklog.View, *tasklog.Task, error) {
	v, err := c.view()
	if err != nil {
		return nil, nil, err
	}
	t, ok := v.Tasks[id]
	if !ok || id == "" || strings.HasPrefix(id, tasklog.ReservedPrefix) {
		return nil, nil, fmt.Errorf("ID %s の task が無い", id)
	}
	return v, t, nil
}

func stamp(c *context) string { return c.now().Format("[2006-01-02 Mon 15:04]") }

var todoCommand = command{
	usage: "todo ID STATE  TODO 状態を STATE(TODO・WIP・DONE・CANCELLED)にしてコミットする。完了なら closed を書き、SCHEDULED か DEADLINE に repeater があれば進めて TODO に戻す",
	run: func(c *context, args []string) error {
		if len(args) != 2 {
			return errUsage
		}
		_, t, err := c.task(args[0])
		if err != nil {
			return err
		}
		writes, err := taskstate.Writes(t, args[1], c.now())
		if err != nil {
			return err
		}
		return c.write(fmt.Sprintf("task: 「%s」を %s にする", t.Fields["title"], args[1]), writes)
	},
}

var moveCommand = command{
	usage: "move ID LIST [-before ID | -after ID]  task を LIST(Next・Waiting・Someday・inbox・archive・discarded)の末尾か、指した task の前後に移してコミットする。discarded は notes へ書き写したか捨てた capture",
	run: func(c *context, args []string) error {
		if len(args) != 2 && len(args) != 4 {
			return errUsage
		}
		v, t, err := c.task(args[0])
		if err != nil {
			return err
		}
		list := args[1]
		if !slices.Contains(tasklog.Lists, list) {
			return fmt.Errorf("list %q は無い。%s のどれか", list, strings.Join(tasklog.Lists, "・"))
		}
		var others []*tasklog.Task
		for _, o := range taskpick.In(v.Tasks, list) {
			if o.ID != t.ID {
				others = append(others, o)
			}
		}
		order, err := place(others, args[2:])
		if err != nil {
			return err
		}
		return c.write(fmt.Sprintf("task: 「%s」を %s に移す", t.Fields["title"], list), []tasklog.Write{
			{Task: t.ID, Key: "list", Value: list},
			{Task: t.ID, Key: "order", Value: strconv.FormatFloat(order, 'f', -1, 64)},
		})
	},
}

// place は並んだ others の中で、where(無し・-before ID・-after ID)の位置
// の order を返す。間に入れるときは前後の order の中間にする。
func place(others []*tasklog.Task, where []string) (float64, error) {
	if len(where) == 0 {
		if len(others) == 0 {
			return 1, nil
		}
		return taskpick.Order(others[len(others)-1]) + 1, nil
	}
	if len(where) != 2 || where[0] != "-before" && where[0] != "-after" {
		return 0, errUsage
	}
	i := slices.IndexFunc(others, func(o *tasklog.Task) bool { return o.ID == where[1] })
	if i < 0 {
		return 0, fmt.Errorf("移し先の list に ID %s の task が無い", where[1])
	}
	if where[0] == "-after" {
		i++
	}
	switch {
	case i == 0:
		return taskpick.Order(others[0]) - 1, nil
	case i == len(others):
		return taskpick.Order(others[i-1]) + 1, nil
	}
	return (taskpick.Order(others[i-1]) + taskpick.Order(others[i])) / 2, nil
}

var workCommand = command{
	usage: "work ID  task の prop:WORKING に今の時刻を書いてコミットする(着手の印)。外すときは set ID prop:WORKING=",
	run: func(c *context, args []string) error {
		if len(args) != 1 {
			return errUsage
		}
		_, t, err := c.task(args[0])
		if err != nil {
			return err
		}
		return c.write(fmt.Sprintf("task: 「%s」に着手中の印を付ける", t.Fields["title"]), []tasklog.Write{
			{Task: t.ID, Key: "prop:WORKING", Value: stamp(c)},
		})
	},
}

var journalCommand = command{
	usage: "journal ID  inbox の entry を prop:CAPTURED の日付のデイリーノートへ org で書いてコミットし、イベント側の list を journal にする",
	run: func(c *context, args []string) error {
		if len(args) != 1 {
			return errUsage
		}
		_, t, err := c.task(args[0])
		if err != nil {
			return err
		}
		if t.Fields["list"] != "inbox" {
			return fmt.Errorf("ID %s は inbox に無い(list: %s)", t.ID, t.Fields["list"])
		}
		captured := t.Fields["prop:CAPTURED"]
		if captured == "" {
			return errors.New("prop:CAPTURED が無い")
		}
		// 他のセッションの書きかけのデイリーノートを自分のコミットに混ぜない
		note, err := orgedit.JournalPath(captured)
		if err != nil {
			return err
		}
		if st, err := c.git("status", "--porcelain", "--", note); err != nil || st != "" {
			if err == nil {
				err = fmt.Errorf("%s にまだコミットされていない変更がある。他のセッションのコミットを待ってから呼び直す", note)
			}
			return err
		}
		env := orgedit.DefaultEnv()
		env.Now, env.NewID = c.now(), c.newID
		changed, err := orgedit.JournalText(c.root, env, taskorg.Render(t, 1), captured)
		if err != nil {
			return err
		}
		// journal の org と list の書き換えを 1 つのコミットにする。分けると、
		// 間の状態で同じ ID が journal と inbox の両方に残る
		return c.write(fmt.Sprintf("refile: 「%s」を journal に送る", t.Fields["title"]),
			[]tasklog.Write{{Task: t.ID, Key: "list", Value: tasklog.JournalList}}, changed...)
	},
}
