package caldav

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"boardly/internal/ical"
)

// Time zones of iCalendar data. A TZID names an IANA zone when Go knows it,
// or when its VTIMEZONE's X-LIC-LOCATION or the end of the TZID does (such as
// "/mozilla.org/20050126_1/Europe/Berlin"). Other zones are evaluated from
// their VTIMEZONE.

const (
	localFormat = "20060102T150405"
	utcFormat   = "20060102T150405Z"
	dateFormat  = "20060102"
)

// ianaZone returns the IANA name of a TZID, using its VTIMEZONE (which may be
// nil) when the TZID itself isn't one.
func ianaZone(tzid string, vtz *ical.Component) (string, bool) {
	if validIANA(tzid) {
		return tzid, true
	}
	if vtz != nil {
		if p := vtz.Get("X-LIC-LOCATION"); p != nil && validIANA(strings.TrimSpace(p.Value)) {
			return strings.TrimSpace(p.Value), true
		}
	}
	// "/vendor/version/Area/City": the longest suffix that is a zone.
	parts := strings.Split(strings.Trim(tzid, "/"), "/")
	for i := 1; i < len(parts); i++ {
		if name := strings.Join(parts[i:], "/"); validIANA(name) {
			return name, true
		}
	}
	return "", false
}

// validIANA reports whether name is a zone of Go's zone database.
func validIANA(name string) bool {
	if name == "" || name == "Local" || strings.Contains(name, "..") || strings.HasPrefix(name, "/") {
		return false
	}
	_, err := time.LoadLocation(name)
	return err == nil
}

// findTimezone returns the VTIMEZONE of cal with the TZID, or nil.
func findTimezone(cal *ical.Component, tzid string) *ical.Component {
	if cal == nil {
		return nil
	}
	for _, c := range cal.Children {
		if c.Name == "VTIMEZONE" {
			if p := c.Get("TZID"); p != nil && p.Value == tzid {
				return c
			}
		}
	}
	return nil
}

// parseOffset parses a UTC offset such as +0100 or -043000.
func parseOffset(s string) (int, error) {
	s = strings.TrimSpace(s)
	if len(s) != 5 && len(s) != 7 || (s[0] != '+' && s[0] != '-') {
		return 0, fmt.Errorf("invalid offset %q", s)
	}
	h, err1 := strconv.Atoi(s[1:3])
	m, err2 := strconv.Atoi(s[3:5])
	sec := 0
	var err3 error
	if len(s) == 7 {
		sec, err3 = strconv.Atoi(s[5:7])
	}
	if err1 != nil || err2 != nil || err3 != nil {
		return 0, fmt.Errorf("invalid offset %q", s)
	}
	off := h*3600 + m*60 + sec
	if s[0] == '-' {
		off = -off
	}
	return off, nil
}

func formatOffset(sec int) string {
	sign := "+"
	if sec < 0 {
		sign, sec = "-", -sec
	}
	out := fmt.Sprintf("%s%02d%02d", sign, sec/3600, sec/60%60)
	if sec%60 != 0 {
		out += fmt.Sprintf("%02d", sec%60)
	}
	return out
}

// vtimezoneOffset returns the UTC offset in seconds that a VTIMEZONE gives
// the wall-clock time local (read as UTC). It knows observances with
// DTSTART, RDATE and yearly RRULEs with BYMONTH, BYDAY and BYMONTHDAY, which
// is what VTIMEZONEs use.
func vtimezoneOffset(vtz *ical.Component, local time.Time) (int, error) {
	type onset struct {
		at time.Time
		to int
	}
	var best *onset
	var earliest *onset
	var earliestFrom int
	for _, obs := range vtz.Children {
		if obs.Name != "STANDARD" && obs.Name != "DAYLIGHT" {
			continue
		}
		start := obs.Get("DTSTART")
		toProp, fromProp := obs.Get("TZOFFSETTO"), obs.Get("TZOFFSETFROM")
		if start == nil || toProp == nil {
			return 0, fmt.Errorf("observance without DTSTART or TZOFFSETTO")
		}
		to, err := parseOffset(toProp.Value)
		if err != nil {
			return 0, err
		}
		from := to
		if fromProp != nil {
			if from, err = parseOffset(fromProp.Value); err != nil {
				return 0, err
			}
		}
		first, err := time.Parse(localFormat, strings.TrimSuffix(start.Value, "Z"))
		if err != nil {
			return 0, err
		}
		onsets := []time.Time{first}
		for _, rd := range obs.All("RDATE") {
			for _, v := range strings.Split(rd.Value, ",") {
				if t, err := time.Parse(localFormat, strings.TrimSuffix(v, "Z")); err == nil {
					onsets = append(onsets, t)
				}
			}
		}
		if rr := obs.Get("RRULE"); rr != nil {
			for _, year := range []int{local.Year() - 1, local.Year()} {
				if t, ok := yearlyOnset(rr.Value, first, year); ok {
					onsets = append(onsets, t)
				}
			}
		}
		for _, t := range onsets {
			if earliest == nil || t.Before(earliest.at) {
				earliest, earliestFrom = &onset{t, to}, from
			}
			if !t.After(local) && (best == nil || t.After(best.at)) {
				best = &onset{t, to}
			}
		}
	}
	if best != nil {
		return best.to, nil
	}
	if earliest != nil {
		return earliestFrom, nil
	}
	return 0, fmt.Errorf("VTIMEZONE without observances")
}

// yearlyOnset returns the onset of a yearly RRULE in year, at the time of
// day of first, when the rule has one in that year and it isn't before
// first or after UNTIL.
func yearlyOnset(rule string, first time.Time, year int) (time.Time, bool) {
	parts := map[string]string{}
	for _, p := range strings.Split(rule, ";") {
		k, v, _ := strings.Cut(p, "=")
		parts[strings.ToUpper(k)] = strings.ToUpper(v)
	}
	if parts["FREQ"] != "YEARLY" || year < first.Year() {
		return time.Time{}, false
	}
	month := int(first.Month())
	if m, err := strconv.Atoi(parts["BYMONTH"]); err == nil && m >= 1 && m <= 12 {
		month = m
	}
	day := first.Day()
	if d, err := strconv.Atoi(parts["BYMONTHDAY"]); err == nil && d != 0 {
		day = d
		if d < 0 {
			day = daysIn(year, month) + d + 1
		}
	}
	if byday := parts["BYDAY"]; byday != "" {
		d, ok := nthWeekday(byday, year, month)
		if !ok {
			return time.Time{}, false
		}
		day = d
	}
	t := time.Date(year, time.Month(month), day, first.Hour(), first.Minute(), first.Second(), 0, time.UTC)
	if t.Before(first) {
		return time.Time{}, false
	}
	if until := parts["UNTIL"]; until != "" {
		u, err := time.Parse(utcFormat, until)
		if err != nil {
			u, err = time.Parse(localFormat, until)
		}
		if err != nil {
			u, err = time.Parse(dateFormat, until)
		}
		if err == nil && t.After(u) {
			return time.Time{}, false
		}
	}
	return t, true
}

func daysIn(year, month int) int {
	return time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

var weekdays = map[string]time.Weekday{
	"SU": time.Sunday, "MO": time.Monday, "TU": time.Tuesday, "WE": time.Wednesday,
	"TH": time.Thursday, "FR": time.Friday, "SA": time.Saturday,
}

// nthWeekday resolves a BYDAY such as "-1SU" or "2SU" in a month.
func nthWeekday(byday string, year, month int) (int, bool) {
	if len(byday) < 2 {
		return 0, false
	}
	wd, ok := weekdays[byday[len(byday)-2:]]
	if !ok {
		return 0, false
	}
	n := 1
	if num := byday[:len(byday)-2]; num != "" && num != "+" {
		v, err := strconv.Atoi(num)
		if err != nil || v == 0 {
			return 0, false
		}
		n = v
	}
	days := daysIn(year, month)
	if n > 0 {
		first := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC).Weekday()
		d := 1 + (int(wd)-int(first)+7)%7 + (n-1)*7
		return d, d <= days
	}
	last := time.Date(year, time.Month(month), days, 0, 0, 0, 0, time.UTC).Weekday()
	d := days - (int(last)-int(wd)+7)%7 + (n+1)*7
	return d, d >= 1
}

// localToUTC converts a wall-clock time of a VTIMEZONE to UTC.
func localToUTC(vtz *ical.Component, local time.Time) (time.Time, error) {
	off, err := vtimezoneOffset(vtz, local)
	if err != nil {
		return time.Time{}, err
	}
	return local.Add(-time.Duration(off) * time.Second), nil
}

// generateTimezone builds a VTIMEZONE for an IANA zone from Go's zone
// database, with observances without RRULE for the transitions of the year
// before, the year of and the year after year.
func generateTimezone(name string, year int) *ical.Component {
	vtz := &ical.Component{Name: "VTIMEZONE"}
	vtz.Add(ical.Prop{Name: "TZID", Value: name})
	vtz.Add(ical.Prop{Name: "X-LIC-LOCATION", Value: name})
	loc, err := time.LoadLocation(name)
	if err != nil {
		loc = time.UTC
	}
	from := time.Date(year-1, 1, 1, 0, 0, 0, 0, loc)
	until := time.Date(year+2, 1, 1, 0, 0, 0, 0, loc)
	observance := func(at time.Time, offFrom int) *ical.Component {
		abbr, off := at.Zone()
		kind := "STANDARD"
		if at.IsDST() {
			kind = "DAYLIGHT"
		}
		c := &ical.Component{Name: kind}
		// DTSTART is the onset in the wall-clock time before it.
		c.Add(ical.Prop{Name: "DTSTART", Value: at.UTC().Add(time.Duration(offFrom) * time.Second).Format(localFormat)})
		c.Add(ical.Prop{Name: "TZOFFSETFROM", Value: formatOffset(offFrom)})
		c.Add(ical.Prop{Name: "TZOFFSETTO", Value: formatOffset(off)})
		if abbr != "" && !strings.HasPrefix(abbr, "+") && !strings.HasPrefix(abbr, "-") {
			c.Add(ical.Prop{Name: "TZNAME", Value: ical.EscapeText(abbr)})
		}
		return c
	}
	// The period in effect at the start, then every transition.
	start, _ := from.ZoneBounds()
	if start.IsZero() || start.Year() < 1970 {
		start = time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC).In(loc)
		if start.After(from) {
			start = from
		}
	}
	_, off := from.Zone()
	vtz.Children = append(vtz.Children, observance(start.In(loc), off))
	for t := from; t.Before(until); {
		_, end := t.ZoneBounds()
		if end.IsZero() || !end.Before(until) {
			break
		}
		_, before := t.Zone()
		vtz.Children = append(vtz.Children, observance(end.In(loc), before))
		t = end
	}
	return vtz
}
