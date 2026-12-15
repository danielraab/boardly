package httpapi

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"boardly/internal/apptokens"
	"boardly/internal/notes"
)

func vjournal(lines ...string) string {
	return "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Test//EN\r\nBEGIN:VJOURNAL\r\n" +
		strings.Join(lines, "\r\n") + "\r\nEND:VJOURNAL\r\nEND:VCALENDAR\r\n"
}

func (s *server) webNote(t *testing.T, cookie string, body string) notes.Viewed {
	t.Helper()
	rec := s.req("POST", "/api/notes", body, withCookie(cookie))
	if rec.Code != http.StatusCreated {
		t.Fatalf("note: %d %s", rec.Code, rec.Body)
	}
	return decodeJSONBody[notes.Viewed](t, rec)
}

func (s *server) getNote(t *testing.T, cookie, id string) notes.Viewed {
	t.Helper()
	rec := s.req("GET", "/api/notes/"+id, "", withCookie(cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("get note: %d %s", rec.Code, rec.Body)
	}
	return decodeJSONBody[notes.Viewed](t, rec)
}

func (s *server) patchNote(t *testing.T, cookie, id, fields string) {
	t.Helper()
	n := s.getNote(t, cookie, id)
	body := `{"version":` + strconv.Itoa(n.Version)
	if fields != "" {
		body += "," + fields
	}
	rec := s.req("PATCH", "/api/notes/"+id, body+"}", withCookie(cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("patch note: %d %s", rec.Code, rec.Body)
	}
}

// displayNames returns the display names of the home's collections with
// their component set, such as "Home VJOURNAL".
func (c davClient) displayNames(t *testing.T) []string {
	t.Helper()
	body := c.propfind(t, c.home(), "1", `<D:displayname/><C:supported-calendar-component-set/>`)
	re := regexp.MustCompile(`<D:displayname>([^<]*)</D:displayname><C:supported-calendar-component-set><C:comp name="([A-Z]+)"/>`)
	var out []string
	for _, m := range re.FindAllStringSubmatch(body, -1) {
		out = append(out, m[1]+" "+m[2])
	}
	return out
}

func sameList(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

var syncTokenRe = regexp.MustCompile(`<D:sync-token>([^<]*)</D:sync-token>`)

func (c davClient) syncReport(t *testing.T, collection, token string) (string, string) {
	t.Helper()
	rec := c.do("REPORT", collection, `<?xml version="1.0"?><D:sync-collection xmlns:D="DAV:"><D:sync-token>`+token+
		`</D:sync-token><D:sync-level>1</D:sync-level><D:prop><D:getetag/></D:prop></D:sync-collection>`)
	if rec.Code != http.StatusMultiStatus {
		t.Fatalf("sync %s: %d %s", collection, rec.Code, rec.Body)
	}
	m := syncTokenRe.FindStringSubmatch(rec.Body.String())
	if m == nil {
		t.Fatalf("no sync token in %s", rec.Body)
	}
	return rec.Body.String(), m[1]
}

func TestCalDAVNoteTokens(t *testing.T) {
	s := newServer(t)
	ann := s.signIn(t, "ann@example.org")
	home := s.noteCategory(t, ann, "Home", "")

	rec := s.req("POST", "/api/app-tokens", `{"name":"jtx","app":"caldav","noteScope":"category","rootCategoryId":"`+home+`"}`, withCookie(ann))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	tok := decodeJSONBody[createdToken](t, rec)
	if tok.NoteScope != apptokens.NoteScopeCategory || tok.RootCategoryID == nil || *tok.RootCategoryID != home {
		t.Errorf("created = %+v", tok)
	}
	for name, tc := range map[string]struct{ body, code string }{
		"unknown scope":         {`{"name":"x","app":"caldav","noteScope":"some"}`, "invalid_request"},
		"scope for memos":       {`{"name":"x","app":"memos","noteScope":"all"}`, "invalid_request"},
		"category without root": {`{"name":"x","app":"caldav","noteScope":"category"}`, "invalid_root_category"},
		"foreign category":      {`{"name":"x","app":"caldav","noteScope":"category","rootCategoryId":"nope"}`, "invalid_root_category"},
		"root with scope all":   {`{"name":"x","app":"caldav","noteScope":"all","rootCategoryId":"` + home + `"}`, "invalid_root_category"},
	} {
		rec := s.req("POST", "/api/app-tokens", tc.body, withCookie(ann))
		if rec.Code != http.StatusBadRequest || errorCode(t, rec) != tc.code {
			t.Errorf("%s: %d %s, want 400 %s", name, rec.Code, rec.Body, tc.code)
		}
	}

	// Edit: all notes, then none.
	rec = s.req("PATCH", "/api/app-tokens/"+tok.ID, `{"noteScope":"all","rootCategoryId":null}`, withCookie(ann))
	if got := decodeJSONBody[apptokens.Token](t, rec); rec.Code != http.StatusOK || got.NoteScope != apptokens.NoteScopeAll || got.RootCategoryID != nil {
		t.Errorf("edit to all: %d %s", rec.Code, rec.Body)
	}
	rec = s.req("PATCH", "/api/app-tokens/"+tok.ID, `{"noteScope":"none"}`, withCookie(ann))
	if got := decodeJSONBody[apptokens.Token](t, rec); rec.Code != http.StatusOK || got.NoteScope != apptokens.NoteScopeNone {
		t.Errorf("edit to none: %d %s", rec.Code, rec.Body)
	}
	rec = s.req("PATCH", "/api/app-tokens/"+tok.ID, `{"noteScope":"category","rootCategoryId":"`+home+`"}`, withCookie(ann))
	if got := decodeJSONBody[apptokens.Token](t, rec); rec.Code != http.StatusOK || got.NoteScope != apptokens.NoteScopeCategory {
		t.Errorf("edit to category: %d %s", rec.Code, rec.Body)
	}
	rec = s.req("PATCH", "/api/app-tokens/"+tok.ID, `{"noteScope":""}`, withCookie(ann))
	if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "invalid_request" {
		t.Errorf("empty scope: %d %s", rec.Code, rec.Body)
	}

	// Root category deleted.
	if rec := s.req("DELETE", "/api/note-categories/"+home, "", withCookie(ann)); rec.Code != http.StatusNoContent {
		t.Fatalf("delete Home: %d %s", rec.Code, rec.Body)
	}
	for _, got := range decodeJSONBody[[]apptokens.Token](t, s.req("GET", "/api/app-tokens", "", withCookie(ann))) {
		if got.ID == tok.ID && (got.RootCategoryID != nil || got.Status != apptokens.StatusRevoked) {
			t.Errorf("token with a deleted root category: %+v", got)
		}
	}
}

func TestCalDAVNoteCollections(t *testing.T) {
	s := newServer(t)
	ann := s.signIn(t, "ann@example.org")
	s.todoProject(t, ann, "Chores", "")
	home := s.noteCategory(t, ann, "Home", "")
	garden := s.noteCategory(t, ann, "Garden", home)
	work := s.noteCategory(t, ann, "Work", "")
	if rec := s.req("PATCH", "/api/note-categories/"+home, `{"color":"green"}`, withCookie(ann)); rec.Code != http.StatusOK {
		t.Fatalf("colour: %d %s", rec.Code, rec.Body)
	}

	none := s.caldavToken(t, ann, nil)
	if got := none.displayNames(t); !sameList(got, []string{"Chores VTODO"}) {
		t.Errorf("no note scope: %v", got)
	}
	all := s.caldavToken(t, ann, map[string]any{"noteScope": "all"})
	if got := all.displayNames(t); !sameList(got, []string{"Chores VTODO", "Home VJOURNAL", "Home / Garden VJOURNAL", "Work VJOURNAL", "Notes VJOURNAL"}) {
		t.Errorf("all notes: %v", got)
	}
	body := all.propfind(t, all.collection(home), "0", `<ICAL:calendar-color/><ICAL:calendar-order/><D:current-user-privilege-set/>`)
	if !strings.Contains(body, "#22C55E") || !strings.Contains(body, "<ICAL:calendar-order>1</ICAL:calendar-order>") || !strings.Contains(body, "<D:bind/>") {
		t.Errorf("Home's properties: %s", body)
	}
	rooted := s.caldavToken(t, ann, map[string]any{"noteScope": "category", "rootCategoryId": home})
	if got := rooted.displayNames(t); !sameList(got, []string{"Chores VTODO", "Home VJOURNAL", "Home / Garden VJOURNAL"}) {
		t.Errorf("root category: %v", got)
	}
	wantStatus(t, "category outside the root", rooted.do("PROPFIND", rooted.collection(work), "", header("Depth", "0")), http.StatusNotFound)
	wantStatus(t, "Notes outside the root", rooted.do("PROPFIND", rooted.collection("notes"), "", header("Depth", "0")), http.StatusNotFound)
	_ = garden
}

func TestCalDAVSharedNoteCollections(t *testing.T) {
	s := newServer(t)
	c := newSharedCategories(t, s)
	carl := s.signIn(t, "carl@example.org")
	s.shareCategorySQL(t, "ann@example.org", c.errands, "bob@example.org", "edit")
	single := c.annNote("Single", c.home)
	s.shareNoteSQL(t, "ann@example.org", single.ID, "bob@example.org", "edit")
	s.shareNoteSQL(t, "ann@example.org", c.groceries.ID, "bob@example.org", "read")
	carlNote := s.webNote(t, carl, `{"title":"Carl's"}`)
	s.shareNoteSQL(t, "carl@example.org", carlNote.ID, "bob@example.org", "read")

	off := s.caldavToken(t, c.bob, map[string]any{"noteScope": "all"})
	if got := off.displayNames(t); !sameList(got, []string{"Notes VJOURNAL"}) {
		t.Errorf("shared items off: %v", got)
	}
	bob := s.caldavToken(t, c.bob, map[string]any{"noteScope": "all", "includeShared": true})
	annSlug := decodeJSONBody[map[string]any](t, s.req("GET", "/api/me", "", withCookie(c.ann)))["slug"].(string)
	if got := bob.displayNames(t); !sameList(got, []string{"Errands (" + annSlug + ") VJOURNAL", "Errands / Pharmacy (" + annSlug + ") VJOURNAL", "Notes VJOURNAL", "Shared notes VJOURNAL"}) {
		t.Errorf("shared items on: %v", got)
	}
	// Single shared notes, but not one in a category Bob sees.
	body := bob.propfind(t, bob.collection("shared-notes"), "1", `<D:getetag/>`)
	if !strings.Contains(body, single.ID+".ics") || !strings.Contains(body, carlNote.ID+".ics") || strings.Contains(body, c.groceries.ID) {
		t.Errorf("Shared notes: %s", body)
	}
	body = bob.propfind(t, bob.collection("shared-notes"), "0", `<D:current-user-privilege-set/>`)
	if !strings.Contains(body, "<D:write-content/>") || strings.Contains(body, "<D:bind/>") {
		t.Errorf("Shared notes privileges: %s", body)
	}
	body = bob.propfind(t, bob.collection(c.errands), "1", `<D:getetag/>`)
	if !strings.Contains(body, c.groceries.ID+".ics") {
		t.Errorf("Errands (Ann): %s", body)
	}
	// A single note shared at read: read-only, its own privileges.
	body = bob.propfind(t, bob.collection("shared-notes")+carlNote.ID+".ics", "0", `<D:current-user-privilege-set/>`)
	if strings.Contains(body, "write") {
		t.Errorf("Carl's note privileges: %s", body)
	}
	wantStatus(t, "PUT to a read note", bob.put(bob.collection("shared-notes")+carlNote.ID+".ics",
		vjournal("UID:"+carlNote.ID, "SUMMARY:Mine now")), http.StatusForbidden, "need-privileges")
	wantStatus(t, "new note in Shared notes", bob.put(bob.collection("shared-notes")+"new.ics",
		vjournal("UID:new", "SUMMARY:New")), http.StatusForbidden, "need-privileges", "<D:bind/>")
	// Edit share of a single note: the title changes.
	wantStatus(t, "edit single note", bob.put(bob.collection("shared-notes")+single.ID+".ics",
		vjournal("UID:"+single.ID, "SUMMARY:Single edited")), http.StatusNoContent)
	if got := s.getNote(t, c.ann, single.ID); got.Title == nil || *got.Title != "Single edited" {
		t.Errorf("single note after Bob's edit: %v", got.Title)
	}
	// Moving or deleting out of Shared notes needs the category.
	wantStatus(t, "move out of Shared notes", bob.do("MOVE", bob.collection("shared-notes")+single.ID+".ics", "",
		header("Destination", bob.collection("notes")+"x.ics")), http.StatusForbidden, "need-privileges")
	wantStatus(t, "delete in Shared notes", bob.do("DELETE", bob.collection("shared-notes")+single.ID+".ics", ""),
		http.StatusForbidden, "need-privileges")
	s.getNote(t, c.ann, single.ID)

	// Bob adds a note to Errands (Ann): Ann's, created by Bob.
	wantStatus(t, "Bob adds Hardware", bob.put(bob.collection(c.errands)+"hw.ics", vjournal("UID:hw", "SUMMARY:Hardware", "X-BOARDLY-PINNED:TRUE")),
		http.StatusCreated)
	var hw notes.Viewed
	for _, n := range decodeJSONBody[[]notes.Viewed](t, s.req("GET", "/api/notes", "", withCookie(c.ann))) {
		if n.Title != nil && *n.Title == "Hardware" {
			hw = n
		}
	}
	if hw.ID == "" || hw.CategoryID == nil || *hw.CategoryID != c.errands || hw.CreatedBy == nil || hw.CreatedBy.ID != s.userID(t, "bob@example.org") || hw.Pinned {
		t.Errorf("Hardware for Ann: %+v", hw)
	}
	if got := s.getNote(t, c.bob, hw.ID); !got.Pinned {
		t.Errorf("Hardware isn't pinned for Bob")
	}

	// Read share: read-only.
	s.shareCategorySQL(t, "ann@example.org", c.home, "carl@example.org", "read")
	carlDav := s.caldavToken(t, carl, map[string]any{"noteScope": "all", "includeShared": true})
	body = carlDav.propfind(t, carlDav.collection(c.home), "0", `<D:current-user-privilege-set/>`)
	if strings.Contains(body, "write") || strings.Contains(body, "bind") {
		t.Errorf("read share privileges: %s", body)
	}
	wantStatus(t, "PUT into a read share", carlDav.put(carlDav.collection(c.home)+"x.ics", vjournal("UID:x", "SUMMARY:X")),
		http.StatusForbidden, "need-privileges")
}

func TestCalDAVSharedNotesNames(t *testing.T) {
	s := newServer(t)
	ann := s.signIn(t, "ann@example.org")
	carl := s.signIn(t, "carl@example.org")
	bob := s.signIn(t, "bob@example.org")
	annDav := s.caldavToken(t, ann, map[string]any{"noteScope": "all"})
	carlDav := s.caldavToken(t, carl, map[string]any{"noteScope": "all"})
	wantStatus(t, "Ann's standup", annDav.put(annDav.collection("notes")+"standup.ics", vjournal("UID:s1", "SUMMARY:Ann")), http.StatusCreated)
	wantStatus(t, "Carl's standup", carlDav.put(carlDav.collection("notes")+"standup.ics", vjournal("UID:s1", "SUMMARY:Carl")), http.StatusCreated)
	var ids []string
	for _, owner := range []string{ann, carl} {
		for _, n := range decodeJSONBody[[]notes.Viewed](t, s.req("GET", "/api/notes", "", withCookie(owner))) {
			ids = append(ids, n.ID)
		}
	}
	s.shareNoteSQL(t, "ann@example.org", ids[0], "bob@example.org", "read")
	s.shareNoteSQL(t, "carl@example.org", ids[1], "bob@example.org", "read")
	bobDav := s.caldavToken(t, bob, map[string]any{"noteScope": "all", "includeShared": true})
	body := bobDav.propfind(t, bobDav.collection("shared-notes"), "1", `<D:getetag/>`)
	if !strings.Contains(body, ids[0]+".ics") || !strings.Contains(body, ids[1]+".ics") || strings.Contains(body, "standup") {
		t.Errorf("Shared notes: %s", body)
	}
}

func TestCalDAVNoteMapping(t *testing.T) {
	s := newServer(t)
	ann := s.signIn(t, "ann@example.org")
	home := s.noteCategory(t, ann, "Home", "")
	c := s.caldavToken(t, ann, map[string]any{"noteScope": "all"})

	// A note from the web: UID and name are its ID, colour, location.
	trip := s.webNote(t, ann, `{"title":"Trip","color":"teal","categoryId":"`+home+`","content":{"v":1,"blocks":[
		{"type":"paragraph","content":[{"type":"text","text":"Vienna"}]},
		{"type":"location","lat":48.208176,"lng":16.373819,"label":"Stephansplatz"}]}}`)
	data, tag := c.get(t, c.collection(home)+trip.ID+".ics")
	for _, want := range []string{"BEGIN:VJOURNAL", "UID:" + trip.ID, "SUMMARY:Trip", "DESCRIPTION:Vienna", "COLOR:teal",
		"X-BOARDLY-PINNED:FALSE", "GEO:48.208176;16.373819", "LOCATION:Stephansplatz"} {
		if !strings.Contains(data, want) {
			t.Errorf("Trip lacks %q:\n%s", want, data)
		}
	}
	if strings.Contains(data, "geo:") || strings.Contains(data, "DTSTART") {
		t.Errorf("Trip has the location in its text or a journal start:\n%s", data)
	}
	// Location set in a client, without a label, and colour from a hex value.
	wantStatus(t, "location from a client", c.put(c.collection(home)+trip.ID+".ics",
		vjournal("UID:"+trip.ID, "SUMMARY:Trip", "DESCRIPTION:Vienna", "GEO:48.2;16.37", "COLOR:#ff0000"), header("If-Match", tag)),
		http.StatusNoContent)
	got := s.getNote(t, ann, trip.ID)
	last := got.Content.Blocks[len(got.Content.Blocks)-1]
	if last.Type != notes.BlockLocation || *last.Lat != 48.2 || *last.Lng != 16.37 || last.Label != nil || got.Color == nil || *got.Color != "red" {
		t.Errorf("Trip after the client's location: %+v, colour %v", last, got.Color)
	}
	wantStatus(t, "location removed", c.put(c.collection(home)+trip.ID+".ics",
		vjournal("UID:"+trip.ID, "SUMMARY:Trip", "DESCRIPTION:Vienna", "COLOR:not-a-colour")), http.StatusNoContent)
	got = s.getNote(t, ann, trip.ID)
	if len(got.Content.Blocks) != 1 || got.Color == nil || *got.Color != "red" {
		t.Errorf("Trip without location: %+v, colour %v", got.Content.Blocks, got.Color)
	}
	wantStatus(t, "GEO out of range", c.put(c.collection(home)+trip.ID+".ics",
		vjournal("UID:"+trip.ID, "SUMMARY:Trip", "GEO:91;0")), http.StatusForbidden, "valid-calendar-object-resource")

	// Untitled note, and a title that is too long.
	wantStatus(t, "untitled", c.put(c.collection("notes")+"plumber.ics", vjournal("UID:plumber", "DESCRIPTION:call the plumber")), http.StatusCreated)
	data, _ = c.get(t, c.collection("notes")+"plumber.ics")
	if strings.Contains(data, "SUMMARY") || !strings.Contains(data, "DESCRIPTION:call the plumber") {
		t.Errorf("untitled note:\n%s", data)
	}
	wantStatus(t, "title too long", c.put(c.collection("notes")+"long.ics", vjournal("UID:long", "SUMMARY:"+strings.Repeat("x", 201))),
		http.StatusForbidden, "valid-calendar-object-resource")
	wantStatus(t, "todo in a note collection", c.put(c.collection("notes")+"todo.ics", vtodo("UID:todo", "SUMMARY:Todo")),
		http.StatusForbidden, "supported-calendar-component")

	// Task list from jtx Board: IDs kept.
	groceries := s.webNote(t, ann, `{"title":"Groceries","content":{"v":1,"blocks":[{"type":"list","style":"task","items":[
		{"content":[{"type":"text","text":"milk"}]}]}]}}`)
	milkID := s.getNote(t, ann, groceries.ID).Content.Blocks[0]
	wantStatus(t, "task list", c.put(c.collection("notes")+groceries.ID+".ics",
		vjournal("UID:"+groceries.ID, "SUMMARY:Groceries", `DESCRIPTION:- [ ] milk\n- [x] bread`)), http.StatusNoContent)
	got = s.getNote(t, ann, groceries.ID)
	items := *got.Content.Blocks[0].Items
	if len(items) != 2 || items[0].ID != (*milkID.Items)[0].ID || items[1].Checked == nil || !*items[1].Checked {
		t.Errorf("task list after jtx: %+v", items)
	}

	// Pinned in a client: no new version.
	version := got.Version
	data, _ = c.get(t, c.collection("notes")+groceries.ID+".ics")
	data = strings.Replace(data, "X-BOARDLY-PINNED:FALSE", "X-BOARDLY-PINNED:TRUE", 1)
	wantStatus(t, "pinned", c.put(c.collection("notes")+groceries.ID+".ics", data), http.StatusNoContent)
	if got := s.getNote(t, ann, groceries.ID); !got.Pinned || got.Version != version {
		t.Errorf("pinned: %v, version %d, want %d", got.Pinned, got.Version, version)
	}

	// Journal start and kept properties survive a web edit.
	wantStatus(t, "journal", c.put(c.collection("notes")+"standup.ics", vjournal("UID:abc", "SUMMARY:Standup",
		"DTSTART;VALUE=DATE:20261215", "CATEGORIES:meeting,work", "STATUS:FINAL", "ATTACH;FMTTYPE=text/plain;ENCODING=BASE64;VALUE=BINARY:aGk=",
		"RELATED-TO:other", "X-JTX-THING:1")), http.StatusCreated)
	var standup notes.Viewed
	for _, n := range decodeJSONBody[[]notes.Viewed](t, s.req("GET", "/api/notes", "", withCookie(ann))) {
		if n.Title != nil && *n.Title == "Standup" {
			standup = n
		}
	}
	if len(standup.Attachments) != 0 {
		t.Errorf("ATTACH added attachments: %+v", standup.Attachments)
	}
	if standup.ID == "abc" {
		t.Errorf("the client's UID became the note's ID")
	}
	s.patchNote(t, ann, standup.ID, `"title":"Standup!","pinned":true`)
	data, _ = c.get(t, c.collection("notes")+"standup.ics")
	for _, want := range []string{"UID:abc", "SUMMARY:Standup!", "DTSTART;VALUE=DATE:20261215", "CATEGORIES:meeting,work", "STATUS:FINAL",
		"ATTACH;FMTTYPE=text/plain;ENCODING=BASE64;VALUE=BINARY:aGk=", "RELATED-TO:other", "X-JTX-THING:1", "X-BOARDLY-PINNED:TRUE"} {
		if !strings.Contains(data, want) {
			t.Errorf("Standup after a web edit lacks %q:\n%s", want, data)
		}
	}

	// A journal at a zoned time gets its VTIMEZONE.
	wantStatus(t, "zoned journal", c.put(c.collection("notes")+"zoned.ics", vjournal("UID:zoned", "SUMMARY:Zoned",
		"DTSTART;TZID=Europe/Vienna:20261215T093000")), http.StatusCreated)
	data, _ = c.get(t, c.collection("notes")+"zoned.ics")
	if !strings.Contains(data, "DTSTART;TZID=Europe/Vienna:20261215T093000") || !strings.Contains(data, "BEGIN:VTIMEZONE") {
		t.Errorf("zoned journal:\n%s", data)
	}
}

func TestCalDAVNoteAttachmentLink(t *testing.T) {
	s := newServer(t)
	ann := s.signIn(t, "ann@example.org")
	c := s.caldavToken(t, ann, map[string]any{"noteScope": "all"})
	att := s.mustUploadAttachment(t, ann, "map.pdf", testPDF)
	trip := s.webNote(t, ann, `{"title":"Trip","content":{"v":1,"blocks":[
		{"type":"paragraph","content":[{"type":"text","text":"Route"}]},{"type":"attachment","id":"`+att.ID+`"}]}}`)
	data, tag := c.get(t, c.collection("notes")+trip.ID+".ics")
	want := "](" + testOrigin + "/api/attachments/" + att.ID + "/map.pdf)"
	if !strings.Contains(data, want) {
		t.Fatalf("Trip lacks %q:\n%s", want, data)
	}
	wantStatus(t, "send it back", c.put(c.collection("notes")+trip.ID+".ics", data, header("If-Match", tag)), http.StatusNoContent)
	got := s.getNote(t, ann, trip.ID)
	if len(got.Content.Blocks) != 2 || got.Content.Blocks[1].Type != notes.BlockAttachment || got.Content.Blocks[1].ID != att.ID {
		t.Errorf("Trip after the round trip: %+v", got.Content.Blocks)
	}
}

func TestCalDAVNoteWrites(t *testing.T) {
	s := newServer(t)
	ann := s.signIn(t, "ann@example.org")
	home := s.noteCategory(t, ann, "Home", "")
	errands := s.noteCategory(t, ann, "Errands", "")
	c := s.caldavToken(t, ann, map[string]any{"noteScope": "all"})

	wantStatus(t, "new note", c.put(c.collection(errands)+"g.ics", vjournal("UID:g", "SUMMARY:Groceries")), http.StatusCreated)
	_, tag := c.get(t, c.collection(errands)+"g.ics")
	var id string
	for _, n := range decodeJSONBody[[]notes.Viewed](t, s.req("GET", "/api/notes", "", withCookie(ann))) {
		id = n.ID
	}
	s.patchNote(t, ann, id, `"title":"Ann's edit"`)
	wantStatus(t, "stale edit", c.put(c.collection(errands)+"g.ics", vjournal("UID:g", "SUMMARY:Old"), header("If-Match", tag)),
		http.StatusPreconditionFailed)
	if got := s.getNote(t, ann, id); *got.Title != "Ann's edit" {
		t.Errorf("title after the stale edit: %s", *got.Title)
	}
	wantStatus(t, "If-None-Match on an existing note", c.put(c.collection(errands)+"g.ics", vjournal("UID:g", "SUMMARY:New"),
		header("If-None-Match", "*")), http.StatusPreconditionFailed)

	// A web note's UID and name are its ID.
	web := s.webNote(t, ann, `{"title":"Web"}`)
	if _, tag := c.get(t, c.collection("notes")+web.ID+".ics"); tag == "" {
		t.Errorf("web note has no ETag")
	}

	// Move in jtx Board, and out of a category.
	wantStatus(t, "MOVE", c.do("MOVE", c.collection(errands)+"g.ics", "", header("Destination", c.collection(home)+"g2.ics")), http.StatusCreated)
	if got := s.getNote(t, ann, id); got.CategoryID == nil || *got.CategoryID != home {
		t.Errorf("after MOVE: category %v", got.CategoryID)
	}
	c.get(t, c.collection(home)+"g2.ics")
	wantStatus(t, "PUT of a known UID", c.put(c.collection("notes")+"g3.ics", vjournal("UID:g", "SUMMARY:Groceries")), http.StatusCreated)
	if got := s.getNote(t, ann, id); got.CategoryID != nil || *got.Title != "Groceries" {
		t.Errorf("after PUT into Notes: %+v", got)
	}
	wantStatus(t, "gone from Home", c.do("GET", c.collection(home)+"g2.ics", ""), http.StatusNotFound)

	// UID of an archived note.
	old := s.webNote(t, ann, `{"title":"Old ideas"}`)
	s.patchNote(t, ann, old.ID, `"archived":true`)
	wantStatus(t, "archived note's resource", c.do("GET", c.collection("notes")+old.ID+".ics", ""), http.StatusNotFound)
	wantStatus(t, "UID of an archived note", c.put(c.collection(home)+"o.ics", vjournal("UID:"+old.ID, "SUMMARY:Mine")),
		http.StatusForbidden, "no-uid-conflict")
	if got := s.getNote(t, ann, old.ID); *got.Title != "Old ideas" {
		t.Errorf("archived note changed: %s", *got.Title)
	}
	s.patchNote(t, ann, old.ID, `"archived":false`)
	c.get(t, c.collection("notes")+old.ID+".ics")

	// Delete.
	wantStatus(t, "DELETE", c.do("DELETE", c.collection("notes")+old.ID+".ics", ""), http.StatusNoContent)
	if rec := s.req("GET", "/api/notes/"+old.ID, "", withCookie(ann)); rec.Code != http.StatusNotFound {
		t.Errorf("deleted note: %d", rec.Code)
	}

	// New collections.
	rec := c.do("MKCALENDAR", c.home()+"diary/", `<?xml version="1.0"?><C:mkcalendar xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav"><D:set><D:prop>
		<D:displayname>Diary</D:displayname><C:supported-calendar-component-set><C:comp name="VJOURNAL"/></C:supported-calendar-component-set></D:prop></D:set></C:mkcalendar>`)
	wantStatus(t, "MKCALENDAR VJOURNAL", rec, http.StatusCreated)
	found := false
	for _, cat := range decodeJSONBody[[]notes.Category](t, s.req("GET", "/api/note-categories", "", withCookie(ann))) {
		if cat.Title == "Diary" && cat.ParentID == nil && rec.Header().Get("Location") == c.collection(cat.ID) {
			found = true
		}
	}
	if !found {
		t.Errorf("no category Diary at %s", rec.Header().Get("Location"))
	}
	none := s.caldavToken(t, ann, nil)
	wantStatus(t, "MKCALENDAR without note scope", none.do("MKCALENDAR", none.home()+"x/", `<?xml version="1.0"?><C:mkcalendar xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav"><D:set><D:prop>
		<C:supported-calendar-component-set><C:comp name="VJOURNAL"/></C:supported-calendar-component-set></D:prop></D:set></C:mkcalendar>`),
		http.StatusForbidden, "need-privileges")
	wantStatus(t, "MKCALENDAR VEVENT", c.do("MKCALENDAR", c.home()+"y/", `<?xml version="1.0"?><C:mkcalendar xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav"><D:set><D:prop>
		<C:supported-calendar-component-set><C:comp name="VEVENT"/></C:supported-calendar-component-set></D:prop></D:set></C:mkcalendar>`),
		http.StatusForbidden, "supported-calendar-component")
}

func TestCalDAVNoteSync(t *testing.T) {
	s := newServer(t)
	c := newSharedCategories(t, s)
	s.shareCategorySQL(t, "ann@example.org", c.errands, "bob@example.org", "edit")
	ann := s.caldavToken(t, c.ann, map[string]any{"noteScope": "all"})
	bob := s.caldavToken(t, c.bob, map[string]any{"noteScope": "all", "includeShared": true})
	old := c.annNote("Old ideas", c.home)

	_, homeToken := ann.syncReport(t, ann.collection(c.home), "")
	_, annErrands := ann.syncReport(t, ann.collection(c.errands), "")
	_, bobErrands := bob.syncReport(t, bob.collection(c.errands), "")

	// Archived on the web.
	s.patchNote(t, c.ann, old.ID, `"archived":true`)
	body, _ := ann.syncReport(t, ann.collection(c.home), homeToken)
	if !strings.Contains(body, old.ID+".ics</D:href><D:status>HTTP/1.1 404") {
		t.Errorf("sync after archiving: %s", body)
	}

	// Pinned by a viewer: only the viewer's sync lists it.
	s.patchNote(t, c.bob, c.groceries.ID, `"pinned":true`)
	body, _ = bob.syncReport(t, bob.collection(c.errands), bobErrands)
	if !strings.Contains(body, c.groceries.ID+".ics") {
		t.Errorf("Bob's sync after his pin: %s", body)
	}
	body, _ = ann.syncReport(t, ann.collection(c.errands), annErrands)
	if strings.Contains(body, c.groceries.ID) {
		t.Errorf("Ann's sync after Bob's pin: %s", body)
	}

	// Archived by the viewer only.
	_, bobErrands = bob.syncReport(t, bob.collection(c.errands), "")
	s.patchNote(t, c.bob, c.groceries.ID, `"archived":true`)
	body, _ = bob.syncReport(t, bob.collection(c.errands), bobErrands)
	if !strings.Contains(body, c.groceries.ID+".ics</D:href><D:status>HTTP/1.1 404") {
		t.Errorf("Bob's sync after his archive: %s", body)
	}
	ann.get(t, ann.collection(c.errands)+c.groceries.ID+".ics")

	// A share change invalidates Bob's tokens of shared collections.
	_, bobErrands = bob.syncReport(t, bob.collection(c.errands), "")
	s.shareCategorySQL(t, "ann@example.org", c.home, "bob@example.org", "read")
	rec := bob.do("REPORT", bob.collection(c.errands), `<?xml version="1.0"?><D:sync-collection xmlns:D="DAV:"><D:sync-token>`+bobErrands+
		`</D:sync-token><D:sync-level>1</D:sync-level><D:prop><D:getetag/></D:prop></D:sync-collection>`)
	wantStatus(t, "sync after a share change", rec, http.StatusForbidden, "valid-sync-token")

	// Category deleted: its notes appear in Notes.
	_, notesToken := ann.syncReport(t, ann.collection("notes"), "")
	inHome := c.annNote("Shelf", c.home)
	_, notesToken = ann.syncReport(t, ann.collection("notes"), notesToken)
	if rec := s.req("DELETE", "/api/note-categories/"+c.home, "", withCookie(c.ann)); rec.Code != http.StatusNoContent {
		t.Fatalf("delete Home: %d %s", rec.Code, rec.Body)
	}
	wantStatus(t, "deleted collection", ann.do("PROPFIND", ann.collection(c.home), "", header("Depth", "0")), http.StatusNotFound)
	body, _ = ann.syncReport(t, ann.collection("notes"), notesToken)
	if !strings.Contains(body, inHome.ID+".ics") {
		t.Errorf("Notes sync after deleting Home: %s", body)
	}
}
