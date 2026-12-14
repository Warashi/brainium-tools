// Package taskpick は tasklog の task から、first-step が次に一手を切
// り出す task を決める。並べ方と候補の条件は brainium の
// .claude/skills/first-step/rules.md に従う。
package taskpick

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Warashi/brainium-tools/internal/org"
	"github.com/Warashi/brainium-tools/internal/tasklog"
)

// NoRepo は、一手を実行するのにリポジトリが要らない task の prop:REPO
// の値。どの task とも衝突しない。
const NoRepo = "-"

// 候補を取る list。
const (
	NextList    = "Next"
	SomedayList = "Someday"
)

// Status は Pick の結果の種類。
type Status string

const (
	// Candidate は一手を切り出す task が決まったこと。
	Candidate Status = "candidate"
	// NeedRepo は決まった task に prop:REPO が無いこと。付けてから選び直す。
	NeedRepo Status = "need-repo"
	// StaleWorking は今日より前の prop:WORKING があること。まだ進めている
	// かを本人に聞いてから選び直す。
	StaleWorking Status = "stale-working"
	// None は候補が無いこと。
	None Status = "none"
)

// Pick は Choose の結果。
type Pick struct {
	Status Status
	// Task は None のとき nil。
	Task *tasklog.Task
	// FromSomeday は、Next に候補が無く Someday から取ったこと。
	FromSomeday bool
}

// In は list の task を並び(order の数、同じなら ID)の順に返す。
func In(tasks map[string]*tasklog.Task, list string) []*tasklog.Task {
	var in []*tasklog.Task
	for _, t := range tasks {
		if t.Fields["list"] == list {
			in = append(in, t)
		}
	}
	slices.SortFunc(in, ByOrder)
	return in
}

// ByOrder は order の数で、同じなら ID で並べる。
func ByOrder(a, b *tasklog.Task) int {
	return cmp.Or(cmp.Compare(Order(a), Order(b)), strings.Compare(a.ID, b.ID))
}

// Order は order を数で返す。無いか読めなければ 0。
func Order(t *tasklog.Task) float64 {
	f, _ := strconv.ParseFloat(t.Fields["order"], 64)
	return f
}

// Choose は now の時点で一手を切り出す task を決める。keep は、今日より
// 前の prop:WORKING でも本人がまだ進めていると答えた task の ID。
func Choose(tasks map[string]*tasklog.Task, now time.Time, keep []string) Pick {
	today := now.Format("2006-01-02")
	all := make([]*tasklog.Task, 0, len(tasks))
	for _, t := range tasks {
		all = append(all, t)
	}
	slices.SortFunc(all, func(a, b *tasklog.Task) int {
		return cmp.Or(strings.Compare(a.Fields["list"], b.Fields["list"]), ByOrder(a, b))
	})
	busy := map[string]bool{}
	for _, t := range all {
		w := t.Fields["prop:WORKING"]
		if w == "" || !open(t) {
			continue
		}
		if ts, ok := org.ParseTimestamp(w); ok && ts.Date < today && !slices.Contains(keep, t.ID) {
			return Pick{Status: StaleWorking, Task: t}
		}
		for _, r := range Repos(t) {
			busy[r] = true
		}
	}
	eligible := func(t *tasklog.Task) bool {
		if !open(t) || t.Fields["prop:WORKING"] != "" {
			return false
		}
		if scheduledAfter(t, now) || scheduledEnded(t, now) {
			return false
		}
		if HasTag(t, "weekend") && now.Weekday() != time.Saturday && now.Weekday() != time.Sunday {
			return false
		}
		return !slices.ContainsFunc(Repos(t), func(r string) bool { return busy[r] })
	}
	next := slices.DeleteFunc(In(tasks, NextList), func(t *tasklog.Task) bool { return !eligible(t) })
	slices.SortStableFunc(next, compare)
	if len(next) > 0 {
		return found(next[0], false)
	}
	for _, t := range In(tasks, SomedayList) {
		if eligible(t) {
			return found(t, true)
		}
	}
	return Pick{Status: None}
}

// Ended は Next と Someday の未完了の task のうち、SCHEDULED の時刻の範
// 囲が now より前に終わったものを並びの順に返す。Choose はこれらを外す
// ので、付け直されるまで候補に出てこない。prop:WORKING 付きは除く。
func Ended(tasks map[string]*tasklog.Task, now time.Time) []*tasklog.Task {
	var ended []*tasklog.Task
	for _, list := range []string{NextList, SomedayList} {
		for _, t := range In(tasks, list) {
			if open(t) && t.Fields["prop:WORKING"] == "" && scheduledEnded(t, now) {
				ended = append(ended, t)
			}
		}
	}
	return ended
}

func found(t *tasklog.Task, fromSomeday bool) Pick {
	if t.Fields["prop:REPO"] == "" {
		return Pick{Status: NeedRepo, Task: t, FromSomeday: fromSomeday}
	}
	return Pick{Status: Candidate, Task: t, FromSomeday: fromSomeday}
}

// compare は優先度、期日、WIP、本人の手が要るものの順に並べる。
func compare(a, b *tasklog.Task) int {
	if c := strings.Compare(priority(a), priority(b)); c != 0 {
		return c
	}
	da, db := due(a), due(b)
	switch {
	case da != "" && db == "":
		return -1
	case da == "" && db != "":
		return 1
	case da != db:
		return strings.Compare(da, db)
	}
	if c := first(a.Fields["state"] == "WIP", b.Fields["state"] == "WIP"); c != 0 {
		return c
	}
	return first(HasTag(a, "handoff"), HasTag(b, "handoff"))
}

// first は a だけが真なら -1、b だけが真なら 1 を返す。
func first(a, b bool) int {
	switch {
	case a && !b:
		return -1
	case !a && b:
		return 1
	}
	return 0
}

// open は未完了(TODO か WIP)の task かを返す。
func open(t *tasklog.Task) bool {
	s := t.Fields["state"]
	return s == "TODO" || s == "WIP"
}

// priority は org の既定(org-priority-default)と同じく、無ければ B と
// する。
func priority(t *tasklog.Task) string {
	return cmp.Or(t.Fields["priority"], "B")
}

// Repos は prop:REPO に空白区切りで書いたリポジトリを返す。NoRepo は除く。
func Repos(t *tasklog.Task) []string {
	return slices.DeleteFunc(strings.Fields(t.Fields["prop:REPO"]), func(r string) bool { return r == NoRepo })
}

// HasTag は task にタグ tag が付いているかを返す。
func HasTag(t *tasklog.Task, tag string) bool {
	return t.Fields["tag:"+tag] != ""
}

// scheduled は SCHEDULED を返す。無いか読めなければ空。
func scheduled(t *tasklog.Task) org.Timestamp {
	ts, _ := org.ParseTimestamp(t.Fields["scheduled"])
	return ts
}

// due は期日として DEADLINE の日付を、無ければ SCHEDULED の日付を返す。
func due(t *tasklog.Task) string {
	if ts, ok := org.ParseTimestamp(t.Fields["deadline"]); ok {
		return ts.Date
	}
	return scheduled(t).Date
}

// Repeating は SCHEDULED か DEADLINE に repeater があるかを返す。
func Repeating(t *tasklog.Task) bool {
	return slices.ContainsFunc([]string{"scheduled", "deadline"}, func(k string) bool {
		ts, _ := org.ParseTimestamp(t.Fields[k])
		_, _, _, ok := ts.Repeater()
		return ok
	})
}

// scheduledAfter は SCHEDULED が now より後かを返す。時刻が無ければ日付
// だけで比べる。
func scheduledAfter(t *tasklog.Task, now time.Time) bool {
	ts := scheduled(t)
	today := now.Format("2006-01-02")
	if ts.Date != today {
		return ts.Date > today
	}
	start, _ := ts.Clock()
	return start != "" && start > now.Format("15:04")
}

// scheduledEnded は SCHEDULED の時刻の範囲が now より前に終わったかを
// 返す。範囲が無ければ偽。
func scheduledEnded(t *tasklog.Task, now time.Time) bool {
	ts := scheduled(t)
	_, end := ts.Clock()
	return end != "" && ts.Date+" "+end < now.Format("2006-01-02 15:04")
}
