package caldav

import (
	"context"
	"errors"
	"strings"
	"testing"

	"boardly/internal/dbtest"
	"boardly/internal/notes"
	"boardly/internal/users"
)

func journal(lines ...string) []byte {
	return []byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Test//EN\r\nBEGIN:VJOURNAL\r\nUID:j1\r\n" +
		strings.Join(lines, "\r\n") + "\r\nEND:VJOURNAL\r\nEND:VCALENDAR\r\n")
}

func TestParseJournalMapping(t *testing.T) {
	in, err := parseJournal(journal(`SUMMARY:Stand\nup`, `DESCRIPTION:- [ ] milk\n- [x] bread`, "COLOR:teal", "X-BOARDLY-PINNED:TRUE",
		"DTSTART;VALUE=DATE:20261215", "GEO:48.2081765;16.373819", "LOCATION:Stephansplatz", "CATEGORIES:work", "DTSTAMP:20261201T000000Z",
		"SEQUENCE:4"))
	if err != nil {
		t.Fatal(err)
	}
	if in.UID != "j1" || in.Title == nil || *in.Title != "Stand up" || in.Description == nil || *in.Description != "- [ ] milk\n- [x] bread" {
		t.Errorf("uid, title, description: %q %v %v", in.UID, in.Title, in.Description)
	}
	if in.Color == nil || *in.Color != "teal" || in.Pinned == nil || !*in.Pinned {
		t.Errorf("colour, pinned: %v %v", in.Color, in.Pinned)
	}
	if in.Journal == nil || in.Journal.Date != "2026-12-15" || in.Journal.Time != nil {
		t.Errorf("journal: %+v", in.Journal)
	}
	if l := in.Location; l == nil || *l.Lat != 48.208177 || *l.Lng != 16.373819 || l.Label == nil || *l.Label != "Stephansplatz" {
		t.Errorf("location: %+v", in.Location)
	}
	if in.Extra == nil || !strings.Contains(*in.Extra, "CATEGORIES:work") {
		t.Errorf("extra: %v", in.Extra)
	}
	for _, generated := range []string{"DTSTAMP", "SEQUENCE", "SUMMARY", "GEO", "LOCATION", "COLOR", "DTSTART"} {
		if strings.Contains(*in.Extra, generated) {
			t.Errorf("extra keeps %s: %s", generated, *in.Extra)
		}
	}
}

func TestParseJournalValues(t *testing.T) {
	for name, tc := range map[string]struct {
		lines []string
		check func(notes.DavNoteInput) bool
	}{
		"no summary":       {nil, func(in notes.DavNoteInput) bool { return in.Title == nil && in.Description == nil }},
		"hex colour":       {[]string{"COLOR:#ff0000"}, func(in notes.DavNoteInput) bool { return in.Color != nil && *in.Color == "red" }},
		"css colour":       {[]string{"COLOR:orange"}, func(in notes.DavNoteInput) bool { return in.Color != nil && *in.Color == "orange" }},
		"other css colour": {[]string{"COLOR:royalblue"}, func(in notes.DavNoteInput) bool { return in.Color != nil && *in.Color == "blue" }},
		"gray":             {[]string{"COLOR:Gray"}, func(in notes.DavNoteInput) bool { return in.Color != nil && *in.Color == "grey" }},
		"no colour":        {[]string{"COLOR:shiny"}, func(in notes.DavNoteInput) bool { return in.Color == nil && in.KeepColor }},
		"missing colour":   {nil, func(in notes.DavNoteInput) bool { return in.Color == nil && !in.KeepColor }},
		"pinned false":     {[]string{"X-BOARDLY-PINNED:FALSE"}, func(in notes.DavNoteInput) bool { return in.Pinned != nil && !*in.Pinned }},
		"pinned missing":   {nil, func(in notes.DavNoteInput) bool { return in.Pinned == nil }},
		"location alone": {[]string{"LOCATION:Office"}, func(in notes.DavNoteInput) bool {
			return in.Location == nil && in.Extra != nil && strings.Contains(*in.Extra, "LOCATION:Office")
		}},
		"geo without label": {[]string{"GEO:48.2;16.37"}, func(in notes.DavNoteInput) bool { return in.Location != nil && in.Location.Label == nil }},
		"utc journal": {[]string{"DTSTART:20261215T093000Z"}, func(in notes.DavNoteInput) bool {
			return in.Journal != nil && *in.Journal.Time == "09:30" && *in.Journal.TimeZone == "UTC"
		}},
		"floating journal": {[]string{"DTSTART:20261215T093000"}, func(in notes.DavNoteInput) bool { return in.Journal != nil && in.Journal.TimeZone == nil }},
		"zoned journal":    {[]string{"DTSTART;TZID=Europe/Vienna:20261215T093000"}, func(in notes.DavNoteInput) bool { return in.Journal != nil && *in.Journal.TimeZone == "Europe/Vienna" }},
		"attach kept": {[]string{"ATTACH:https://example.org/a.pdf"}, func(in notes.DavNoteInput) bool {
			return in.Extra != nil && strings.Contains(*in.Extra, "ATTACH:https://example.org/a.pdf")
		}},
		"related-to kept": {[]string{"RELATED-TO;RELTYPE=PARENT:p1"}, func(in notes.DavNoteInput) bool {
			return in.Extra != nil && strings.Contains(*in.Extra, "RELATED-TO;RELTYPE=PARENT:p1")
		}},
		"no extra when bare": {[]string{"SUMMARY:x"}, func(in notes.DavNoteInput) bool { return in.Extra == nil }},
	} {
		in, err := parseJournal(journal(tc.lines...))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if !tc.check(in) {
			t.Errorf("%s: %+v", name, in)
		}
	}
}

func TestParseJournalRejects(t *testing.T) {
	for name, tc := range map[string]struct {
		body []byte
		want error
	}{
		"title too long":   {journal("SUMMARY:" + strings.Repeat("x", 201)), errValidObject},
		"geo out of range": {journal("GEO:91;0"), errValidObject},
		"geo not a number": {journal("GEO:a;b"), errValidObject},
		"bad start":        {journal("DTSTART:yesterday"), errValidObject},
		"todo":             {cal(), errSupportedComponent},
		"event":            {[]byte("BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nUID:e\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"), errSupportedComponent},
		"two uids": {[]byte("BEGIN:VCALENDAR\r\nBEGIN:VJOURNAL\r\nUID:a\r\nEND:VJOURNAL\r\nBEGIN:VJOURNAL\r\nUID:b\r\nEND:VJOURNAL\r\nEND:VCALENDAR\r\n"),
			errValidObject},
		"no uid":     {[]byte("BEGIN:VCALENDAR\r\nBEGIN:VJOURNAL\r\nSUMMARY:x\r\nEND:VJOURNAL\r\nEND:VCALENDAR\r\n"), errValidObject},
		"not ical":   {[]byte("hello"), errValidCalendarData},
		"no journal": {[]byte("BEGIN:VCALENDAR\r\nEND:VCALENDAR\r\n"), errValidObject},
	} {
		if _, err := parseJournal(tc.body); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", name, err, tc.want)
		}
	}
}

// noteFixture is a note store with Ann and her category "Home".
type noteFixture struct {
	ctx  context.Context
	s    *notes.Store
	ann  string
	home notes.DavCollection
}

func newNoteFixture(t *testing.T) noteFixture {
	t.Helper()
	database := dbtest.Open(t)
	ctx := context.Background()
	u, err := users.NewStore(database).EnsureByEmail(ctx, database, "ann@example.org")
	if err != nil {
		t.Fatal(err)
	}
	s := notes.NewStore(database)
	c, err := s.CreateCategory(ctx, u.ID, notes.NewCategory{Title: "Home"})
	if err != nil {
		t.Fatal(err)
	}
	home, err := s.DavCollection(ctx, notes.Scope{UserID: u.ID, Mode: notes.ScopeAll}, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	return noteFixture{ctx: ctx, s: s, ann: u.ID, home: home}
}

func (f noteFixture) put(t *testing.T, name string, body []byte) notes.DavNote {
	t.Helper()
	in, err := parseJournal(body)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	in.Origin = "https://boardly.example"
	if _, err := f.s.DavPut(f.ctx, f.ann, f.home, name, in, func(string) bool { return true }, func(*notes.DavNote) error { return nil }); err != nil {
		t.Fatalf("put: %v", err)
	}
	n, err := f.s.DavNote(f.ctx, f.ann, f.home, name)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestJournalRoundTrip(t *testing.T) {
	f := newNoteFixture(t)
	kept := []string{
		"CATEGORIES:meeting,work", "STATUS:FINAL", "CLASS:PRIVATE", "RELATED-TO;RELTYPE=CHILD:c1",
		"ATTACH;FMTTYPE=image/png;ENCODING=BASE64;VALUE=BINARY:iVBORw0KGgo=", "X-JTX-CUSTOM;X-P=1:value", "URL:https://example.org",
		"CONTACT:Ann", "LOCATION:Office",
	}
	body := journal(append([]string{"SUMMARY:Standup", "DESCRIPTION:Notes", "DTSTART;TZID=America/New_York:20261215T090000"}, kept...)...)
	n := f.put(t, "standup.ics", body)

	// A web edit keeps everything.
	cur, err := f.s.Note(f.ctx, f.ann, n.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.UpdateNote(f.ctx, f.ann, n.ID, cur.Version, notes.NotePatch{
		Content: []byte(`{"v":1,"blocks":[{"type":"paragraph","content":[{"type":"text","text":"Edited"}]}]}`),
	}); err != nil {
		t.Fatal(err)
	}
	n, err = f.s.DavNote(f.ctx, f.ann, f.home, "standup.ics")
	if err != nil {
		t.Fatal(err)
	}
	out := unfold(string(renderJournal(n, "https://boardly.example")))
	for _, want := range append(kept, "UID:j1", "SUMMARY:Standup", "DESCRIPTION:Edited", "DTSTART;TZID=America/New_York:20261215T090000",
		"BEGIN:VTIMEZONE", "TZID:America/New_York", "X-BOARDLY-PINNED:FALSE", "SEQUENCE:1") {
		if !strings.Contains(out, want) {
			t.Errorf("render lacks %q:\n%s", want, out)
		}
	}
	if strings.Count(out, "\r\nLOCATION") != 1 {
		t.Errorf("LOCATION written twice:\n%s", out)
	}

	// The rendered calendar parses back to the same note.
	again, err := parseJournal([]byte(out))
	if err != nil {
		t.Fatal(err)
	}
	if again.Title == nil || *again.Title != "Standup" || again.Journal == nil || *again.Journal.TimeZone != "America/New_York" {
		t.Errorf("parsed back: %+v", again)
	}

	// A location from Boardly replaces the stored LOCATION in the output.
	n = f.put(t, "standup.ics", journal(append([]string{"SUMMARY:Standup", "GEO:1;2", "LOCATION:Desk"}, kept[:len(kept)-1]...)...))
	out = unfold(string(renderJournal(n, "https://boardly.example")))
	if !strings.Contains(out, "GEO:1;2") || !strings.Contains(out, "LOCATION:Desk") || strings.Contains(out, "LOCATION:Office") {
		t.Errorf("location:\n%s", out)
	}
}

func TestJournalTaskIDsSurviveReorder(t *testing.T) {
	f := newNoteFixture(t)
	n := f.put(t, "g.ics", journal(`DESCRIPTION:- [ ] milk\n- [ ] bread`))
	items := *n.Content.Blocks[0].Items
	milk, bread := items[0].ID, items[1].ID
	n = f.put(t, "g.ics", journal(`DESCRIPTION:- [x] bread\n- [ ] milk`))
	items = *n.Content.Blocks[0].Items
	if items[0].ID != bread || items[1].ID != milk || !*items[0].Checked {
		t.Errorf("after reorder: %+v, milk %s, bread %s", items, milk, bread)
	}
}
