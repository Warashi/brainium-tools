// Package orgimport は brainium の tasks.org・inbox.org・
// tasks.org_archive の task を tasklog のイベントに写す。移行で 1 回だ
// け使い、移行が済めば orgedit の task 用の機能と一緒に捨てる。
package orgimport

import (
	"crypto/sha1"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Warashi/brainium-tools/internal/org"
	"github.com/Warashi/brainium-tools/internal/orgedit"
	"github.com/Warashi/brainium-tools/internal/tasklog"
)

// idNamespace は ID の無い見出しに振る ID の名前空間。
const idNamespace = "org-import"

// JST は org のタイムスタンプを読むタイムゾーン。
var JST = time.FixedZone("JST", 9*3600)

// source は読むファイルと、task とみなす見出しの深さと、置く list。
type source struct {
	file  string
	level int
	// list が空なら、祖先の見出し(Next・Waiting・Someday)を list にする。
	list string
}

var sources = []source{
	{"tasks.org", 2, ""},
	{"inbox.org", 1, "inbox"},
	{"tasks.org_archive", 1, "archive"},
}

// 計画行・LOGBOOK・タイムスタンプの値は internal/org の解析器が読まな
// いので正規表現で読む。移行の後に捨てるパッケージのために解析器を広げ
// ない。
var (
	// ARCHIVE_TIME は括弧の無いタイムスタンプなので、括弧を問わない
	timestampRe = regexp.MustCompile(`(\d{4}-\d{2}-\d{2}) [^\]> ]+(?: (\d{1,2}:\d{2}))?`)
	stateRe     = regexp.MustCompile(`^\s*- State "([^"]+)"\s+from(?: "[^"]*")?\s+(\[[^\]]+\])`)
	scheduledRe = regexp.MustCompile(`SCHEDULED: (<[^>]+>)`)
	closedRe    = regexp.MustCompile(`CLOSED: (\[[^\]]+\])`)
	priorityRe  = regexp.MustCompile(`^\[#([A-Z0-9]+)\] ?`)
)

// FirstSeen は、時刻を 1 つも持たない task の見出しの行が file に初め
// て現れた時刻を返す。
type FirstSeen func(file, heading string) (time.Time, error)

// Entry は移す task の見出し 1 つ。
type Entry struct {
	orgedit.ListEntry
	// File は見出しのあるファイル、List は置く list、Order はファイルの
	// 中で task とみなす見出しの何番目か(1 始まり)。
	File  string
	List  string
	Order int
}

// Entries は root の org ファイルの、task とみなす見出しを返す。
func Entries(root string) ([]Entry, error) {
	var all []Entry
	for _, s := range sources {
		entries, err := orgedit.ListAll(root, []string{s.file})
		if err != nil {
			return nil, err
		}
		n := 0
		for _, e := range entries {
			if e.Level != s.level {
				continue
			}
			list := s.list
			if list == "" {
				list = e.Outline
			}
			n++
			all = append(all, Entry{ListEntry: e, File: s.file, List: list, Order: n})
		}
	}
	return all, nil
}

// Events は root の org ファイルの task をイベントにして返す。
func Events(root string, firstSeen FirstSeen) ([]tasklog.Event, error) {
	entries, err := Entries(root)
	if err != nil {
		return nil, err
	}
	var events []tasklog.Event
	for _, e := range entries {
		es, err := entry(e.File, e.ListEntry, e.List, e.Order, firstSeen)
		if err != nil {
			return nil, err
		}
		events = append(events, es...)
	}
	return events, nil
}

// ID は見出しの :ID: を返す。無ければ、ファイル・見出し・CLOSED・
// ARCHIVE_TIME から決まる UUID v5 の形の値を返す。移し直しても同じ ID
// になる。
func ID(file string, e orgedit.ListEntry) string {
	if e.ID != "" {
		return e.ID
	}
	heading, _, _ := strings.Cut(e.Text, "\n")
	closed := ""
	if m := closedRe.FindStringSubmatch(e.Text); m != nil {
		closed = m[1]
	}
	h := sha1.Sum([]byte(strings.Join([]string{idNamespace, file, heading, closed, e.Props["ARCHIVE_TIME"]}, "\x00")))
	h[6] = h[6]&0x0f | 0x50
	h[8] = h[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", h[0:4], h[4:6], h[6:8], h[8:10], h[10:16])
}

func entry(file string, e orgedit.ListEntry, list string, order int, firstSeen FirstSeen) ([]tasklog.Event, error) {
	id := ID(file, e)
	doc := org.Parse(e.Text)
	h := doc.Children[0]
	for _, c := range doc.Children {
		if c.Type == org.TypeHeadline {
			h = c
			break
		}
	}
	var planning, logbook string
	bodyBegin := h.End
	if len(h.Children) > 0 {
		bodyBegin = h.Children[0].Begin
		if h.Children[0].Type == org.TypeSection {
			bodyBegin = h.Children[0].End
			for _, c := range h.Children[0].Children {
				text := e.Text[c.Begin:c.End]
				switch {
				case c.Type == org.TypePlanning:
					planning = text
				case c.Type == org.TypePropertyDrawer:
				case c.Type == org.TypeDrawer && strings.HasPrefix(strings.TrimSpace(text), ":LOGBOOK:"):
					logbook = strings.TrimRight(text, "\n")
				default:
					bodyBegin = min(bodyBegin, c.Begin)
				}
			}
		}
	}
	body := strings.Trim(e.Text[bodyBegin:h.End], "\n")

	type stamped struct {
		at         time.Time
		key, value string
	}
	var states []stamped
	for _, line := range strings.Split(logbook, "\n") {
		if m := stateRe.FindStringSubmatch(line); m != nil {
			if at, ok := parseTime(m[2]); ok {
				states = append(states, stamped{at, "state", m[1]})
			}
		}
	}
	slices.SortStableFunc(states, func(a, b stamped) int { return a.at.Compare(b.at) })

	var times []time.Time
	for _, s := range states {
		times = append(times, s.at)
	}
	closed := ""
	if m := closedRe.FindStringSubmatch(planning); m != nil {
		closed = m[1]
		if at, ok := parseTime(closed); ok {
			times = append(times, at)
		}
	}
	for _, k := range []string{"CAPTURED", "ARCHIVE_TIME"} {
		if at, ok := parseTime(e.Props[k]); ok {
			times = append(times, at)
		}
	}
	if len(times) == 0 {
		heading, _, _ := strings.Cut(e.Text, "\n")
		at, err := firstSeen(file, heading)
		if err != nil {
			return nil, fmt.Errorf("%s の「%s」の時刻が決まらない: %w", file, heading, err)
		}
		times = append(times, at)
	}
	first, last := slices.MinFunc(times, time.Time.Compare), slices.MaxFunc(times, time.Time.Compare)

	title := e.Title
	priority := ""
	if m := priorityRe.FindStringSubmatch(title); m != nil {
		priority, title = m[1], title[len(m[0]):]
	}
	count := 0
	var events []tasklog.Event
	add := func(at time.Time, key, value string) {
		if value == "" {
			return
		}
		events = append(events, tasklog.Event{Task: id, Key: key, Value: value, Clock: tasklog.Clock{Wall: at.UnixMilli(), Count: count}})
		count++
	}
	add(first, "list", list)
	add(first, "title", title)
	add(first, "priority", priority)
	add(first, "order", fmt.Sprintf("%05d", order))
	for _, tag := range strings.Split(strings.Trim(e.Tags, ":"), ":") {
		if tag != "" {
			add(first, "tag:"+tag, "t")
		}
	}
	for _, k := range slices.Sorted(func(yield func(string) bool) {
		for k := range e.Props {
			if k != "ID" && !yield(k) {
				return
			}
		}
	}) {
		add(first, "prop:"+k, e.Props[k])
	}
	if m := scheduledRe.FindStringSubmatch(planning); m != nil {
		add(first, "scheduled", m[1])
	}
	add(first, "logbook", logbook)
	add(first, "body", body)
	for _, s := range states {
		add(s.at, s.key, s.value)
	}
	if at, ok := parseTime(closed); ok {
		add(at, "closed", closed)
	}
	// 今の TODO キーワードは LOGBOOK のどの記録よりも後に置き、畳んだ結果
	// を org の今の状態に揃える
	add(last, "state", e.Todo)
	return events, nil
}

// parseTime は org のタイムスタンプを JST で読む。
func parseTime(s string) (time.Time, bool) {
	m := timestampRe.FindStringSubmatch(s)
	if m == nil {
		return time.Time{}, false
	}
	layout, value := "2006-01-02", m[1]
	if m[2] != "" {
		layout, value = "2006-01-02 15:04", m[1]+" "+m[2]
	}
	t, err := time.ParseInLocation(layout, value, JST)
	return t, err == nil
}
