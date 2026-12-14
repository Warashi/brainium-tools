// Package taskstate は task の TODO 状態を変える書き込みを決める。完了
// にしたときの CLOSED と、repeater 付きの SCHEDULED・DEADLINE を進めて
// 未完了に戻す動き(org-auto-repeat-maybe)を受け持つ。
package taskstate

import (
	"fmt"
	"slices"
	"time"

	"github.com/Warashi/brainium-tools/internal/org"
	"github.com/Warashi/brainium-tools/internal/tasklog"
)

// brainium の #+todo: TODO WIP | DONE CANCELLED。
var (
	Open   = []string{"TODO", "WIP"}
	Closed = []string{"DONE", "CANCELLED"}
)

// Valid は state が TODO 状態として書けるかを返す。
func Valid(state string) bool {
	return slices.Contains(Open, state) || slices.Contains(Closed, state)
}

// Writes は t を now に state にする書き込みを返す。完了にすると closed
// に now を書き、未完了にすると closed を消す。SCHEDULED か DEADLINE に
// repeater があれば、完了の state を記録した後に repeater のあるものを進め、
// prop:REPEAT_TO_STATE か TODO に戻し、prop:LAST_REPEAT に now を書く。
func Writes(t *tasklog.Task, state string, now time.Time) ([]tasklog.Write, error) {
	if !Valid(state) {
		return nil, fmt.Errorf("状態 %q は無い。%v か %v", state, Open, Closed)
	}
	w := func(k, v string) tasklog.Write { return tasklog.Write{Task: t.ID, Key: k, Value: v} }
	stamp := now.Format("[2006-01-02 Mon 15:04]")
	if !slices.Contains(Closed, state) {
		return []tasklog.Write{w("state", state), w("closed", "")}, nil
	}
	var shifted []tasklog.Write
	for _, k := range []string{"scheduled", "deadline"} {
		ts, ok := org.ParseTimestamp(t.Fields[k])
		mark, n, unit, repeats := ts.Repeater()
		if !ok || !repeats {
			continue
		}
		if unit == "h" {
			return nil, fmt.Errorf("時間単位の repeater %s は扱えない", ts)
		}
		shifted = append(shifted, w(k, shift(ts, mark, n, unit, now).String()))
	}
	if len(shifted) == 0 {
		return []tasklog.Write{w("state", state), w("closed", stamp)}, nil
	}
	to := "TODO"
	if v := t.Fields["prop:REPEAT_TO_STATE"]; slices.Contains(Open, v) {
		to = v
	}
	writes := append([]tasklog.Write{w("state", state)}, shifted...)
	return append(writes, w("prop:LAST_REPEAT", stamp), w("closed", ""), w("state", to)), nil
}

// shift は repeater に従って日付を進める。.+ は今日から、++ は今日より後
// になるまで、+ は元の日付から 1 回分進める。
func shift(ts org.Timestamp, mark string, n int, unit string, now time.Time) org.Timestamp {
	date, err := time.ParseInLocation("2006-01-02", ts.Date, now.Location())
	if err != nil {
		return ts
	}
	add := func(t time.Time) time.Time {
		switch unit {
		case "d":
			return t.AddDate(0, 0, n)
		case "w":
			return t.AddDate(0, 0, 7*n)
		case "m":
			return t.AddDate(0, n, 0)
		}
		return t.AddDate(n, 0, 0)
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	switch mark {
	case ".+":
		date = add(today)
	case "++":
		date = add(date)
		for !date.After(today) {
			date = add(date)
		}
	default:
		date = add(date)
	}
	ts.Date, ts.Day = date.Format("2006-01-02"), date.Format("Mon")
	return ts
}
