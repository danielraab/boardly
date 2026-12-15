package dataimport

import (
	"encoding/json"
	"strings"
	"testing"

	"boardly/internal/notes"
)

// seedJournal gives Ann the note "Standup" without a category, made in jtx
// Board with UID "abc", a journal start and stored calendar data.
func (f *fixture) seedJournal() {
	f.t.Helper()
	ns := notes.NewStore(f.db)
	c, err := ns.DavCollection(f.ctx, notes.Scope{UserID: f.ann, Mode: notes.ScopeAll}, notes.DavNotesID)
	if err != nil {
		f.t.Fatal(err)
	}
	title := "Standup"
	extra := "BEGIN:VCALENDAR\r\nBEGIN:VJOURNAL\r\nCATEGORIES:meeting\r\nEND:VJOURNAL\r\nEND:VCALENDAR\r\n"
	if _, err := ns.DavPut(f.ctx, f.ann, c, "standup.ics", notes.DavNoteInput{UID: "abc", Title: &title, Extra: &extra,
		Journal: &notes.JournalStart{Date: "2026-12-15"}}, func(string) bool { return true }, func(*notes.DavNote) error { return nil }); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) journalRow(user, where string) (id, uid, name string, extra, date *string) {
	f.t.Helper()
	if err := f.db.QueryRow(`SELECT id, uid, dav_name, ical_extra, journal_date FROM notes WHERE user_id = ? AND title = 'Standup' AND `+where+
		` ORDER BY created_at DESC, rowid DESC LIMIT 1`, user).Scan(&id, &uid, &name, &extra, &date); err != nil {
		f.t.Fatal(err)
	}
	return
}

func TestImportNoteCalendar(t *testing.T) {
	f := newFixture(t)
	f.seedJournal()
	data := f.exportOf(f.ann, false)

	// Into another account: everything kept.
	f.importInto(f.bob, data, Options{Parts: Parts{Notes: true}})
	_, uid, name, extra, date := f.journalRow(f.bob, "1")
	if uid != "abc" || name != "standup.ics" || extra == nil || !strings.Contains(*extra, "CATEGORIES:meeting") || date == nil || *date != "2026-12-15" {
		t.Errorf("Bob's Standup: %s %s %v %v", uid, name, extra, date)
	}

	// Into the same account: the UID is taken, and so is the resource name
	// among the notes without a category; the calendar data is kept.
	f.importInto(f.ann, data, Options{Parts: Parts{Notes: true}})
	if n := f.count(`SELECT COUNT(*) FROM notes WHERE user_id = ? AND uid = 'abc'`, f.ann); n != 1 {
		t.Errorf("%d of Ann's notes with UID abc", n)
	}
	id, uid, name, extra, date := f.journalRow(f.ann, "uid <> 'abc'")
	if uid != id || name != id+".ics" || extra == nil || date == nil {
		t.Errorf("re-imported Standup: id %s uid %s name %s extra %v date %v", id, uid, name, extra, date)
	}
}

func TestImportNoteCalendarRepairs(t *testing.T) {
	f := newFixture(t)
	f.seedJournal()
	var doc map[string]any
	if err := json.Unmarshal(f.exportOf(f.ann, false), &doc); err != nil {
		t.Fatal(err)
	}
	for _, n := range doc["notes"].([]any) {
		n.(map[string]any)["calendar"] = map[string]any{"uid": "", "resourceName": "a/b.ics", "data": "not iCalendar"}
		n.(map[string]any)["journalStart"] = map[string]any{"date": "2026-13-45", "time": nil, "timeZone": nil}
	}
	data, _ := json.Marshal(doc)
	f.importInto(f.bob, data, Options{Parts: Parts{Notes: true}})
	id, uid, name, extra, date := f.journalRow(f.bob, "1")
	if uid != id || name != id+".ics" || extra != nil || date != nil {
		t.Errorf("repaired: id %s uid %s name %s extra %v date %v", id, uid, name, extra, date)
	}
}
