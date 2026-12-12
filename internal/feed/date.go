package feed

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// parseDate approximates Carbon::parse($value, 'UTC') for the date formats feeds use. It
// returns nil when PHP would fail. Two PHP behaviours are reproduced on purpose:
//   - a weekday name that does not match the date moves it forward to that weekday;
//   - unknown zone abbreviations (such as "UT") make the date invalid.
func parseDate(value string) *time.Time {
	s := strings.TrimSpace(value)
	if s == "" {
		return nil
	}

	weekday := -1
	if m := weekdayRe.FindStringSubmatch(s); m != nil {
		weekday = weekdays[strings.ToLower(m[1][:3])]
		s = strings.TrimSpace(s[len(m[0]):])
	}

	loc := time.UTC
	if m := offsetRe.FindStringSubmatch(s); m != nil {
		h, _ := strconv.Atoi(m[2])
		mi, _ := strconv.Atoi(m[3])
		secs := h*3600 + mi*60
		if m[1] == "-" {
			secs = -secs
		}
		loc = time.FixedZone("", secs)
		s = strings.TrimSpace(s[:len(s)-len(m[0])])
	} else if m := zuluRe.FindStringSubmatch(s); m != nil {
		s = s[:len(s)-1]
	} else if m := abbrevRe.FindStringSubmatch(s); m != nil {
		offset, ok := zoneAbbreviations[strings.ToUpper(m[1])]
		if !ok {
			return nil
		}
		loc = time.FixedZone(strings.ToUpper(m[1]), offset)
		s = strings.TrimSpace(s[:len(s)-len(m[0])])
	}
	s = strings.TrimSuffix(s, ",")

	for _, layout := range dateLayouts {
		t, err := time.ParseInLocation(layout, s, loc)
		if err != nil {
			continue
		}
		if weekday >= 0 {
			t = t.AddDate(0, 0, (weekday-int(t.Weekday())+7)%7)
		}
		u := t.UTC()
		return &u
	}
	return nil
}

var (
	weekdayRe = regexp.MustCompile(`(?i)^(monday|tuesday|wednesday|thursday|friday|saturday|sunday|mon|tues|tue|wed|thurs|thur|thu|fri|sat|sun)\.?,?\s+`)
	offsetRe  = regexp.MustCompile(`\s*(?:GMT|UTC)?([+-])(\d{2}):?(\d{2})$`)
	zuluRe    = regexp.MustCompile(`\d[zZ]$`)
	abbrevRe  = regexp.MustCompile(`\s+([A-Za-z]{1,5})$`)
	weekdays  = map[string]int{"sun": 0, "mon": 1, "tue": 2, "wed": 3, "thu": 4, "fri": 5, "sat": 6}
)

// zoneAbbreviations covers the abbreviations seen in feeds; PHP knows more, but unknown ones
// only cost a missing publication date.
var zoneAbbreviations = map[string]int{
	"UTC": 0, "GMT": 0, "Z": 0, "WET": 0, "WEST": 3600, "BST": 3600, "CET": 3600, "CEST": 7200,
	"MET": 3600, "MEST": 7200, "EET": 7200, "EEST": 10800, "MSK": 10800,
	"EST": -5 * 3600, "EDT": -4 * 3600, "CST": -6 * 3600, "CDT": -5 * 3600,
	"MST": -7 * 3600, "MDT": -6 * 3600, "PST": -8 * 3600, "PDT": -7 * 3600,
	"AKST": -9 * 3600, "AKDT": -8 * 3600, "HST": -10 * 3600, "AST": -4 * 3600, "ADT": -3 * 3600,
	"NST": -12600, "NDT": -9000, "BRT": -3 * 3600, "BRST": -2 * 3600, "ART": -3 * 3600,
	"JST": 9 * 3600, "KST": 9 * 3600, "HKT": 8 * 3600, "SGT": 8 * 3600, "AWST": 8 * 3600,
	"ACST": 34200, "ACDT": 37800, "AEST": 10 * 3600, "AEDT": 11 * 3600,
	"NZST": 12 * 3600, "NZDT": 13 * 3600, "IST": 19800,
}

var dateLayouts = []string{
	"2 Jan 2006 15:04:05", "2 Jan 2006 15:04", "2 Jan 2006",
	"2 January 2006 15:04:05", "2 January 2006 15:04", "2 January 2006",
	"2-Jan-2006 15:04:05", "2-Jan-06 15:04:05", "2-Jan-2006", "2-Jan-06",
	"Jan 2, 2006 15:04:05", "Jan 2, 2006 15:04", "Jan 2, 2006", "Jan 2 2006",
	"January 2, 2006 15:04:05", "January 2, 2006 15:04", "January 2, 2006", "January 2 2006",
	"2006-01-02T15:04:05.999999999", "2006-01-02T15:04:05", "2006-01-02T15:04",
	"2006-01-02 15:04:05.999999999", "2006-01-02 15:04:05", "2006-01-02 15:04",
	"2006-01-02", "2006/01/02 15:04:05", "2006/01/02",
}
