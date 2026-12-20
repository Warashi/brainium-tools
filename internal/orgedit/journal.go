package orgedit

import (
	"fmt"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/Warashi/brainium-tools/internal/org"
	"github.com/Warashi/brainium-tools/internal/orglint"
)

// capturedRe は :CAPTURED: の値から日付と時刻を取り出す。
var capturedRe = regexp.MustCompile(`^\[(\d{4}-\d{2}-\d{2}) [^ \]]+(?: (\d{2}:\d{2}))?\]$`)

// JournalText は深さ 1 の subtree text を、captured(:CAPTURED: の値)の
// 日付のデイリーノート journal/<YYYY>/<YYYY-MM-DD>.org へ差し込む。デイ
// リーノートの中は :CAPTURED: の順に保つ。後の capture があればその手前
// に、無ければ末尾に置く。デイリーノートが無ければ、新しい :ID: と、
// :CREATED: に captured を入れて作る。本文は orglint と同じ幅で折り返す。
func JournalText(root string, env Env, text, captured string) ([]string, error) {
	newID := env.NewID()
	date, err := capturedTime(captured)
	if err != nil {
		return nil, err
	}
	return Update(root, func(f *Files) error {
		file := journalPath(date)
		src, ok, err := f.Read(file)
		if err != nil {
			return err
		}
		if !ok {
			src = journalHeader(newID, captured, date)
		}
		pos := len(src)
		if later := laterEntry(org.Parse(src), date); later != nil {
			pos = later.Begin
		}
		entry := string(orglint.Format([]byte(alignFirstHeading(text))))
		f.Write(file, insertSubtree(src, pos, entry))
		return nil
	})
}

// JournalPath は captured(:CAPTURED: の値)の日付のデイリーノートの、
// リポジトリルートからのパスを返す。
func JournalPath(captured string) (string, error) {
	date, err := capturedTime(captured)
	if err != nil {
		return "", err
	}
	return journalPath(date), nil
}

func journalPath(date time.Time) string {
	return path.Join("journal", date.Format("2006"), date.Format("2006-01-02")+".org")
}

func journalHeader(id, created string, date time.Time) string {
	return ":PROPERTIES:\n" + propertyLine("ID", id) + propertyLine("CREATED", created) + ":END:\n" +
		"#+title: " + date.Format("2006-01-02") + "\n\n"
}

func capturedTime(captured string) (time.Time, error) {
	m := capturedRe.FindStringSubmatch(captured)
	if m == nil {
		return time.Time{}, fmt.Errorf(":CAPTURED: %q が [YYYY-MM-DD Day HH:MM] の形でない", captured)
	}
	hm := m[2]
	if hm == "" {
		hm = "00:00"
	}
	return time.Parse("2006-01-02 15:04", m[1]+" "+hm)
}

// laterEntry は深さ 1 の見出しのうち、:CAPTURED: が date より後で :ID:
// を持つ最初のものを返す。無ければ nil。
func laterEntry(root *org.Node, date time.Time) *org.Node {
	for _, h := range root.Children {
		if h.Type != org.TypeHeadline {
			continue
		}
		captured, ok := property(h, "CAPTURED")
		if !ok {
			continue
		}
		t, err := capturedTime(captured)
		if err != nil || !t.After(date) {
			continue
		}
		if id, ok := property(h, "ID"); ok && strings.TrimSpace(id) != "" {
			return h
		}
	}
	return nil
}

// insertSubtree は org-paste-subtree と同じく、pos に text を貼る。pos が
// 改行で終わらない最終行の末尾なら、先に改行を足す。
func insertSubtree(src string, pos int, text string) string {
	if pos == len(src) && src != "" && !strings.HasSuffix(src, "\n") {
		return src + "\n" + text
	}
	return src[:pos] + text + src[pos:]
}

// alignFirstHeading は org-refile が貼った後にするのと同じく、先頭の見
// 出しのタグを揃え直す。
func alignFirstHeading(text string) string {
	first := org.Parse(text).Children
	if len(first) == 0 || first[0].Type != org.TypeHeadline {
		return text
	}
	return realignTags(text, first[0])
}
