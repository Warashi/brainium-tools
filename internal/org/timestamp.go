package org

import (
	"regexp"
	"strconv"
	"strings"
)

const TypeTimestamp Type = "timestamp"

var (
	// timestampRe は org-element--timestamp-regexp。開きと閉じの括弧の
	// 種類が違っても org は timestamp とみなす。
	timestampRe = regexp.MustCompile(`^(?:[\[<][0-9]{4}-[0-9]{2}-[0-9]{2}(?: .*?)?[\]>]|<%%\([^>\n]+\)[^\n>]*>)`)
	// timestampRawRe は org-element--timestamp-raw-value-regexp で、
	// timestamp の終わりを決める。
	timestampRawRe = regexp.MustCompile(`^[<\[](?:%%)?.*?[\]>](?:--[\[<][0-9]{4}-[0-9]{2}-[0-9]{2}(?: .*?)?[\]>])?`)
)

// Timestamp は日付 1 つの timestamp を部分に分けたもの。String で元の
// 文字列に戻る。
type Timestamp struct {
	// Active は <> の timestamp か。
	Active bool
	// Date は YYYY-MM-DD、Day は曜日の名前(無ければ空)。
	Date, Day string
	// Time は時刻か時刻の範囲を書いたまま("9:30"・"9:30-10:00")。無け
	// れば空。
	Time string
	// Rest は時刻の後の repeater と警告を、先頭の空白ごと書いたまま。
	Rest string
}

var (
	timestampPartsRe = regexp.MustCompile(`^([<\[])([0-9]{4}-[0-9]{2}-[0-9]{2})(?: ([^ \]>0-9+.-]+))?(?: ([0-9]{1,2}:[0-9]{2}(?:-[0-9]{1,2}:[0-9]{2})?))?((?: [^\]>]*)?)([\]>])$`)
	// repeaterRe は org-repeat-re の repeater の部分。
	repeaterRe = regexp.MustCompile(`(?:^| )([.+]?\+)([0-9]+)([hdwmy])`)
)

// ParseTimestamp は日付 1 つの timestamp s を分ける。範囲(--)や
// diary の timestamp は扱わず、偽を返す。
func ParseTimestamp(s string) (Timestamp, bool) {
	m := timestampPartsRe.FindStringSubmatch(s)
	if m == nil || (m[1] == "<") != (m[6] == ">") {
		return Timestamp{}, false
	}
	return Timestamp{Active: m[1] == "<", Date: m[2], Day: m[3], Time: m[4], Rest: m[5]}, true
}

func (t Timestamp) String() string {
	open, close := "[", "]"
	if t.Active {
		open, close = "<", ">"
	}
	s := open + t.Date
	if t.Day != "" {
		s += " " + t.Day
	}
	if t.Time != "" {
		s += " " + t.Time
	}
	return s + t.Rest + close
}

// Clock は時刻の始まりと終わりを HH:MM で返す。無いものは空。
func (t Timestamp) Clock() (start, end string) {
	from, to, _ := strings.Cut(t.Time, "-")
	return hhmm(from), hhmm(to)
}

func hhmm(s string) string {
	if len(s) == len("9:00") {
		return "0" + s
	}
	return s
}

// Repeater は repeater の印(+・++・.+)と間隔と単位(h・d・w・m・y)を返
// す。間隔が 0 の repeater と、repeater が無いときは ok が偽。
func (t Timestamp) Repeater() (mark string, n int, unit string, ok bool) {
	m := repeaterRe.FindStringSubmatch(t.Rest)
	if m == nil {
		return "", 0, "", false
	}
	n, _ = strconv.Atoi(m[2])
	return m[1], n, m[3], n != 0
}

// timestamp は pos から始まる timestamp を解析する。
func (s objectSpan) timestamp(pos int) *Node {
	text := s.p.src[pos:s.end]
	if !timestampRe.MatchString(text) {
		return nil
	}
	n := &Node{Type: TypeTimestamp, Begin: pos, ContentsBegin: -1, ContentsEnd: -1}
	n.PostBlank, n.End = s.skipSpaces(pos + len(timestampRawRe.FindString(text)))
	return n
}
