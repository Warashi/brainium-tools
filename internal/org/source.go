package org

import (
	"regexp"
	"strings"
)

// Source は src-block の開始行と、共通の字下げと Org のエスケープを除いた本文。
type Source struct {
	Name, Language, Header, Body string
	Args                         map[string]string
	InvalidArgs                  bool
}

var argStart = regexp.MustCompile(`(?:^|[ \t]+):([\w-]+)\b`)
var escapedLine = regexp.MustCompile(`(?m)^([ \t]*),(,*(?:\*|#\+))`)

func parseSource(line, body string) *Source {
	s := &Source{Args: map[string]string{}}
	line = strings.TrimSpace(line)
	if i := strings.IndexAny(line, " \t"); i >= 0 {
		s.Language = line[:i]
		s.Header = strings.TrimSpace(line[i:])
	} else {
		s.Language = line
	}
	args := argStart.FindAllStringSubmatchIndex(s.Header, -1)
	s.InvalidArgs = s.Header != "" && (len(args) == 0 || args[0][0] != 0)
	for i, m := range args {
		end := len(s.Header)
		if i+1 < len(args) {
			end = args[i+1][0]
		}
		key := s.Header[m[2]:m[3]]
		if _, ok := s.Args[key]; ok {
			s.InvalidArgs = true
		}
		s.Args[key] = strings.TrimSpace(s.Header[m[1]:end])
	}
	indent := len(body)
	for l := range strings.Lines(body) {
		if strings.TrimSpace(l) != "" {
			indent = min(indent, len(l)-len(strings.TrimLeft(l, " \t")))
		}
	}
	if indent > 0 && indent < len(body) {
		var b strings.Builder
		for l := range strings.Lines(body) {
			b.WriteString(l[min(indent, len(l)-len(strings.TrimLeft(l, " \t"))):])
		}
		body = b.String()
	}
	s.Body = escapedLine.ReplaceAllString(body, "$1$2")
	return s
}
