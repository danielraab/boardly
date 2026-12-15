package caldav

import (
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/cases"

	"boardly/internal/ical"
)

// The filters of calendar-query (RFC 4791 9.7) evaluated on a todo's
// calendar as GET returns it, and the time ranges of 9.9. Recurrences aren't
// expanded: a recurring todo is matched by its master's own dates.

// textProps are the properties whose values are TEXT, unescaped before a
// text-match.
var textProps = map[string]bool{
	"SUMMARY": true, "DESCRIPTION": true, "LOCATION": true, "COMMENT": true, "CATEGORIES": true,
	"CONTACT": true, "RESOURCES": true, "STATUS": true, "UID": true, "RELATED-TO": true, "CLASS": true,
	"TZID": true, "TZNAME": true, "X-BOARDLY-SECTION": true, "X-STATUS": true,
}

// checkFilter returns errSupportedCollation or errValidFilter for a filter
// this server can't evaluate.
func checkFilter(n *node) error {
	for _, c := range n.Children {
		switch {
		case c.is(nsCalDAV, "text-match"):
			switch c.Attrs["collation"] {
			case "", "i;ascii-casemap", "i;octet", "i;unicode-casemap":
			default:
				return errSupportedCollation
			}
		case c.is(nsCalDAV, "time-range"):
			if _, _, err := timeRange(c); err != nil {
				return errValidFilter
			}
		}
		if err := checkFilter(c); err != nil {
			return err
		}
	}
	return nil
}

// matchFilter reports whether the calendar matches the filter element
// (CALDAV:filter), whose one comp-filter applies to the VCALENDAR.
func matchFilter(filter *node, cal *ical.Component) bool {
	top := filter.child(nsCalDAV, "comp-filter")
	if top == nil {
		return true
	}
	return matchCompFilter(top, []*ical.Component{cal}, nil)
}

// matchCompFilter reports whether one of comps (the candidates with the
// filter's name among the children of a component) matches the filter.
// parent is the component that holds them, for time ranges on VALARM.
func matchCompFilter(f *node, comps []*ical.Component, parent *ical.Component) bool {
	name := strings.ToUpper(f.Attrs["name"])
	var candidates []*ical.Component
	for _, c := range comps {
		if c.Name == name {
			candidates = append(candidates, c)
		}
	}
	if f.child(nsCalDAV, "is-not-defined") != nil {
		return len(candidates) == 0
	}
	for _, c := range candidates {
		if matchComp(f, c, parent) {
			return true
		}
	}
	return false
}

func matchComp(f *node, c, parent *ical.Component) bool {
	if tr := f.child(nsCalDAV, "time-range"); tr != nil {
		start, end, err := timeRange(tr)
		if err != nil {
			return false
		}
		switch c.Name {
		case "VTODO":
			if !todoInRange(c, start, end) {
				return false
			}
		case "VALARM":
			if !alarmInRange(c, parent, start, end) {
				return false
			}
		default:
			return false
		}
	}
	for _, pf := range f.children(nsCalDAV, "prop-filter") {
		if !matchPropFilter(pf, c) {
			return false
		}
	}
	for _, cf := range f.children(nsCalDAV, "comp-filter") {
		if !matchCompFilter(cf, c.Children, c) {
			return false
		}
	}
	return true
}

func matchPropFilter(f *node, c *ical.Component) bool {
	props := c.All(strings.ToUpper(f.Attrs["name"]))
	if f.child(nsCalDAV, "is-not-defined") != nil {
		return len(props) == 0
	}
	for _, p := range props {
		if matchProp(f, p) {
			return true
		}
	}
	return false
}

func matchProp(f *node, p ical.Prop) bool {
	if tr := f.child(nsCalDAV, "time-range"); tr != nil {
		start, end, err := timeRange(tr)
		if err != nil {
			return false
		}
		t, err := propTime(p, nil)
		if err != nil || t.Before(start) || !t.Before(end) {
			return false
		}
	}
	if tm := f.child(nsCalDAV, "text-match"); tm != nil {
		value := p.Value
		if textProps[p.Name] {
			value = p.Text()
		}
		if !matchText(tm, value) {
			return false
		}
	}
	for _, pf := range f.children(nsCalDAV, "param-filter") {
		if !matchParamFilter(pf, p) {
			return false
		}
	}
	return true
}

func matchParamFilter(f *node, p ical.Prop) bool {
	name := strings.ToUpper(f.Attrs["name"])
	if f.child(nsCalDAV, "is-not-defined") != nil {
		return !p.HasParam(name)
	}
	if !p.HasParam(name) {
		return false
	}
	tm := f.child(nsCalDAV, "text-match")
	if tm == nil {
		return true
	}
	for _, x := range p.Params {
		if x.Name != name {
			continue
		}
		for _, v := range x.Values {
			if matchText(tm, v) {
				return true
			}
		}
	}
	return false
}

var unicodeFold = cases.Fold()

// matchText is a substring match with the text-match's collation and
// negate-condition.
func matchText(tm *node, value string) bool {
	needle := tm.Text
	switch tm.Attrs["collation"] {
	case "i;octet":
	case "i;unicode-casemap":
		needle, value = unicodeFold.String(needle), unicodeFold.String(value)
	default:
		needle, value = asciiLower(needle), asciiLower(value)
	}
	ok := strings.Contains(value, needle)
	if tm.Attrs["negate-condition"] == "yes" {
		return !ok
	}
	return ok
}

func asciiLower(s string) string {
	return strings.Map(func(r rune) rune {
		if r < unicode.MaxASCII {
			return unicode.ToLower(r)
		}
		return r
	}, s)
}

var (
	minTime = time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC)
	maxTime = time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)
)

// timeRange reads a time-range's start and end; a missing one is open.
func timeRange(n *node) (time.Time, time.Time, error) {
	start, end := minTime, maxTime
	var err error
	if s, ok := n.Attrs["start"]; ok {
		if start, err = time.Parse(utcFormat, s); err != nil {
			return start, end, err
		}
	}
	if e, ok := n.Attrs["end"]; ok {
		if end, err = time.Parse(utcFormat, e); err != nil {
			return start, end, err
		}
	}
	return start, end, nil
}

// compTime returns a component's date property as a point in time.
func compTime(c *ical.Component, name string) (time.Time, bool) {
	p := c.Get(name)
	if p == nil {
		return time.Time{}, false
	}
	t, err := propTime(*p, nil)
	return t, err == nil
}

// todoInRange applies the table of RFC 4791 9.9 for VTODO.
func todoInRange(c *ical.Component, s, e time.Time) bool {
	dtstart, hasStart := compTime(c, "DTSTART")
	due, hasDue := compTime(c, "DUE")
	completed, hasCompleted := compTime(c, "COMPLETED")
	created, hasCreated := compTime(c, "CREATED")
	var dur time.Duration
	hasDuration := false
	if p := c.Get("DURATION"); p != nil {
		if d, err := parseDuration(p.Value); err == nil {
			dur, hasDuration = d, true
		}
	}
	switch {
	case hasStart && hasDuration:
		end := dtstart.Add(dur)
		return !s.After(end) && (e.After(dtstart) || !e.Before(end))
	case hasStart && hasDue:
		return (s.Before(due) || !s.After(dtstart)) && (e.After(dtstart) || !e.Before(due))
	case hasStart:
		return !s.After(dtstart) && e.After(dtstart)
	case hasDue:
		return s.Before(due) && !e.Before(due)
	case hasCompleted && hasCreated:
		return (!s.After(created) || !s.After(completed)) && (!e.Before(created) || !e.Before(completed))
	case hasCompleted:
		return !s.After(completed) && !e.Before(completed)
	case hasCreated:
		return e.After(created)
	}
	return true
}

// alarmInRange reports whether one of the alarm's trigger times falls into
// [s, e). Relative triggers count from the todo's DTSTART, or with
// RELATED=END from its DUE.
func alarmInRange(alarm, todo *ical.Component, s, e time.Time) bool {
	p := alarm.Get("TRIGGER")
	if p == nil {
		return false
	}
	var first time.Time
	if strings.EqualFold(p.Param("VALUE"), "DATE-TIME") {
		t, err := propTime(*p, nil)
		if err != nil {
			return false
		}
		first = t
	} else {
		d, err := parseDuration(p.Value)
		if err != nil || todo == nil {
			return false
		}
		anchor := "DTSTART"
		if strings.EqualFold(p.Param("RELATED"), "END") {
			anchor = "DUE"
		}
		base, ok := compTime(todo, anchor)
		if !ok {
			return false
		}
		first = base.Add(d)
	}
	times := []time.Time{first}
	if r := alarm.Get("REPEAT"); r != nil {
		n, _ := strconv.Atoi(strings.TrimSpace(r.Value))
		if dp := alarm.Get("DURATION"); dp != nil && n > 0 {
			if step, err := parseDuration(dp.Value); err == nil && step > 0 {
				for i := 1; i <= min(n, 1000); i++ {
					times = append(times, first.Add(time.Duration(i)*step))
				}
			}
		}
	}
	for _, t := range times {
		if !t.Before(s) && t.Before(e) {
			return true
		}
	}
	return false
}

// parseDuration reads an iCalendar DURATION such as -PT15M or P1W2D.
func parseDuration(s string) (time.Duration, error) {
	s = strings.TrimSpace(strings.ToUpper(s))
	neg := false
	if strings.HasPrefix(s, "-") {
		neg, s = true, s[1:]
	} else {
		s = strings.TrimPrefix(s, "+")
	}
	if !strings.HasPrefix(s, "P") || len(s) < 3 {
		return 0, errValidFilter
	}
	s = s[1:]
	var d time.Duration
	inTime := false
	num := ""
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			num += string(r)
		case r == 'T':
			inTime = true
		default:
			n, err := strconv.Atoi(num)
			if err != nil {
				return 0, errValidFilter
			}
			num = ""
			unit := map[rune]time.Duration{'W': 7 * 24 * time.Hour, 'D': 24 * time.Hour}
			if inTime {
				unit = map[rune]time.Duration{'H': time.Hour, 'M': time.Minute, 'S': time.Second}
			}
			u, ok := unit[r]
			if !ok {
				return 0, errValidFilter
			}
			d += time.Duration(n) * u
		}
	}
	if num != "" {
		return 0, errValidFilter
	}
	if neg {
		d = -d
	}
	return d, nil
}

// pruneCalendar applies a calendar-data's comp and prop elements (RFC 4791
// 9.6): it keeps only the asked properties and components. A calendar-data
// without them returns cal unchanged.
func pruneCalendar(spec *node, cal *ical.Component) *ical.Component {
	comp := spec.child(nsCalDAV, "comp")
	if comp == nil {
		return cal
	}
	return pruneComp(comp, cal)
}

func pruneComp(spec *node, c *ical.Component) *ical.Component {
	out := &ical.Component{Name: c.Name}
	if spec.child(nsCalDAV, "allprop") != nil {
		out.Props = c.Props
	} else {
		want := map[string]bool{}
		for _, p := range spec.children(nsCalDAV, "prop") {
			want[strings.ToUpper(p.Attrs["name"])] = true
		}
		for _, p := range c.Props {
			if want[p.Name] {
				out.Props = append(out.Props, p)
			}
		}
	}
	all := spec.child(nsCalDAV, "allcomp") != nil
	subs := map[string]*node{}
	for _, s := range spec.children(nsCalDAV, "comp") {
		subs[strings.ToUpper(s.Attrs["name"])] = s
	}
	for _, ch := range c.Children {
		if all {
			out.Children = append(out.Children, ch)
		} else if s, ok := subs[ch.Name]; ok {
			out.Children = append(out.Children, pruneComp(s, ch))
		}
	}
	return out
}
