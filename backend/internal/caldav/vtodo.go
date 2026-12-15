package caldav

import (
	"encoding/json"
	"errors"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"boardly/internal/ical"
	"boardly/internal/notes"
	"boardly/internal/todos"
)

// MaxResourceSize bounds a PUT body, in bytes.
const MaxResourceSize = 1 << 20

// ProdID is the PRODID of the calendars Boardly writes.
const ProdID = "-//Boardly//Todos//EN"

// mapped are the VTODO properties Boardly maps to its fields or generates.
// They aren't stored as received.
var mapped = map[string]bool{
	"UID": true, "SUMMARY": true, "DESCRIPTION": true, "PRIORITY": true, "DUE": true,
	"STATUS": true, "COMPLETED": true, "X-BOARDLY-SECTION": true, "X-STATUS": true, "X-APPLE-SORT-ORDER": true,
	"DTSTAMP": true, "LAST-MODIFIED": true, "CREATED": true, "SEQUENCE": true,
}

// parsedTodo is a PUT body mapped to a todo.
type parsedTodo struct {
	todos.DavInput
}

// parseTodo reads a PUT body: one VCALENDAR with VTODOs of one UID (one
// master and any overrides), VTIMEZONEs and X- components. now is the time
// of the request. Errors are *davError preconditions.
func parseTodo(body []byte, now time.Time) (parsedTodo, error) {
	comps, err := ical.Decode(body)
	if err != nil || len(comps) != 1 || comps[0].Name != "VCALENDAR" {
		return parsedTodo{}, errValidCalendarData
	}
	cal := comps[0]
	var master *ical.Component
	var overrides, timezones, others []*ical.Component
	uid := ""
	for _, c := range cal.Children {
		switch {
		case c.Name == "VTODO":
			p := c.Get("UID")
			if p == nil || strings.TrimSpace(p.Value) == "" {
				return parsedTodo{}, errValidObject
			}
			v := ical.UnescapeText(strings.TrimSpace(p.Value))
			if uid != "" && v != uid {
				return parsedTodo{}, errValidObject
			}
			uid = v
			if c.Get("RECURRENCE-ID") != nil {
				overrides = append(overrides, c)
			} else if master != nil {
				return parsedTodo{}, errValidObject
			} else {
				master = c
			}
		case c.Name == "VTIMEZONE":
			timezones = append(timezones, c)
		case strings.HasPrefix(c.Name, "X-"):
			others = append(others, c)
		default:
			return parsedTodo{}, errSupportedComponent
		}
	}
	if master == nil {
		return parsedTodo{}, errValidObject
	}
	out := parsedTodo{DavInput: todos.DavInput{UID: uid, Priority: todos.PriorityNormal}}
	in := &out.DavInput
	extraMaster := &ical.Component{Name: "VTODO"}
	status := ""
	var completed *time.Time
	var parents []string
	for _, p := range master.Props {
		switch p.Name {
		case "SUMMARY":
			t := strings.Join(strings.Fields(strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(p.Text())), " ")
			if t == "" || utf8.RuneCountInString(t) > todos.MaxTodoTitle {
				return parsedTodo{}, errValidObject
			}
			in.Title = t
		case "DESCRIPTION":
			d, err := descriptionFromMarkdown(p.Text())
			if err != nil {
				return parsedTodo{}, err
			}
			in.Description = d
		case "PRIORITY":
			v, err := strconv.Atoi(strings.TrimSpace(p.Value))
			if err != nil || v < 0 || v > 9 {
				return parsedTodo{}, errValidObject
			}
			in.Priority = priorityLevel(v)
			in.ICalPriority = &v
		case "DUE":
			due, err := parseDue(p, cal)
			if err != nil {
				return parsedTodo{}, errValidObject
			}
			in.Due = due
		case "STATUS":
			status = strings.ToUpper(strings.TrimSpace(p.Value))
		case "COMPLETED":
			t, err := propTime(p, cal)
			if err != nil {
				return parsedTodo{}, errValidObject
			}
			completed = &t
		case "RELATED-TO":
			rel := strings.ToUpper(p.Param("RELTYPE"))
			if rel == "" || rel == "PARENT" {
				parents = append(parents, ical.UnescapeText(strings.TrimSpace(p.Value)))
				continue
			}
			extraMaster.Add(p)
		case "X-BOARDLY-SECTION":
			v := strings.TrimSpace(p.Text())
			if v != "" {
				in.SectionID = &v
			}
		case "X-STATUS":
			v := strings.TrimSpace(p.Text())
			if v != "" {
				in.Status = &v
			}
		default:
			if !mapped[p.Name] {
				extraMaster.Add(p)
			}
		}
	}
	if in.Title == "" {
		return parsedTodo{}, errValidObject
	}
	if len(parents) > 1 {
		return parsedTodo{}, errValidParent
	}
	if len(parents) == 1 {
		in.ParentUID = &parents[0]
	}
	in.Done = status == "COMPLETED" || status == "CANCELLED" || completed != nil
	if in.Done {
		in.CompletedAt = completed
		if completed == nil {
			at := now.UTC().Truncate(time.Second)
			in.CompletedAt = &at
		}
		if status == "CANCELLED" {
			extraMaster.Add(ical.Prop{Name: "STATUS", Value: "CANCELLED"})
		}
	} else if status == "IN-PROCESS" {
		extraMaster.Add(ical.Prop{Name: "STATUS", Value: "IN-PROCESS"})
	}
	extraMaster.Children = master.Children
	// The stored data: the calendar's own properties, the master's unmapped
	// properties (an empty VTODO keeps its place), the overrides, the
	// VTIMEZONEs and the X- components.
	extra := &ical.Component{Name: "VCALENDAR"}
	for _, p := range cal.Props {
		if p.Name != "VERSION" && p.Name != "PRODID" {
			extra.Add(p)
		}
	}
	extra.Children = append(extra.Children, extraMaster)
	extra.Children = append(extra.Children, overrides...)
	extra.Children = append(extra.Children, timezones...)
	extra.Children = append(extra.Children, others...)
	if len(extra.Props) > 0 || len(extraMaster.Props) > 0 || len(extra.Children) > 1 || len(extraMaster.Children) > 0 {
		s := string(ical.Encode(extra))
		in.Extra = &s
	}
	return out, nil
}

// priorityLevel maps a PRIORITY value to a priority level.
func priorityLevel(v int) string {
	switch {
	case v == 1 || v == 2:
		return todos.PriorityUrgent
	case v == 3 || v == 4:
		return todos.PriorityHigh
	case v >= 6:
		return todos.PriorityLow
	}
	return todos.PriorityNormal
}

// priorityValue maps a priority level to the PRIORITY Boardly writes.
func priorityValue(level string) int {
	switch level {
	case todos.PriorityUrgent:
		return 1
	case todos.PriorityHigh:
		return 3
	case todos.PriorityLow:
		return 9
	}
	return 5
}

// parseDue reads DUE: a date, a time in UTC, a zoned time, or a floating
// time. A zone that isn't an IANA zone is converted to UTC with its
// VTIMEZONE. Seconds are dropped.
func parseDue(p ical.Prop, cal *ical.Component) (*todos.Due, error) {
	v := strings.TrimSpace(p.Value)
	if strings.EqualFold(p.Param("VALUE"), "DATE") || len(v) == len(dateFormat) {
		d, err := time.Parse(dateFormat, v)
		if err != nil {
			return nil, err
		}
		return &todos.Due{Date: d.Format(time.DateOnly)}, nil
	}
	clock := func(t time.Time) *todos.Due {
		c := t.Format("15:04")
		return &todos.Due{Date: t.Format(time.DateOnly), Time: &c}
	}
	if strings.HasSuffix(v, "Z") {
		t, err := time.Parse(utcFormat, v)
		if err != nil {
			return nil, err
		}
		d := clock(t)
		utc := "UTC"
		d.TimeZone = &utc
		return d, nil
	}
	t, err := time.Parse(localFormat, v)
	if err != nil {
		return nil, err
	}
	tzid := p.Param("TZID")
	if tzid == "" {
		return clock(t), nil
	}
	vtz := findTimezone(cal, tzid)
	if name, ok := ianaZone(tzid, vtz); ok {
		d := clock(t)
		d.TimeZone = &name
		return d, nil
	}
	if vtz == nil {
		return nil, errors.New("unknown TZID without VTIMEZONE")
	}
	u, err := localToUTC(vtz, t)
	if err != nil {
		return nil, err
	}
	d := clock(u)
	utc := "UTC"
	d.TimeZone = &utc
	return d, nil
}

// propTime reads a DATE or DATE-TIME property as a point in time. Dates and
// floating times are read in UTC.
func propTime(p ical.Prop, cal *ical.Component) (time.Time, error) {
	v := strings.TrimSpace(p.Value)
	if i := strings.IndexByte(v, ','); i >= 0 {
		v = v[:i]
	}
	if strings.EqualFold(p.Param("VALUE"), "DATE") || len(v) == len(dateFormat) {
		return time.Parse(dateFormat, v)
	}
	if strings.HasSuffix(v, "Z") {
		return time.Parse(utcFormat, v)
	}
	t, err := time.Parse(localFormat, v)
	if err != nil {
		return time.Time{}, err
	}
	tzid := p.Param("TZID")
	if tzid == "" {
		return t, nil
	}
	vtz := findTimezone(cal, tzid)
	if name, ok := ianaZone(tzid, vtz); ok {
		loc, _ := time.LoadLocation(name)
		return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, loc).UTC(), nil
	}
	if vtz == nil {
		return t, nil
	}
	return localToUTC(vtz, t)
}

var imageRe = regexp.MustCompile(`!\[([^\]\n]*)\]\(`)

// descriptionFromMarkdown reads a DESCRIPTION as Markdown: task items become
// bullet items starting with "[ ] " or "[x] ", images become links, and
// locations become text. A description larger than a todo may have is
// errMaxResourceSize; nil means no description.
func descriptionFromMarkdown(src string) (*notes.Doc, error) {
	if strings.TrimSpace(src) == "" {
		return nil, nil
	}
	doc := notes.FromMarkdown(imageRe.ReplaceAllString(src, "[$1]("), nil)
	blocks := make([]notes.Block, 0, len(doc.Blocks))
	for _, b := range doc.Blocks {
		blocks = append(blocks, downgrade(b))
	}
	doc.Blocks = blocks
	raw, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	if len(raw) > notes.MaxDescriptionSize {
		return nil, errMaxResourceSize
	}
	d, err := notes.ParseDescription(raw)
	if err != nil {
		// Whatever the document can't hold: keep the text.
		text := notes.FromText(src)
		if raw, err = json.Marshal(text); err != nil {
			return nil, err
		}
		if d, err = notes.ParseDescription(raw); err != nil {
			return nil, errValidObject
		}
	}
	return d, nil
}

// downgrade turns what a description can't hold into what it can: task
// lists into bullet lists, attachments and locations into paragraphs.
func downgrade(b notes.Block) notes.Block {
	switch b.Type {
	case notes.BlockList:
		task := b.Style == notes.ListTask
		if task {
			b.Style = notes.ListBullet
		}
		if b.Items != nil {
			items := make([]notes.Item, len(*b.Items))
			for i, it := range *b.Items {
				if task {
					box := "[ ] "
					if it.Checked != nil && *it.Checked {
						box = "[x] "
					}
					it.Content = append([]notes.Inline{{Type: notes.InlineText, Text: &box}}, it.Content...)
				}
				it.ID, it.Checked = "", nil
				if it.Children != nil {
					c := downgrade(*it.Children)
					it.Children = &c
				}
				items[i] = it
			}
			b.Items = &items
		}
		return b
	case notes.BlockLocation:
		text := ""
		if b.Label != nil {
			text = *b.Label + " "
		}
		if b.Lat != nil && b.Lng != nil {
			text += "(geo:" + notes.FormatCoordinate(*b.Lat) + "," + notes.FormatCoordinate(*b.Lng) + ")"
		}
		return notes.Block{Type: notes.BlockParagraph, Content: &[]notes.Inline{{Type: notes.InlineText, Text: &text}}}
	case notes.BlockAttachment:
		text := b.ID
		return notes.Block{Type: notes.BlockParagraph, Content: &[]notes.Inline{{Type: notes.InlineText, Text: &text}}}
	}
	return b
}

// renderTodo writes a todo as one VCALENDAR: its mapped properties merged
// into the stored master VTODO, the stored overrides, a VTIMEZONE for every
// TZID used, and the stored components.
func renderTodo(t todos.Todo) []byte {
	return ical.Encode(todoCalendar(t))
}

func todoCalendar(t todos.Todo) *ical.Component {
	stored := todos.ParseExtra(t.ICalExtra)
	cal := &ical.Component{Name: "VCALENDAR"}
	cal.Add(ical.Prop{Name: "VERSION", Value: "2.0"})
	cal.Add(ical.Prop{Name: "PRODID", Value: ical.EscapeText(ProdID)})
	var storedMaster *ical.Component
	var rest []*ical.Component
	if stored != nil {
		for _, p := range stored.Props {
			cal.Add(p)
		}
		storedMaster = todos.MasterTodo(stored)
		for _, c := range stored.Children {
			if c != storedMaster && c.Name != "VTIMEZONE" {
				rest = append(rest, c)
			}
		}
	}

	m := &ical.Component{Name: "VTODO"}
	stamp := t.UpdatedAt.UTC().Format(utcFormat)
	m.Add(ical.Prop{Name: "UID", Value: ical.EscapeText(t.UID)})
	m.Add(ical.Prop{Name: "DTSTAMP", Value: stamp})
	m.Add(ical.Prop{Name: "CREATED", Value: t.CreatedAt.UTC().Format(utcFormat)})
	m.Add(ical.Prop{Name: "LAST-MODIFIED", Value: stamp})
	m.Add(ical.Prop{Name: "SEQUENCE", Value: strconv.Itoa(max(t.Version-1, 0))})
	m.SetText("SUMMARY", t.Title)
	if t.Description != nil {
		if md := notes.ToMarkdown(*t.Description, nil); md != "" {
			m.SetText("DESCRIPTION", md)
		}
	}
	priority := priorityValue(t.Priority)
	if t.ICalPriority != nil && priorityLevel(*t.ICalPriority) == t.Priority {
		priority = *t.ICalPriority
	}
	m.Add(ical.Prop{Name: "PRIORITY", Value: strconv.Itoa(priority)})
	zones := map[string]int{} // TZID → year of a date that uses it
	if t.Due != nil {
		m.Add(dueProp(*t.Due, zones))
	}
	storedStatus := ""
	if storedMaster != nil {
		if p := storedMaster.Get("STATUS"); p != nil {
			storedStatus = strings.ToUpper(p.Value)
		}
	}
	switch {
	case t.Done && storedStatus == "CANCELLED":
		m.Add(ical.Prop{Name: "STATUS", Value: "CANCELLED"})
	case t.Done:
		m.Add(ical.Prop{Name: "STATUS", Value: "COMPLETED"})
	case storedStatus == "IN-PROCESS":
		m.Add(ical.Prop{Name: "STATUS", Value: "IN-PROCESS"})
	default:
		m.Add(ical.Prop{Name: "STATUS", Value: "NEEDS-ACTION"})
	}
	if t.Done && t.CompletedAt != nil {
		m.Add(ical.Prop{Name: "COMPLETED", Value: t.CompletedAt.UTC().Format(utcFormat)})
	}
	if t.ParentUID != nil {
		m.Add(ical.Prop{Name: "RELATED-TO", Params: []ical.Param{{Name: "RELTYPE", Values: []string{"PARENT"}}},
			Value: ical.EscapeText(*t.ParentUID)})
	}
	if t.SectionID != nil {
		m.SetText("X-BOARDLY-SECTION", *t.SectionID)
	}
	if t.SectionTitle != nil {
		m.SetText("X-STATUS", *t.SectionTitle)
	}
	m.Add(ical.Prop{Name: "X-APPLE-SORT-ORDER", Value: strconv.Itoa(t.Position)})
	if storedMaster != nil {
		for _, p := range storedMaster.Props {
			if p.Name == "STATUS" || mapped[p.Name] {
				continue
			}
			m.Add(p)
		}
		m.Children = storedMaster.Children
	}

	addTimezones(cal, stored, m, rest, zones)
	cal.Children = append(cal.Children, m)
	cal.Children = append(cal.Children, rest...)
	return cal
}

// addTimezones adds to cal a VTIMEZONE for every TZID in zones, in the
// master component m and in the other components rest: the stored one, or
// one generated from Go's zone database.
func addTimezones(cal, stored, m *ical.Component, rest []*ical.Component, zones map[string]int) {
	collectZones(m, zones)
	for _, c := range rest {
		collectZones(c, zones)
	}
	for _, tzid := range slices.Sorted(maps.Keys(zones)) {
		year := zones[tzid]
		if vtz := findTimezone(stored, tzid); vtz != nil {
			cal.Children = append(cal.Children, vtz)
		} else if validIANA(tzid) {
			cal.Children = append(cal.Children, generateTimezone(tzid, year))
		}
	}
}

// dueProp writes a due date: a date, a floating time, a time in UTC or a
// zoned one, whose zone it adds to zones.
func dueProp(d todos.Due, zones map[string]int) ical.Prop {
	date, _ := time.Parse(time.DateOnly, d.Date)
	if d.Time == nil {
		return ical.Prop{Name: "DUE", Params: []ical.Param{{Name: "VALUE", Values: []string{"DATE"}}}, Value: date.Format(dateFormat)}
	}
	clock, _ := time.Parse("15:04", *d.Time)
	local := time.Date(date.Year(), date.Month(), date.Day(), clock.Hour(), clock.Minute(), 0, 0, time.UTC)
	switch {
	case d.TimeZone == nil:
		return ical.Prop{Name: "DUE", Value: local.Format(localFormat)}
	case *d.TimeZone == "UTC" || *d.TimeZone == "Etc/UTC":
		return ical.Prop{Name: "DUE", Value: local.Format(utcFormat)}
	}
	zones[*d.TimeZone] = date.Year()
	return ical.Prop{Name: "DUE", Params: []ical.Param{{Name: "TZID", Values: []string{*d.TimeZone}}}, Value: local.Format(localFormat)}
}

// collectZones adds the TZIDs of c's properties, and of its sub-components,
// to zones.
func collectZones(c *ical.Component, zones map[string]int) {
	for _, p := range c.Props {
		tzid := p.Param("TZID")
		if tzid == "" {
			continue
		}
		if _, ok := zones[tzid]; ok {
			continue
		}
		year := time.Now().Year()
		if len(p.Value) >= 4 {
			if y, err := strconv.Atoi(p.Value[:4]); err == nil {
				year = y
			}
		}
		zones[tzid] = year
	}
	for _, ch := range c.Children {
		collectZones(ch, zones)
	}
}
