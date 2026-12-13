package tasklog

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
)

// View はイベントを畳んだ読み出し用の状態。キャッシュのファイルに置き、
// 次に開くときは前回から末尾に足された行だけを畳む。
type View struct {
	Tasks map[string]*Task
	// Seen は畳んだ中で最も後の時計。次の書き込みの時計をこれより後にする。
	Seen  Clock
	marks map[string]mark
}

// mark は前回畳んだときの週のファイルの姿。Size までの内容が Hash の
// ままなら、それより後は追記された行だけだとみなせる。
type mark struct {
	Size  int64    `json:"size"`
	MTime int64    `json:"mtime"`
	Hash  [32]byte `json:"hash"`
}

type viewFile struct {
	Tasks map[string]map[string]Event `json:"tasks"`
	Seen  Clock                       `json:"seen"`
	Marks map[string]mark             `json:"marks"`
}

// OpenView は cache の View を log の変化で更新して返し、cache に書き戻
// す。前回から末尾への追記しか無いファイルは足された行だけを畳む。ファ
// イルが消えた、または途中が変わった(union merge が行を挟んだ、古いコ
// ミットへの checkout など)ときと、cache が無い・壊れているときは、ログ
// 全体から作り直す。
func OpenView(cache string, log Log) (*View, error) {
	v := loadView(cache)
	if v == nil {
		v = &View{Tasks: map[string]*Task{}, marks: map[string]mark{}}
	}
	changed, err := v.update(log)
	if errors.Is(err, errRebuild) {
		v = &View{Tasks: map[string]*Task{}, marks: map[string]mark{}}
		changed, err = v.update(log)
	}
	if err != nil {
		return nil, err
	}
	if changed {
		if err := v.save(cache); err != nil {
			return nil, err
		}
	}
	return v, nil
}

var errRebuild = errors.New("rebuild")

// update は log の各ファイルを前回の mark と比べて畳み、変わったかを返
// す。追記でない変化を見つけたら errRebuild を返す。
func (v *View) update(log Log) (bool, error) {
	files, err := log.Files()
	if err != nil {
		return false, err
	}
	changed := false
	seen := map[string]bool{}
	for _, path := range files {
		seen[path] = true
		fi, err := os.Stat(path)
		if err != nil {
			return false, err
		}
		old, ok := v.marks[path]
		if ok && fi.Size() == old.Size && fi.ModTime().UnixNano() == old.MTime {
			continue
		}
		_, b, err := ReadFile(path)
		if err != nil {
			return false, err
		}
		from := int64(0)
		if ok {
			if int64(len(b)) < old.Size || sha256.Sum256(b[:old.Size]) != old.Hash {
				return false, errRebuild
			}
			from = old.Size
		}
		events, err := parse(path, b[from:])
		if err != nil {
			return false, err
		}
		v.apply(events)
		v.marks[path] = mark{Size: int64(len(b)), MTime: fi.ModTime().UnixNano(), Hash: sha256.Sum256(b)}
		changed = true
	}
	for path := range v.marks {
		if !seen[path] {
			return false, errRebuild
		}
	}
	return changed, nil
}

func (v *View) apply(events []Event) {
	for _, e := range events {
		t, ok := v.Tasks[e.Task]
		if !ok {
			t = &Task{ID: e.Task}
			v.Tasks[e.Task] = t
		}
		t.Apply(e)
		v.Seen = latest(v.Seen, e.Clock)
	}
}

func loadView(cache string) *View {
	b, err := os.ReadFile(cache)
	if err != nil {
		return nil
	}
	var f viewFile
	if json.Unmarshal(b, &f) != nil || f.Marks == nil {
		return nil
	}
	v := &View{Tasks: map[string]*Task{}, Seen: f.Seen, marks: f.Marks}
	for id, last := range f.Tasks {
		t := &Task{ID: id, last: map[string]Event{}, Fields: map[string]string{}}
		for _, e := range last {
			t.Apply(e)
		}
		v.Tasks[id] = t
	}
	return v
}

func (v *View) save(cache string) error {
	f := viewFile{Tasks: map[string]map[string]Event{}, Seen: v.Seen, Marks: v.marks}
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
