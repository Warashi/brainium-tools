package tasklog

import (
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
)

// View はイベントを畳んだ読み出し用の状態。キャッシュのファイルに置き、
// 次に開くときはログの読み終えた位置の続きだけを畳む。
type View struct {
	Tasks map[string]*Task
	// Seen は畳んだ中で最も後の時計。次の書き込みの時計をこれより後にする。
	Seen    Clock
	offsets map[string]int64
}

type viewFile struct {
	Tasks   map[string]map[string]Event `json:"tasks"`
	Seen    Clock                       `json:"seen"`
	Offsets map[string]int64            `json:"offsets"`
}

// OpenView は cache の View を log の続きで更新して返し、cache に書き戻
// す。cache が無い・壊れている・ログが読み終えた位置より短くなった(古
// いコミットへの checkout など)ときは、ログ全体から作り直す。
func OpenView(cache string, log Log) (*View, error) {
	v := loadView(cache)
	if !v.fresh() {
		v = &View{Tasks: map[string]*Task{}}
	}
	events, offsets, err := log.Scan(v.offsets)
	if err != nil {
		return nil, err
	}
	v.offsets = offsets
	for _, e := range events {
		t, ok := v.Tasks[e.Task]
		if !ok {
			t = &Task{ID: e.Task}
			v.Tasks[e.Task] = t
		}
		t.Apply(e)
		v.Seen = latest(v.Seen, e.Clock)
	}
	if len(events) > 0 {
		if err := v.save(cache); err != nil {
			return nil, err
		}
	}
	return v, nil
}

func loadView(cache string) *View {
	b, err := os.ReadFile(cache)
	if err != nil {
		return nil
	}
	var f viewFile
	if json.Unmarshal(b, &f) != nil {
		return nil
	}
	v := &View{Tasks: map[string]*Task{}, Seen: f.Seen, offsets: f.Offsets}
	for id, last := range f.Tasks {
		t := &Task{ID: id, last: map[string]Event{}, Fields: map[string]string{}}
		for _, e := range last {
			t.Apply(e)
		}
		v.Tasks[id] = t
	}
	return v
}

// fresh は v のどのログも読み終えた位置より短くなっていないかを返す。
func (v *View) fresh() bool {
	if v == nil {
		return false
	}
	for path, off := range v.offsets {
		fi, err := os.Stat(path)
		if err != nil || fi.Size() < off {
			return false
		}
	}
	return true
}

func (v *View) save(cache string) error {
	f := viewFile{Tasks: map[string]map[string]Event{}, Seen: v.Seen, Offsets: v.offsets}
	for id, t := range v.Tasks {
		f.Tasks[id] = maps.Clone(t.last)
	}
	b, err := json.Marshal(f)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(cache), 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(cache), filepath.Base(cache)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), cache)
}
