// Package tasklog は task と inbox を、週ごとの追記ログに積むイベント
// として持ち、それを畳んだ状態を返す。
//
// イベントは task の 1 つのキーに値を書く LWW レジスタの操作で、どの順
// に畳んでも同じ状態に収束する(状態ベースの LWW マップの CRDT)。clone
// をまたぐ合流は、各 clone が同じ週のファイルの末尾に追記し、git の
// merge=union が両側の行を残すことで済む。
package tasklog

import "cmp"

// Clock はイベントの順序を決めるハイブリッド論理時計。Wall はミリ秒の
// 実時刻、Count は同じ Wall の中の連番。
type Clock struct {
	Wall  int64 `json:"w"`
	Count int   `json:"c"`
}

// Compare は c と d の前後を -1・0・1 で返す。
func (c Clock) Compare(d Clock) int {
	return cmp.Or(cmp.Compare(c.Wall, d.Wall), cmp.Compare(c.Count, d.Count))
}

// Event は task の Key を Value にする操作。Value が空ならキーを消す。
type Event struct {
	Task  string `json:"t"`
	Key   string `json:"k"`
	Value string `json:"v,omitempty"`
	Clock
}

// later は e が d より後に書かれたかを返す。時計が同じなら値で決める。
// 書き手の名前を時計に持たせないので、別の clone が同じ時計で同じキー
// を書くことがあり、そのときもどの順に畳んでも同じ値に決めるため。
func (e Event) later(d Event) bool {
	return cmp.Or(e.Clock.Compare(d.Clock), cmp.Compare(e.Value, d.Value)) > 0
}

// ReservedPrefix で始まる ID は task でない値(first-step の一手など)に
// 使う。
const ReservedPrefix = "@"

// list の値。
const (
	// JournalList は journal へ送った inbox の entry の list。その task
	// の正本は journal の org になる。
	JournalList = "journal"
	// DiscardedList は notes へ書き写したか捨てた inbox の entry の list。
	DiscardedList = "discarded"
)

// Lists は task を置ける list。
var Lists = []string{"Next", "Waiting", "Someday", "inbox", "archive", JournalList, DiscardedList}

// Task は 1 つの task を畳んだ状態。
type Task struct {
	ID     string
	Fields map[string]string
	last   map[string]Event
}

// Apply は e を t に畳む。
func (t *Task) Apply(e Event) {
	if t.last == nil {
		t.last, t.Fields = map[string]Event{}, map[string]string{}
	}
	if prev, ok := t.last[e.Key]; ok && !e.later(prev) {
		return
	}
	t.last[e.Key] = e
	if e.Value == "" {
		delete(t.Fields, e.Key)
	} else {
		t.Fields[e.Key] = e.Value
	}
}

// Fold は events を task ごとに畳む。
func Fold(events []Event) map[string]*Task {
	tasks := map[string]*Task{}
	for _, e := range events {
		t, ok := tasks[e.Task]
		if !ok {
			t = &Task{ID: e.Task}
			tasks[e.Task] = t
		}
		t.Apply(e)
	}
	return tasks
}
