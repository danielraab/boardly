package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"boardly/internal/notes"
)

// shareNoteSQL shares the owner's note with a user, as an accepted
// invitation would.
func (s *server) shareNoteSQL(t *testing.T, ownerEmail, noteID, viewerEmail, level string) {
	t.Helper()
	if _, err := s.db.Exec(
		`INSERT INTO shares (id, owner_id, note_id, user_id, level, created_at)
		 VALUES (?, ?, ?, ?, ?, '2026-01-01T00:00:00.000Z')`,
		uuid.NewString(), s.userID(t, ownerEmail), noteID, s.userID(t, viewerEmail), level); err != nil {
		t.Fatal(err)
	}
}

type sharedNotes struct {
	ann, bob  string
	groceries notes.Viewed
}

// newSharedNotes signs in Ann and Bob and gives Ann the note "Groceries" in
// her category "Errands", not shared yet.
func newSharedNotes(t *testing.T, s *server) sharedNotes {
	t.Helper()
	n := sharedNotes{ann: s.signIn(t, "ann@example.org"), bob: s.signIn(t, "bob@example.org")}
	rec := s.req("POST", "/api/note-categories", `{"title":"Errands"}`, withCookie(n.ann))
	if rec.Code != http.StatusCreated {
		t.Fatalf("category: %d %s", rec.Code, rec.Body)
	}
	cat := decodeJSONBody[notes.Category](t, rec)
	rec = s.req("POST", "/api/notes", `{"title":"Groceries","categoryId":"`+cat.ID+`","text":"milk"}`, withCookie(n.ann))
	if rec.Code != http.StatusCreated {
		t.Fatalf("note: %d %s", rec.Code, rec.Body)
	}
	n.groceries = decodeJSONBody[notes.Viewed](t, rec)
	return n
}

func TestSharedNoteReader(t *testing.T) {
	s := newServer(t)
	n := newSharedNotes(t, s)
	path := "/api/notes/" + n.groceries.ID

	if rec := s.req("GET", path, "", withCookie(n.bob)); rec.Code != http.StatusNotFound {
		t.Fatalf("before sharing: %d", rec.Code)
	}
	s.shareNoteSQL(t, "ann@example.org", n.groceries.ID, "bob@example.org", "read")

	rec := s.req("GET", path, "", withCookie(n.bob))
	v := decodeJSONBody[notes.Viewed](t, rec)
	if rec.Code != http.StatusOK || v.Level != notes.LevelRead || v.Owner.Slug == "" || v.Shared ||
		v.CategoryID != nil || v.CategoryTitle == nil || *v.CategoryTitle != "Errands" {
		t.Fatalf("Bob's view: %d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "ann@example.org") {
		t.Errorf("view contains Ann's address: %s", rec.Body)
	}

	for _, body := range []string{`{"version":1,"title":"Mine"}`, `{"version":1,"content":{"v":1,"blocks":[]}}`, `{"version":1,"categoryId":null}`} {
		if rec := s.req("PATCH", path, body, withCookie(n.bob)); rec.Code != http.StatusNotFound {
			t.Errorf("reader PATCH %s = %d, want 404", body, rec.Code)
		}
	}
	if rec := s.req("DELETE", path, "", withCookie(n.bob)); rec.Code != http.StatusNotFound {
		t.Errorf("reader DELETE = %d, want 404", rec.Code)
	}

	// Own flags, with a version that isn't kept: no conflict, no new version.
	rec = s.req("PATCH", path, `{"version":99,"pinned":true,"archived":true}`, withCookie(n.bob))
	v = decodeJSONBody[notes.Viewed](t, rec)
	if rec.Code != http.StatusOK || !v.Pinned || !v.Archived || v.Version != n.groceries.Version {
		t.Fatalf("reader flags: %d %s", rec.Code, rec.Body)
	}
	if !strings.Contains(rec.Body.String(), `"merge":null`) {
		t.Errorf("flags merge: %s", rec.Body)
	}
	rec = s.req("GET", path, "", withCookie(n.ann))
	if a := decodeJSONBody[notes.Viewed](t, rec); a.Pinned || a.Archived || !a.Shared || a.Level != notes.LevelOwner || a.CategoryID == nil {
		t.Errorf("Ann's view after Bob's flags: %s", rec.Body)
	}
}

func TestSharedNoteEditor(t *testing.T) {
	s := newServer(t)
	n := newSharedNotes(t, s)
	path := "/api/notes/" + n.groceries.ID
	s.shareNoteSQL(t, "ann@example.org", n.groceries.ID, "bob@example.org", "edit")
	version := strconv.Itoa(n.groceries.Version)

	rec := s.req("PATCH", path, `{"version":`+version+`,"title":"Shopping","pinned":true}`, withCookie(n.bob))
	v := decodeJSONBody[notes.Viewed](t, rec)
	if rec.Code != http.StatusOK || v.Title == nil || *v.Title != "Shopping" || !v.Pinned || v.Version != n.groceries.Version+1 {
		t.Fatalf("editor PATCH: %d %s", rec.Code, rec.Body)
	}
	rec = s.req("GET", path, "", withCookie(n.ann))
	if a := decodeJSONBody[notes.Viewed](t, rec); *a.Title != "Shopping" || a.Pinned {
		t.Errorf("Ann's view: %s", rec.Body)
	}

	// Saved from the version before Bob's change: merged.
	rec = s.req("PATCH", path, `{"version":`+version+`,"color":"green"}`, withCookie(n.ann))
	if a := decodeJSONBody[notes.Viewed](t, rec); rec.Code != http.StatusOK || *a.Title != "Shopping" || *a.Color != "green" {
		t.Errorf("Ann's merged save: %d %s", rec.Code, rec.Body)
	}

	if rec := s.req("PATCH", path, `{"version":3,"categoryId":null}`, withCookie(n.bob)); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "invalid_note") {
		t.Errorf("editor categoryId = %d %s", rec.Code, rec.Body)
	}
	if rec := s.req("PATCH", path, `{"version":3,"icon":{"type":"image","imageId":"`+uuid.NewString()+`"}}`, withCookie(n.bob)); rec.Code != http.StatusBadRequest {
		t.Errorf("editor image icon = %d %s", rec.Code, rec.Body)
	}
	if rec := s.req("DELETE", path, "", withCookie(n.bob)); rec.Code != http.StatusNotFound {
		t.Errorf("editor DELETE = %d", rec.Code)
	}
}

func TestNotesListIncludeShared(t *testing.T) {
	s := newServer(t)
	n := newSharedNotes(t, s)
	s.shareNoteSQL(t, "ann@example.org", n.groceries.ID, "bob@example.org", "read")

	rec := s.req("GET", "/api/notes", "", withCookie(n.bob))
	if list := decodeJSONBody[[]notes.Viewed](t, rec); len(list) != 0 {
		t.Errorf("without include: %s", rec.Body)
	}
	rec = s.req("GET", "/api/notes?include=shared", "", withCookie(n.bob))
	list := decodeJSONBody[[]notes.Viewed](t, rec)
	if len(list) != 1 || list[0].ID != n.groceries.ID || list[0].Level != notes.LevelRead {
		t.Errorf("with include: %s", rec.Body)
	}
	rec = s.req("GET", "/api/notes", "", withCookie(n.ann))
	if list := decodeJSONBody[[]notes.Viewed](t, rec); len(list) != 1 || !list[0].Shared {
		t.Errorf("Ann's list: %s", rec.Body)
	}
}

func TestSharedNotePresence(t *testing.T) {
	s := newServer(t)
	n := newSharedNotes(t, s)
	path := "/api/notes/" + n.groceries.ID + "/presence"
	if rec := s.req("POST", path, `{"clientId":"b"}`, withCookie(n.bob)); rec.Code != http.StatusNotFound {
		t.Fatalf("without access: %d", rec.Code)
	}
	s.shareNoteSQL(t, "ann@example.org", n.groceries.ID, "bob@example.org", "read")
	if rec := s.req("POST", path, `{"clientId":"a"}`, withCookie(n.ann)); rec.Code != http.StatusOK {
		t.Fatalf("Ann: %d %s", rec.Code, rec.Body)
	}
	rec := s.req("POST", path, `{"clientId":"a"}`, withCookie(n.bob))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"others":[{"name":`) {
		t.Errorf("Bob with the same client ID: %d %s", rec.Code, rec.Body)
	}
	if rec := s.req("DELETE", path+"/a", "", withCookie(n.bob)); rec.Code != http.StatusNoContent {
		t.Errorf("Bob leaves: %d", rec.Code)
	}
	if rec := s.req("POST", path, `{"clientId":"a"}`, withCookie(n.ann)); !strings.Contains(rec.Body.String(), `"others":[]`) {
		t.Errorf("Ann after Bob left: %s", rec.Body)
	}
}

func TestUploadAttachmentForSharedNote(t *testing.T) {
	s := newServer(t)
	n := newSharedNotes(t, s)
	withNote := func(r *http.Request) {
		q := r.URL.Query()
		q.Set("noteId", n.groceries.ID)
		r.URL.RawQuery = q.Encode()
	}
	if rec := s.uploadAttachment("receipt.pdf", testPDF, withCookie(n.bob), withNote); rec.Code != http.StatusNotFound {
		t.Fatalf("without access: %d", rec.Code)
	}
	s.shareNoteSQL(t, "ann@example.org", n.groceries.ID, "bob@example.org", "read")
	if rec := s.uploadAttachment("receipt.pdf", testPDF, withCookie(n.bob), withNote); rec.Code != http.StatusNotFound {
		t.Fatalf("reader: %d", rec.Code)
	}
	if _, err := s.db.Exec(`UPDATE shares SET level = 'edit'`); err != nil {
		t.Fatal(err)
	}
	rec := s.uploadAttachment("receipt.pdf", testPDF, withCookie(n.bob), withNote)
	if rec.Code != http.StatusCreated {
		t.Fatalf("editor: %d %s", rec.Code, rec.Body)
	}
	id := decodeJSONBody[struct{ ID string }](t, rec).ID

	content := `{"v":1,"blocks":[{"type":"attachment","id":"` + id + `"}]}`
	rec = s.req("PATCH", "/api/notes/"+n.groceries.ID, `{"version":1,"content":`+content+`}`, withCookie(n.bob))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "receipt.pdf") {
		t.Fatalf("Bob adds it to the note: %d %s", rec.Code, rec.Body)
	}
	if rec := s.req("GET", "/api/attachments", "", withCookie(n.ann)); !strings.Contains(rec.Body.String(), id) {
		t.Errorf("Ann's attachments don't list it: %s", rec.Body)
	}
	if rec := s.req("GET", "/api/attachments", "", withCookie(n.bob)); strings.Contains(rec.Body.String(), id) {
		t.Errorf("Bob's attachments list it: %s", rec.Body)
	}
}

func TestNoteSharesAndSharedWithMe(t *testing.T) {
	s := newServer(t)
	n := newSharedNotes(t, s)
	path := "/api/shares/note/" + n.groceries.ID
	if rec := s.req("GET", path, "", withCookie(n.ann)); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"shares":[]`) {
		t.Fatalf("Ann's shares: %d %s", rec.Code, rec.Body)
	}
	if rec := s.req("POST", path+"/invitations", `{"email":"carl@example.org","level":"read","locale":"en"}`, withCookie(n.ann)); rec.Code != http.StatusCreated {
		t.Fatalf("invite: %d %s", rec.Code, rec.Body)
	}
	s.shareNoteSQL(t, "ann@example.org", n.groceries.ID, "bob@example.org", "edit")
	if rec := s.req("GET", path, "", withCookie(n.bob)); rec.Code != http.StatusNotFound {
		t.Errorf("Bob lists the shares: %d", rec.Code)
	}
	if rec := s.req("POST", path+"/invitations", `{"email":"eve@example.org","level":"read","locale":"en"}`, withCookie(n.bob)); rec.Code != http.StatusNotFound {
		t.Errorf("Bob invites: %d", rec.Code)
	}
	rec := s.req("GET", "/api/shared-with-me", "", withCookie(n.bob))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"notes":[{"id":"`+n.groceries.ID+`","title":"Groceries","firstLine":"milk"`) ||
		!strings.Contains(rec.Body.String(), `"level":"edit"`) {
		t.Errorf("shared with me: %d %s", rec.Code, rec.Body)
	}
}
