// Package tasklog は task と inbox を、ホストごとの追記ログに積むイベン
// トとして持ち、それを畳んだ状態を返す。
//
// イベントは task の 1 つのキーに値を書く LWW レジスタの操作で、どの順
// に畳んでも同じ状態に収束する(状態ベースの LWW マップの CRDT)。ホス
// トをまたぐ合流は、各ホストが自分のログにだけ追記し git が両方のファイ
// ルを持つことで済む。
package tasklog

import "cmp"

// Clock はイベントの順序を決めるハイブリッド論理時計。Wall はミリ秒の
// 実時刻、Count は同じ Wall の中の連番、Replica は書いた clone の名前。
type Clock struct {
	Wall    int64  `json:"w"`
	Count   int    `json:"c"`
	Replica string `json:"r"`
}

// Compare は c と d の前後を -1・0・1 で返す。
func (c Clock) Compare(d Clock) int {
	return cmp.Or(cmp.Compare(c.Wall, d.Wall), cmp.Compare(c.Count, d.Count), cmp.Compare(c.Replica, d.Replica))
}

// Event は task の Key を Value にする操作。Value が空ならキーを消す。
type Event struct {
	Task  string `json:"t"`
	Key   string `json:"k"`
	Value string `json:"v,omitempty"`
	Clock
}

// later は e が d より後に書かれたかを返す。時計が同じ値は同じ clone が
// 同じイベントを二度読んだときにしか起きないが、そのときも順序に依らず
// 決まるよう値で決める。
func (e Event) later(d Event) bool {
	return cmp.Or(e.Clock.Compare(d.Clock), cmp.Compare(e.Value, d.Value)) > 0
}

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
