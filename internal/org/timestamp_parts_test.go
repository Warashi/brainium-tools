package org_test

import (
	"testing"

	"github.com/Warashi/brainium-tools/internal/org"
)

func TestParseTimestampSplitsAndRoundTrips(t *testing.T) {
	cases := []struct {
		in         string
		want       org.Timestamp
		start, end string
		mark       string
		n          int
		unit       string
		repeats    bool
	}{
		{"<2026-11-18 Wed>", org.Timestamp{Active: true, Date: "2026-11-18", Day: "Wed"}, "", "", "", 0, "", false},
		{"<2026-11-18 Wed 9:30-10:00 .+1w>", org.Timestamp{Active: true, Date: "2026-11-18", Day: "Wed", Time: "9:30-10:00", Rest: " .+1w"}, "09:30", "10:00", ".+", 1, "w", true},
		{"<2026-12-12 Sat ++1w>", org.Timestamp{Active: true, Date: "2026-12-12", Day: "Sat", Rest: " ++1w"}, "", "", "++", 1, "w", true},
		{"[2026-12-13 Sun 10:00]", org.Timestamp{Date: "2026-12-13", Day: "Sun", Time: "10:00"}, "10:00", "", "", 0, "", false},
		{"<2026-11-18 水 14:00 +2m -3d>", org.Timestamp{Active: true, Date: "2026-11-18", Day: "水", Time: "14:00", Rest: " +2m -3d"}, "14:00", "", "+", 2, "m", true},
		{"<2026-11-18 Wed +0d>", org.Timestamp{Active: true, Date: "2026-11-18", Day: "Wed", Rest: " +0d"}, "", "", "+", 0, "d", false},
	}
	for _, c := range cases {
		got, ok := org.ParseTimestamp(c.in)
		if !ok || got != c.want {
			t.Errorf("ParseTimestamp(%q) = %+v, %v, want %+v", c.in, got, ok, c.want)
			continue
		}
		if s := got.String(); s != c.in {
			t.Errorf("String() = %q, want %q", s, c.in)
		}
		if start, end := got.Clock(); start != c.start || end != c.end {
			t.Errorf("%q Clock() = %q, %q", c.in, start, end)
		}
		if mark, n, unit, ok := got.Repeater(); mark != c.mark || n != c.n || unit != c.unit || ok != c.repeats {
			t.Errorf("%q Repeater() = %q %d %q %v", c.in, mark, n, unit, ok)
		}
	}
}

func TestParseTimestampRejectsRangesAndMismatchedBrackets(t *testing.T) {
	for _, s := range []string{"<2026-11-18 Wed>--<2026-11-19 Thu>", "<2026-11-18 Wed]", "2026-11-18"} {
		if _, ok := org.ParseTimestamp(s); ok {
			t.Errorf("ParseTimestamp(%q) accepted", s)
		}
	}
}
