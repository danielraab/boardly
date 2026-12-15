package caldav

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"boardly/internal/dbtest"
	"boardly/internal/ical"
	"boardly/internal/todos"
	"boardly/internal/users"
)

var testNow = time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)

func cal(lines ...string) []byte {
	return []byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Test//EN\r\nBEGIN:VTODO\r\nUID:t1\r\nSUMMARY:Call plumber\r\n" +
		strings.Join(lines, "\r\n") + "\r\nEND:VTODO\r\nEND:VCALENDAR\r\n")
}

func unfold(s string) string { return strings.ReplaceAll(s, "\r\n ", "") }

// storeFixture is a store with Ann and her project "Home".
type storeFixture struct {
	ctx       context.Context
	s         *todos.Store
	ann, home string
}

func newStoreFixture(t *testing.T) storeFixture {
	t.Helper()
	database := dbtest.Open(t)
	ctx := context.Background()
	u, err := users.NewStore(database).EnsureByEmail(ctx, database, "ann@example.org")
	if err != nil {
		t.Fatal(err)
	}
	s := todos.NewStore(database)
	p, err := s.CreateProject(ctx, u.ID, todos.NewProject{Title: "Home"})
	if err != nil {
		t.Fatal(err)
	}
	return storeFixture{ctx: ctx, s: s, ann: u.ID, home: p.ID}
}

// put stores a body as the resource name and returns the todo.
func (f storeFixture) put(t *testing.T, name string, body []byte) todos.Todo {
	t.Helper()
	parsed, err := parseTodo(body, testNow)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	got, _, err := f.s.DavPut(f.ctx, f.ann, f.home, name, parsed.DavInput,
		func(string) bool { return true }, func(*todos.Todo) error { return nil })
	if err != nil {
		t.Fatalf("put: %v", err)
	}
	return got
}

func (f storeFixture) patch(t *testing.T, id string, p todos.TodoPatch) todos.Todo {
	t.Helper()
	cur, err := f.s.Todo(f.ctx, f.ann, id)
	if err != nil {
		t.Fatal(err)
	}
	p.Version = cur.Version
	got, _, err := f.s.UpdateTodo(f.ctx, f.ann, id, p)
	if err != nil {
		t.Fatalf("patch: %v", err)
	}
	return got
}

// TestPropertiesKeptAsReceived checks that every property of "Properties
// kept as received" survives a PUT, an edit on the web and a GET.
func TestPropertiesKeptAsReceived(t *testing.T) {
	f := newStoreFixture(t)
	kept := [][]string{
		{"RRULE:FREQ=WEEKLY;BYDAY=MO"},
		{"RDATE;VALUE=DATE:20261224,20261231"},
		{"EXDATE:20261214T090000Z"},
		{"DTSTART;TZID=Europe/Vienna:20261210T090000"},
		{"PERCENT-COMPLETE:40"},
		{`CATEGORIES:Phone,Home\, garden`},
		{"CLASS:PRIVATE"},
		{"URL:https://example.org/x"},
		{`LOCATION:Kitchen\; upstairs`},
		{"GEO:48.2;16.37"},
		{"COMMENT:call before noon"},
		{"ATTACH;FMTTYPE=text/plain:https://example.org/a.txt"},
		{"ORGANIZER;CN=Ann:mailto:ann@example.org"},
		{`ATTENDEE;CN="Bob, the builder";PARTSTAT=ACCEPTED:mailto:bob@example.org`},
		{"CONTACT:Jim Dolittle\\, ABC Industries\\, +1-919-555-1234"},
		{"RESOURCES:EASEL,PROJECTOR"},
		{"REQUEST-STATUS:2.0;Success"},
		{"RELATED-TO;RELTYPE=SIBLING:other-uid"},
		{"COLOR:turquoise"},
		{"IMAGE;VALUE=URI;DISPLAY=BADGE:https://example.org/i.png"},
		{"CONFERENCE;VALUE=URI;FEATURE=AUDIO:tel:+1-412-555-0123"},
		{"LINK;LINKREL=latest-version;VALUE=URI:https://example.org/v"},
		{"CONCEPT:https://example.org/c"},
		{"REFID:ref-1"},
		{"STRUCTURED-DATA;VALUE=URI:https://example.org/d.json"},
		{"X-OC-HIDESUBTASKS:1"},
		{"X-APPLE-ITEM-LONG-LINE:" + strings.Repeat("ä", 60)},
		{"FUTURE-IANA-PROP;PARAM=x:value"},
		{"BEGIN:VALARM", "ACTION:DISPLAY", "DESCRIPTION:Reminder", "TRIGGER;RELATED=END:-PT15M", "END:VALARM"},
	}
	for i, lines := range kept {
		name := "k" + string(rune('a'+i)) + ".ics"
		todo := f.put(t, name, []byte(strings.Replace(string(cal(lines...)), "UID:t1", "UID:"+name, 1)))
		f.patch(t, todo.ID, todos.TodoPatch{Title: ptr("Call the plumber")})
		got, err := f.s.DavTodo(f.ctx, f.home, name)
		if err != nil {
			t.Fatal(err)
		}
		out := unfold(string(renderTodo(got)))
		for _, l := range lines {
			if !strings.Contains(out, l+"\r\n") {
				t.Errorf("%s: %q lost:\n%s", name, l, out)
			}
		}
		if !strings.Contains(out, "SUMMARY:Call the plumber\r\n") {
			t.Errorf("%s: web edit missing", name)
		}
		if _, err := ical.Decode([]byte(out)); err != nil {
			t.Errorf("%s: output doesn't parse: %v", name, err)
		}
	}

	// Overrides and calendar properties.
	body := []byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:x\r\nX-WR-CALNAME:Lists\r\n" +
		"BEGIN:VTODO\r\nUID:r1\r\nSUMMARY:Water\r\nRRULE:FREQ=DAILY\r\nDTSTART:20261201T080000Z\r\nEND:VTODO\r\n" +
		"BEGIN:VTODO\r\nUID:r1\r\nRECURRENCE-ID:20261205T080000Z\r\nSUMMARY:Water twice\r\nEND:VTODO\r\nEND:VCALENDAR\r\n")
	todo := f.put(t, "r1.ics", body)
	if !todo.Recurring || todo.Title != "Water" {
		t.Errorf("recurring todo: %+v", todo)
	}
	out := unfold(string(renderTodo(todo)))
	for _, want := range []string{"X-WR-CALNAME:Lists", "RECURRENCE-ID:20261205T080000Z", "SUMMARY:Water twice", "RRULE:FREQ=DAILY"} {
		if !strings.Contains(out, want) {
			t.Errorf("override data lost %q:\n%s", want, out)
		}
	}

	// The exceptions: other description forms, DURATION and PERCENT-COMPLETE.
	todo = f.put(t, "x.ics", []byte(strings.Replace(string(cal("X-ALT-DESC;FMTTYPE=text/html:<b>x</b>", "DURATION:PT1H", "DTSTART:20261210T090000Z", "PERCENT-COMPLETE:50")), "UID:t1", "UID:x", 1)))
	f.patch(t, todo.ID, todos.TodoPatch{Description: []byte(`{"v":1,"blocks":[{"type":"paragraph","content":[{"type":"text","text":"new"}]}]}`)})
	f.patch(t, todo.ID, todos.TodoPatch{Due: ptr(&todos.Due{Date: "2026-12-24"})})
	f.patch(t, todo.ID, todos.TodoPatch{Done: ptr(true)})
	got, _ := f.s.DavTodo(f.ctx, f.home, "x.ics")
	out = unfold(string(renderTodo(got)))
	for _, gone := range []string{"X-ALT-DESC", "DURATION", "PERCENT-COMPLETE"} {
		if strings.Contains(out, gone) {
			t.Errorf("%s kept after the change in Boardly:\n%s", gone, out)
		}
	}
	if !strings.Contains(out, "DTSTART:20261210T090000Z") || !strings.Contains(out, "DESCRIPTION:new") {
		t.Errorf("exceptions removed too much:\n%s", out)
	}
	// A PUT replaces everything stored before.
	got = f.put(t, "ka.ics", []byte(strings.Replace(string(cal()), "UID:t1", "UID:ka.ics", 1)))
	if got.ICalExtra != nil || got.Recurring {
		t.Errorf("stored data after a plain PUT: %v", *got.ICalExtra)
	}
}

func ptr[T any](v T) *T { return &v }

func TestPriorityMapping(t *testing.T) {
	for _, tc := range []struct {
		in    string
		level string
		out   string
	}{
		{"", todos.PriorityNormal, "PRIORITY:5"},
		{"PRIORITY:0", todos.PriorityNormal, "PRIORITY:0"},
		{"PRIORITY:1", todos.PriorityUrgent, "PRIORITY:1"},
		{"PRIORITY:2", todos.PriorityUrgent, "PRIORITY:2"},
		{"PRIORITY:3", todos.PriorityHigh, "PRIORITY:3"},
		{"PRIORITY:4", todos.PriorityHigh, "PRIORITY:4"},
		{"PRIORITY:5", todos.PriorityNormal, "PRIORITY:5"},
		{"PRIORITY:7", todos.PriorityLow, "PRIORITY:7"},
		{"PRIORITY:9", todos.PriorityLow, "PRIORITY:9"},
	} {
		lines := []string{}
		if tc.in != "" {
			lines = append(lines, tc.in)
		}
		p, err := parseTodo(cal(lines...), testNow)
		if err != nil {
			t.Fatal(err)
		}
		if p.Priority != tc.level {
			t.Errorf("%q read as %s, want %s", tc.in, p.Priority, tc.level)
		}
		todo := todos.Todo{UID: "t", Title: "x", Priority: p.Priority, ICalPriority: p.ICalPriority}
		if out := string(renderTodo(todo)); !strings.Contains(out, tc.out+"\r\n") {
			t.Errorf("%q written back without %s", tc.in, tc.out)
		}
	}
	// A level changed in Boardly is written as the level's value.
	seven := 7
	if out := string(renderTodo(todos.Todo{UID: "t", Title: "x", Priority: todos.PriorityUrgent, ICalPriority: &seven})); !strings.Contains(out, "PRIORITY:1\r\n") {
		t.Errorf("changed level: %s", out)
	}
	if _, err := parseTodo(cal("PRIORITY:12"), testNow); !errors.Is(err, errValidObject) {
		t.Errorf("PRIORITY:12: %v", err)
	}
}

func TestDueMapping(t *testing.T) {
	vienna := "BEGIN:VTIMEZONE\r\nTZID:/mozilla.org/20050126_1/Europe/Vienna\r\nX-LIC-LOCATION:Europe/Vienna\r\nEND:VTIMEZONE\r\n"
	for _, tc := range []struct {
		name, line, tz, date, clock, zone, out string
	}{
		{"date", "DUE;VALUE=DATE:20261224", "", "2026-12-24", "", "", "DUE;VALUE=DATE:20261224"},
		{"utc", "DUE:20261224T180045Z", "", "2026-12-24", "18:00", "UTC", "DUE:20261224T180000Z"},
		{"iana", "DUE;TZID=Europe/Vienna:20261224T180000", "", "2026-12-24", "18:00", "Europe/Vienna", "DUE;TZID=Europe/Vienna:20261224T180000"},
		{"x-lic-location", "DUE;TZID=/mozilla.org/20050126_1/Europe/Vienna:20261224T180000", vienna, "2026-12-24", "18:00", "Europe/Vienna", "DUE;TZID=Europe/Vienna:20261224T180000"},
		{"floating", "DUE:20261224T180000", "", "2026-12-24", "18:00", "", "DUE:20261224T180000"},
	} {
		body := cal(tc.line)
		if tc.tz != "" {
			body = []byte(strings.Replace(string(body), "BEGIN:VTODO", strings.TrimSuffix(tc.tz, "\r\n")+"\r\nBEGIN:VTODO", 1))
		}
		p, err := parseTodo(body, testNow)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		d := p.Due
		if d == nil || d.Date != tc.date || (tc.clock == "") != (d.Time == nil) || (d.Time != nil && *d.Time != tc.clock) ||
			(tc.zone == "") != (d.TimeZone == nil) || (d.TimeZone != nil && *d.TimeZone != tc.zone) {
			t.Errorf("%s: due %+v", tc.name, d)
			continue
		}
		out := string(renderTodo(todos.Todo{UID: "t", Title: "x", Priority: todos.PriorityNormal, Due: d}))
		if !strings.Contains(out, tc.out+"\r\n") {
			t.Errorf("%s: written back without %s:\n%s", tc.name, tc.out, out)
		}
		if tc.zone == "Europe/Vienna" && !strings.Contains(out, "BEGIN:VTIMEZONE\r\nTZID:Europe/Vienna") {
			t.Errorf("%s: no VTIMEZONE:\n%s", tc.name, out)
		}
	}
	// DURATION without DUE: no due date, both kept.
	p, err := parseTodo(cal("DTSTART:20261210T090000Z", "DURATION:PT2H"), testNow)
	if err != nil || p.Due != nil || p.Extra == nil || !strings.Contains(*p.Extra, "DURATION:PT2H") {
		t.Errorf("DURATION: %+v, %v", p.DavInput, err)
	}
	if _, err := parseTodo(cal("DUE;TZID=Nowhere/City:20261224T180000"), testNow); !errors.Is(err, errValidObject) {
		t.Errorf("unknown zone without VTIMEZONE: %v", err)
	}
}

func TestStatusMapping(t *testing.T) {
	for _, tc := range []struct {
		lines []string
		done  bool
		out   string
	}{
		{nil, false, "STATUS:NEEDS-ACTION"},
		{[]string{"STATUS:NEEDS-ACTION"}, false, "STATUS:NEEDS-ACTION"},
		{[]string{"STATUS:IN-PROCESS"}, false, "STATUS:IN-PROCESS"},
		{[]string{"STATUS:COMPLETED", "COMPLETED:20261210T080000Z"}, true, "COMPLETED:20261210T080000Z"},
		{[]string{"COMPLETED:20261210T080000Z"}, true, "STATUS:COMPLETED"},
		{[]string{"STATUS:CANCELLED"}, true, "STATUS:CANCELLED"},
	} {
		p, err := parseTodo(cal(tc.lines...), testNow)
		if err != nil {
			t.Fatal(err)
		}
		if p.Done != tc.done {
			t.Errorf("%v: done %v", tc.lines, p.Done)
		}
		todo := todos.Todo{UID: "t", Title: "x", Priority: todos.PriorityNormal, Done: p.Done, CompletedAt: p.CompletedAt, ICalExtra: p.Extra}
		if out := string(renderTodo(todo)); !strings.Contains(out, tc.out+"\r\n") {
			t.Errorf("%v: written back without %s:\n%s", tc.lines, tc.out, out)
		}
	}
	// Done without COMPLETED: the time of the request.
	p, _ := parseTodo(cal("STATUS:COMPLETED"), testNow)
	if p.CompletedAt == nil || !p.CompletedAt.Equal(testNow) {
		t.Errorf("completed at %v, want the request time", p.CompletedAt)
	}
}

func TestDescriptionMapping(t *testing.T) {
	for _, tc := range []struct {
		in, out string
	}{
		{`Ask about the\nboiler`, `Ask about the\nboiler`},
		{`- kitchen\n- bathroom`, `- kitchen\n- bathroom`},
		// Markdown escapes the brackets, and TEXT escapes the backslashes.
		{`- [ ] tiles\n- [x] paint`, `- \\[ \\] tiles\n- \\[x\\] paint`},
		{`![plan](https://example.org/p.png)`, `[plan](https://example.org/p.png)`},
		{`**bold** and _it_`, `**bold** and *it*`},
	} {
		p, err := parseTodo(cal("DESCRIPTION:"+tc.in), testNow)
		if err != nil || p.Description == nil {
			t.Fatalf("%q: %v", tc.in, err)
		}
		out := unfold(string(renderTodo(todos.Todo{UID: "t", Title: "x", Priority: todos.PriorityNormal, Description: p.Description})))
		if !strings.Contains(out, "DESCRIPTION:"+tc.out+"\r\n") {
			t.Errorf("%q: written back as\n%s\nwant DESCRIPTION:%s", tc.in, out, tc.out)
		}
	}
	if p, _ := parseTodo(cal("DESCRIPTION:"), testNow); p.Description != nil {
		t.Error("empty description kept")
	}
}

func TestParseErrors(t *testing.T) {
	for name, tc := range map[string]struct {
		body string
		want error
	}{
		"no summary":    {"BEGIN:VCALENDAR\r\nBEGIN:VTODO\r\nUID:a\r\nEND:VTODO\r\nEND:VCALENDAR\r\n", errValidObject},
		"long summary":  {string(cal()[:0]) + strings.Replace(string(cal()), "Call plumber", strings.Repeat("x", 501), 1), errValidObject},
		"no uid":        {"BEGIN:VCALENDAR\r\nBEGIN:VTODO\r\nSUMMARY:a\r\nEND:VTODO\r\nEND:VCALENDAR\r\n", errValidObject},
		"two masters":   {"BEGIN:VCALENDAR\r\nBEGIN:VTODO\r\nUID:a\r\nSUMMARY:a\r\nEND:VTODO\r\nBEGIN:VTODO\r\nUID:a\r\nSUMMARY:a\r\nEND:VTODO\r\nEND:VCALENDAR\r\n", errValidObject},
		"journal":       {"BEGIN:VCALENDAR\r\nBEGIN:VJOURNAL\r\nUID:a\r\nEND:VJOURNAL\r\nEND:VCALENDAR\r\n", errSupportedComponent},
		"two calendars": {string(cal()) + string(cal()), errValidCalendarData},
		"two parents":   {string(cal("RELATED-TO:a", "RELATED-TO;RELTYPE=PARENT:b")), errValidParent},
		"broken":        {"BEGIN:VCALENDAR\r\nBEGIN:VTODO\r\n", errValidCalendarData},
	} {
		if _, err := parseTodo([]byte(tc.body), testNow); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", name, err, tc.want)
		}
	}
	body := []byte(strings.Replace(string(cal()), "SUMMARY:Call plumber", `SUMMARY:Call\nplumber`, 1))
	if p, err := parseTodo(body, testNow); err != nil || p.Title != "Call plumber" {
		t.Errorf("line break in summary: %q, %v", p.Title, err)
	}
}

func TestTimezones(t *testing.T) {
	// A generated VTIMEZONE converts like Go's zone database.
	vtz := generateTimezone("Europe/Vienna", 2026)
	for _, at := range []time.Time{
		time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC),
		time.Date(2026, 7, 15, 12, 0, 0, 0, time.UTC),
		time.Date(2027, 3, 28, 1, 30, 0, 0, time.UTC),
		time.Date(2027, 3, 28, 3, 30, 0, 0, time.UTC),
	} {
		got, err := localToUTC(vtz, at)
		if err != nil {
			t.Fatal(err)
		}
		loc, _ := time.LoadLocation("Europe/Vienna")
		want := time.Date(at.Year(), at.Month(), at.Day(), at.Hour(), at.Minute(), 0, 0, loc).UTC()
		if !got.Equal(want) {
			t.Errorf("%v: %v, want %v", at, got, want)
		}
	}
	// A zone without transitions.
	if vtz := generateTimezone("Asia/Kolkata", 2026); len(vtz.Children) != 1 || vtz.Children[0].Get("TZOFFSETTO").Value != "+0530" {
		t.Errorf("Kolkata: %s", ical.Encode(vtz))
	}
	for byday, want := range map[string]int{"-1SU": 25, "1SU": 4, "2SU": 11, "-1SA": 31} {
		if got, ok := nthWeekday(byday, 2026, 10); !ok || got != want {
			t.Errorf("%s in October 2026: %d, want %d", byday, got, want)
		}
	}
	if name, ok := ianaZone("/citadel.org/20190914_1/America/New_York", nil); !ok || name != "America/New_York" {
		t.Errorf("vendor prefix: %q", name)
	}
}

func TestCodec(t *testing.T) {
	long := ical.Prop{Name: "DESCRIPTION", Value: ical.EscapeText(strings.Repeat("ö", 100) + "\nend, here; ok")}
	c := &ical.Component{Name: "VTODO", Props: []ical.Prop{long}}
	out := string(ical.Encode(c))
	for _, line := range strings.Split(strings.TrimSuffix(out, "\r\n"), "\r\n") {
		if len(line) > 75 {
			t.Errorf("line of %d octets: %q", len(line), line)
		}
	}
	back, err := ical.Decode([]byte(out))
	if err != nil || len(back) != 1 || back[0].Get("DESCRIPTION").Text() != strings.Repeat("ö", 100)+"\nend, here; ok" {
		t.Errorf("round trip: %v %v", back, err)
	}
	// Parameters with quotes, commas and line breaks.
	p := ical.Prop{Name: "ATTENDEE", Params: []ical.Param{{Name: "CN", Values: []string{`Bob "B", jr.`}}}, Value: "mailto:b@example.org"}
	back, err = ical.Decode(ical.Encode(&ical.Component{Name: "VTODO", Props: []ical.Prop{p}}))
	if err != nil || back[0].Props[0].Param("CN") != `Bob "B", jr.` {
		t.Errorf("parameter round trip: %+v %v", back, err)
	}
	if _, err := ical.Decode([]byte("BEGIN:VTODO\r\nEND:VEVENT\r\n")); err == nil {
		t.Error("mismatched END accepted")
	}
}

// TestSectionsAsStatus checks "Sections as extended status": X-STATUS
// chooses or creates the section when it differs from the current
// section's title, and is written as the section's title.
func TestSectionsAsStatus(t *testing.T) {
	f := newStoreFixture(t)
	section := func(title string) todos.Section {
		t.Helper()
		s, err := f.s.CreateSection(f.ctx, f.ann, todos.NewSection{ProjectID: f.home, Title: title})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	garden, later := section("Garden"), section("Later")
	sectionsNamed := func(title string) []todos.Section {
		t.Helper()
		secs, _, err := f.s.ProjectTodos(f.ctx, f.ann, f.home, true)
		if err != nil {
			t.Fatal(err)
		}
		var out []todos.Section
		for _, s := range secs {
			if s.Title == title {
				out = append(out, s)
			}
		}
		return out
	}
	mow := func(lines ...string) []byte {
		return []byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Test//EN\r\nBEGIN:VTODO\r\nUID:mow\r\nSUMMARY:Mow lawn\r\n" +
			strings.Join(lines, "\r\n") + "\r\nEND:VTODO\r\nEND:VCALENDAR\r\n")
	}
	sectionOf := func(td todos.Todo) string {
		if td.SectionID == nil {
			return ""
		}
		return *td.SectionID
	}

	// New todo with X-STATUS of an existing section.
	got := f.put(t, "mow.ics", mow("X-STATUS:Garden"))
	if sectionOf(got) != garden.ID {
		t.Fatalf("new todo in %q, want Garden", sectionOf(got))
	}
	if out := unfold(string(renderTodo(got))); !strings.Contains(out, "X-STATUS:Garden\r\n") || !strings.Contains(out, "X-BOARDLY-SECTION:"+garden.ID) {
		t.Errorf("written without X-STATUS:\n%s", out)
	}

	// Card moved in jtx Board: old X-BOARDLY-SECTION, new X-STATUS.
	if got = f.put(t, "mow.ics", mow("X-BOARDLY-SECTION:"+garden.ID, "X-STATUS:Later")); sectionOf(got) != later.ID {
		t.Errorf("moved card in %q, want Later", sectionOf(got))
	}

	// Section ID changed by another client, X-STATUS still the old title:
	// the ID decides.
	if got = f.put(t, "mow.ics", mow("X-STATUS:Later", "X-BOARDLY-SECTION:"+garden.ID)); sectionOf(got) != garden.ID {
		t.Errorf("changed ID with the current title: in %q, want Garden", sectionOf(got))
	}

	// Extended status dropped: stays in its section.
	if got = f.put(t, "mow.ics", mow("X-BOARDLY-SECTION:"+garden.ID)); sectionOf(got) != garden.ID {
		t.Errorf("dropped status: in %q, want Garden", sectionOf(got))
	}

	// New column in jtx Board.
	got = f.put(t, "mow.ics", mow("X-BOARDLY-SECTION:"+garden.ID, "X-STATUS:Next week"))
	next := sectionsNamed("Next week")
	if len(next) != 1 || sectionOf(got) != next[0].ID || next[0].Position != 2 {
		t.Errorf("new column: sections %+v, todo in %q", next, sectionOf(got))
	}

	// Subtask with another status: parent's section, no new section.
	sub := f.put(t, "fuel.ics", []byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:x\r\nBEGIN:VTODO\r\nUID:fuel\r\nSUMMARY:Buy fuel\r\nRELATED-TO;RELTYPE=PARENT:mow\r\nX-STATUS:Elsewhere\r\nEND:VTODO\r\nEND:VCALENDAR\r\n"))
	if sectionOf(sub) != next[0].ID || len(sectionsNamed("Elsewhere")) != 0 {
		t.Errorf("subtask in %q, sections named Elsewhere %d", sectionOf(sub), len(sectionsNamed("Elsewhere")))
	}

	// Duplicate titles: the first by position.
	section("Garden")
	if got = f.put(t, "mow.ics", mow("X-STATUS:Garden")); sectionOf(got) != garden.ID {
		t.Errorf("duplicate title: in %q, want the first Garden", sectionOf(got))
	}

	// A title no section may have is ignored.
	long := strings.Repeat("x", todos.MaxSectionTitle+1)
	if got = f.put(t, "mow.ics", mow("X-BOARDLY-SECTION:"+later.ID, "X-STATUS:"+long)); sectionOf(got) != later.ID || len(sectionsNamed(long)) != 0 {
		t.Errorf("too long status: in %q", sectionOf(got))
	}

	// Renaming a section gives its todos new revisions and the new title.
	before, err := f.s.Todo(f.ctx, f.ann, got.ID)
	if err != nil {
		t.Fatal(err)
	}
	yard := "Yard"
	if _, err := f.s.UpdateSection(f.ctx, f.ann, later.ID, todos.SectionPatch{Title: &yard}); err != nil {
		t.Fatal(err)
	}
	after, err := f.s.Todo(f.ctx, f.ann, got.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.DavRevision <= before.DavRevision || after.SectionTitle == nil || *after.SectionTitle != "Yard" {
		t.Errorf("after rename: revision %d (was %d), title %v", after.DavRevision, before.DavRevision, after.SectionTitle)
	}
}
