package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"boardly/internal/notes"
)

// shareCategorySQL shares the owner's category with a user, as an accepted
// invitation would.
func (s *server) shareCategorySQL(t *testing.T, ownerEmail, categoryID, viewerEmail, level string) {
	t.Helper()
	if _, err := s.db.Exec(
		`INSERT INTO shares (id, owner_id, note_category_id, user_id, level, created_at)
		 VALUES (?, ?, ?, ?, ?, '2026-01-01T00:00:00.000Z')`,
		uuid.NewString(), s.userID(t, ownerEmail), categoryID, s.userID(t, viewerEmail), level); err != nil {
		t.Fatal(err)
	}
}

type sharedCategories struct {
	ann, bob                 string
	home, errands, pharmacy  string
	groceries, prescriptions notes.Viewed
	annNote                  func(title, category string) notes.Viewed
}

// newSharedCategories signs in Ann and Bob and gives Ann "Home/Errands/
// Pharmacy" with "Groceries" in "Errands" and "Prescriptions" in "Pharmacy",
// not shared yet.
func newSharedCategories(t *testing.T, s *server) sharedCategories {
	t.Helper()
	c := sharedCategories{ann: s.signIn(t, "ann@example.org"), bob: s.signIn(t, "bob@example.org")}
	c.home = s.noteCategory(t, c.ann, "Home", "")
	c.errands = s.noteCategory(t, c.ann, "Errands", c.home)
	c.pharmacy = s.noteCategory(t, c.ann, "Pharmacy", c.errands)
	c.annNote = func(title, category string) notes.Viewed {
		t.Helper()
		rec := s.req("POST", "/api/notes", `{"title":"`+title+`","categoryId":"`+category+`"}`, withCookie(c.ann))
		if rec.Code != http.StatusCreated {
			t.Fatalf("note %s: %d %s", title, rec.Code, rec.Body)
		}
		return decodeJSONBody[notes.Viewed](t, rec)
	}
	c.groceries = c.annNote("Groceries", c.errands)
	c.prescriptions = c.annNote("Prescriptions", c.pharmacy)
	return c
}

func TestCreateNoteInSharedCategory(t *testing.T) {
	s := newServer(t)
	c := newSharedCategories(t, s)
	body := `{"title":"Hardware","categoryId":"` + c.errands + `","pinned":true}`

	if rec := s.req("POST", "/api/notes", body, withCookie(c.bob)); rec.Code != http.StatusBadRequest || errorCode(t, rec) != "invalid_note" {
		t.Errorf("without access: %d %s", rec.Code, rec.Body)
	}
	s.shareCategorySQL(t, "ann@example.org", c.errands, "bob@example.org", "read")
	if rec := s.req("POST", "/api/notes", body, withCookie(c.bob)); rec.Code != http.StatusBadRequest || errorCode(t, rec) != "invalid_note" {
		t.Errorf("with read: %d %s", rec.Code, rec.Body)
	}
	if n := countNotes(t, s); n != 2 {
		t.Fatalf("notes after refused creates = %d, want 2", n)
	}

	s.shareCategorySQL(t, "ann@example.org", c.pharmacy, "bob@example.org", "edit")
	rec := s.req("POST", "/api/notes", `{"title":"Aspirin","categoryId":"`+c.pharmacy+`","pinned":true}`, withCookie(c.bob))
	v := decodeJSONBody[notes.Viewed](t, rec)
	if rec.Code != http.StatusCreated || v.Owner.ID != s.userID(t, "ann@example.org") || v.Level != notes.LevelEdit ||
		v.CreatedBy == nil || v.CreatedBy.ID != s.userID(t, "bob@example.org") || !v.Pinned ||
		v.CategoryID == nil || *v.CategoryID != c.pharmacy {
		t.Fatalf("with edit: %d %s", rec.Code, rec.Body)
	}
	rec = s.req("GET", "/api/notes/"+v.ID, "", withCookie(c.ann))
	a := decodeJSONBody[notes.Viewed](t, rec)
	if a.Level != notes.LevelOwner || a.Pinned || a.CreatedBy == nil || a.CreatedBy.Slug == "" || !a.Shared {
		t.Errorf("Ann's view: %s", rec.Body)
	}
	if strings.Contains(rec.Body.String(), "bob@example.org") {
		t.Errorf("createdBy contains Bob's address: %s", rec.Body)
	}
	if rec := s.req("POST", "/api/notes", `{"categoryId":"`+c.pharmacy+`","icon":{"type":"image","imageId":"`+uuid.NewString()+`"}}`, withCookie(c.bob)); rec.Code != http.StatusBadRequest {
		t.Errorf("editor image icon = %d %s", rec.Code, rec.Body)
	}
}

func countNotes(t *testing.T, s *server) int {
	t.Helper()
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM notes`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCreatedByLeftOutForOwnNotes(t *testing.T) {
	s := newServer(t)
	c := newSharedCategories(t, s)
	rec := s.req("GET", "/api/notes/"+c.groceries.ID, "", withCookie(c.ann))
	if strings.Contains(rec.Body.String(), "createdBy") {
		t.Errorf("own note has createdBy: %s", rec.Body)
	}
	s.shareCategorySQL(t, "ann@example.org", c.errands, "bob@example.org", "edit")
	rec = s.req("POST", "/api/notes", `{"title":"Hardware","categoryId":"`+c.errands+`"}`, withCookie(c.bob))
	id := decodeJSONBody[notes.Viewed](t, rec).ID
	if _, err := s.db.Exec(`DELETE FROM users WHERE email = 'bob@example.org'`); err != nil {
		t.Fatal(err)
	}
	rec = s.req("GET", "/api/notes/"+id, "", withCookie(c.ann))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "createdBy") {
		t.Errorf("after deleting the creator: %d %s", rec.Code, rec.Body)
	}
}

func TestMoveAndDeleteInSharedCategory(t *testing.T) {
	s := newServer(t)
	c := newSharedCategories(t, s)
	other := s.noteCategory(t, c.ann, "Work", "")
	bobs := s.noteCategory(t, c.bob, "Bob's", "")
	s.shareCategorySQL(t, "ann@example.org", c.errands, "bob@example.org", "edit")
	path := "/api/notes/" + c.groceries.ID
	patch := func(category string) (int, string) {
		t.Helper()
		v := decodeJSONBody[notes.Viewed](t, s.req("GET", path, "", withCookie(c.ann)))
		rec := s.req("PATCH", path, `{"version":`+strconv.Itoa(v.Version)+`,"categoryId":`+category+`}`, withCookie(c.bob))
		return rec.Code, rec.Body.String()
	}

	if code, body := patch(`"` + c.pharmacy + `"`); code != http.StatusOK {
		t.Fatalf("move within: %d %s", code, body)
	}
	if v := decodeJSONBody[notes.Viewed](t, s.req("GET", path, "", withCookie(c.ann))); v.CategoryID == nil || *v.CategoryID != c.pharmacy {
		t.Errorf("Ann's note after the move: %+v", v.CategoryID)
	}
	for name, target := range map[string]string{
		"out of the subtree": `"` + other + `"`,
		"above":              `"` + c.home + `"`,
		"to null":            `null`,
		"own category":       `"` + bobs + `"`,
		"unknown":            `"nope"`,
	} {
		if code, body := patch(target); code != http.StatusBadRequest || !strings.Contains(body, "invalid_note") {
			t.Errorf("move %s: %d %s", name, code, body)
		}
	}

	// Carl has edit on Pharmacy, where Groceries is now, and only read on
	// Errands through Home.
	carl := s.signIn(t, "carl@example.org")
	s.shareCategorySQL(t, "ann@example.org", c.pharmacy, "carl@example.org", "edit")
	s.shareCategorySQL(t, "ann@example.org", c.home, "carl@example.org", "read")
	v := decodeJSONBody[notes.Viewed](t, s.req("GET", path, "", withCookie(c.ann)))
	rec := s.req("PATCH", path, `{"version":`+strconv.Itoa(v.Version)+`,"categoryId":"`+c.errands+`"}`, withCookie(carl))
	if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "invalid_note" {
		t.Errorf("move to a read category: %d %s", rec.Code, rec.Body)
	}

	// Delete with only a note share.
	single := c.annNote("Single", other)
	s.shareNoteSQL(t, "ann@example.org", single.ID, "bob@example.org", "edit")
	if rec := s.req("DELETE", "/api/notes/"+single.ID, "", withCookie(c.bob)); rec.Code != http.StatusNotFound {
		t.Errorf("delete with a note share: %d", rec.Code)
	}
	// Delete through the category.
	if rec := s.req("DELETE", path, "", withCookie(c.bob)); rec.Code != http.StatusNoContent {
		t.Fatalf("delete through the category: %d %s", rec.Code, rec.Body)
	}
	if rec := s.req("GET", path, "", withCookie(c.ann)); rec.Code != http.StatusNotFound {
		t.Errorf("Ann still has the note: %d", rec.Code)
	}
	// Edit on a category further down than the read share.
	if rec := s.req("DELETE", "/api/notes/"+c.prescriptions.ID, "", withCookie(carl)); rec.Code != http.StatusNoContent {
		t.Errorf("Carl with edit on Pharmacy deletes: %d", rec.Code)
	}
}

func TestReadOnSharedCategory(t *testing.T) {
	s := newServer(t)
	c := newSharedCategories(t, s)
	s.shareCategorySQL(t, "ann@example.org", c.errands, "bob@example.org", "read")
	path := "/api/notes/" + c.prescriptions.ID
	if rec := s.req("DELETE", path, "", withCookie(c.bob)); rec.Code != http.StatusNotFound {
		t.Errorf("reader delete: %d", rec.Code)
	}
	if rec := s.req("PATCH", path, `{"version":1,"title":"x"}`, withCookie(c.bob)); rec.Code != http.StatusNotFound {
		t.Errorf("reader title: %d", rec.Code)
	}
	rec := s.req("PATCH", path, `{"version":1,"archived":true}`, withCookie(c.bob))
	if v := decodeJSONBody[notes.Viewed](t, rec); rec.Code != http.StatusOK || !v.Archived {
		t.Errorf("reader archives for himself: %d %s", rec.Code, rec.Body)
	}
	rec = s.req("GET", "/api/notes?include=shared", "", withCookie(c.bob))
	list := decodeJSONBody[[]notes.Viewed](t, rec)
	if len(list) != 2 {
		t.Fatalf("Bob's list: %s", rec.Body)
	}
	for _, v := range list {
		if v.CategoryID == nil || v.CategoryTitle != nil {
			t.Errorf("note in a shared category: %+v", v)
		}
	}
}

func TestNoteCategoriesIncludeShared(t *testing.T) {
	s := newServer(t)
	c := newSharedCategories(t, s)
	s.shareCategorySQL(t, "ann@example.org", c.errands, "bob@example.org", "edit")
	s.noteCategory(t, c.bob, "Bob's", "")

	rec := s.req("GET", "/api/note-categories", "", withCookie(c.bob))
	if body := rec.Body.String(); strings.Contains(body, "owner") || strings.Contains(body, "level") || strings.Contains(body, "Errands") {
		t.Errorf("without include: %s", body)
	}

	type listed struct {
		notes.Category
		Owner  notes.Person `json:"owner"`
		Level  notes.Level  `json:"level"`
		Shared *bool        `json:"shared"`
	}
	rec = s.req("GET", "/api/note-categories?include=shared", "", withCookie(c.bob))
	var list []listed
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("with include: %d %s", rec.Code, rec.Body)
	}
	byTitle := map[string]listed{}
	for _, l := range list {
		byTitle[l.Title] = l
	}
	if len(list) != 3 {
		t.Fatalf("with include: %s", rec.Body)
	}
	if b := byTitle["Bob's"]; b.Level != notes.LevelOwner || b.Shared == nil || *b.Shared || b.Owner.ID != s.userID(t, "bob@example.org") {
		t.Errorf("Bob's own: %+v", b)
	}
	if e := byTitle["Errands"]; e.ParentID != nil || e.Level != notes.LevelEdit || e.Owner.ID != s.userID(t, "ann@example.org") || e.Shared != nil {
		t.Errorf("Errands: %+v", e)
	}
	if p := byTitle["Pharmacy"]; p.ParentID == nil || *p.ParentID != c.errands || p.Level != notes.LevelEdit {
		t.Errorf("Pharmacy: %+v", p)
	}
	if strings.Contains(rec.Body.String(), "ann@example.org") {
		t.Errorf("list contains Ann's address")
	}

	rec = s.req("GET", "/api/note-categories?include=shared", "", withCookie(c.ann))
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	for _, l := range list {
		if want := l.ID == c.errands; l.Shared == nil || *l.Shared != want {
			t.Errorf("Ann's %s shared = %v, want %v", l.Title, l.Shared, want)
		}
	}

	// The shared category itself stays fixed, whatever the level.
	if rec := s.req("PATCH", "/api/note-categories/"+c.errands, `{"title":"Mine"}`, withCookie(c.bob)); rec.Code != http.StatusNotFound {
		t.Errorf("PATCH shared category: %d", rec.Code)
	}
	if rec := s.req("DELETE", "/api/note-categories/"+c.errands, "", withCookie(c.bob)); rec.Code != http.StatusNotFound {
		t.Errorf("DELETE shared category: %d", rec.Code)
	}
	if rec := s.req("POST", "/api/note-categories", `{"title":"Sub","parentId":"`+c.errands+`"}`, withCookie(c.bob)); rec.Code != http.StatusCreated {
		t.Errorf("subcategory in shared category with edit: %d", rec.Code)
	}
}

func TestSharedCategoryOwnerOnlySettings(t *testing.T) {
	s := newServer(t)
	c := newSharedCategories(t, s)
	s.shareCategorySQL(t, "ann@example.org", c.errands, "bob@example.org", "edit")

	rec := s.req("PATCH", "/api/me", `{"noteCategoryId":"`+c.errands+`"}`, withCookie(c.bob))
	if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "invalid_category" {
		t.Errorf("default category: %d %s", rec.Code, rec.Body)
	}
	for _, app := range []string{"karakeep", "memos"} {
		body := map[string]any{"name": "x", "app": app, "rootCategoryId": c.errands}
		if app == "karakeep" {
			body["rootId"] = s.create(t, c.bob, map[string]any{"kind": "folder", "title": "Reading"}).ID
		}
		rec := s.req("POST", "/api/app-tokens", mustJSON(body), withCookie(c.bob))
		if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "invalid_root_category" {
			t.Errorf("%s token root: %d %s", app, rec.Code, rec.Body)
		}
	}
}

func TestCategorySharesAPI(t *testing.T) {
	s := newServer(t)
	c := newSharedCategories(t, s)
	path := "/api/shares/category/" + c.errands
	g := s.createGroup(t, c.ann, "Family")

	rec := s.req("POST", path, `{"groupId":"`+g.ID+`","level":"edit"}`, withCookie(c.ann))
	if rec.Code != http.StatusCreated {
		t.Fatalf("share with a group: %d %s", rec.Code, rec.Body)
	}
	shareID := decodeJSONBody[map[string]any](t, rec)["id"].(string)
	if rec := s.req("GET", path, "", withCookie(c.ann)); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Family") {
		t.Errorf("list: %d %s", rec.Code, rec.Body)
	}
	if rec := s.req("PATCH", path+"/"+shareID, `{"level":"read"}`, withCookie(c.ann)); rec.Code != http.StatusOK {
		t.Errorf("set level: %d %s", rec.Code, rec.Body)
	}

	// Bob, even with edit on the category, can't manage its shares.
	s.shareCategorySQL(t, "ann@example.org", c.errands, "bob@example.org", "edit")
	wantError(t, s.req("GET", path, "", withCookie(c.bob)), http.StatusNotFound, "not_found")
	wantError(t, s.req("POST", path, `{"groupId":"`+g.ID+`","level":"read"}`, withCookie(c.bob)), http.StatusNotFound, "not_found")
	wantError(t, s.req("PATCH", path+"/"+shareID, `{"level":"edit"}`, withCookie(c.bob)), http.StatusNotFound, "not_found")
	wantError(t, s.req("DELETE", path+"/"+shareID, "", withCookie(c.bob)), http.StatusNotFound, "not_found")
	wantError(t, s.req("POST", path+"/invitations", `{"email":"eve@example.org","level":"read","locale":"en"}`, withCookie(c.bob)), http.StatusNotFound, "not_found")

	rec = s.req("POST", path+"/invitations", `{"email":"carl@example.org","level":"edit","locale":"en"}`, withCookie(c.ann))
	if rec.Code != http.StatusCreated {
		t.Fatalf("invite: %d %s", rec.Code, rec.Body)
	}
	invitationID := decodeJSONBody[map[string]any](t, rec)["id"].(string)
	if rec := s.req("GET", path, "", withCookie(c.ann)); !strings.Contains(rec.Body.String(), "carl@example.org") {
		t.Errorf("invitation not listed: %s", rec.Body)
	}
	if rec := s.req("DELETE", path+"/invitations/"+invitationID, "", withCookie(c.ann)); rec.Code != http.StatusNoContent {
		t.Errorf("revoke: %d %s", rec.Code, rec.Body)
	}
	if rec := s.req("DELETE", path+"/"+shareID, "", withCookie(c.ann)); rec.Code != http.StatusNoContent {
		t.Errorf("remove: %d %s", rec.Code, rec.Body)
	}
}

func TestCategoryInvitationAccepted(t *testing.T) {
	s := newServer(t)
	c := newSharedCategories(t, s)
	rec := s.req("POST", "/api/shares/category/"+c.errands+"/invitations", `{"email":"bob@example.org","level":"read","locale":"en"}`, withCookie(c.ann))
	if rec.Code != http.StatusCreated {
		t.Fatalf("invite: %d %s", rec.Code, rec.Body)
	}
	id := decodeJSONBody[map[string]any](t, rec)["id"].(string)
	rec = s.req("GET", "/api/invitations", "", withCookie(c.bob))
	if !strings.Contains(rec.Body.String(), `"type":"category"`) || !strings.Contains(rec.Body.String(), `"title":"Errands"`) {
		t.Errorf("open invitations: %s", rec.Body)
	}
	rec = s.req("POST", "/api/invitations/accept", `{"invitationId":"`+id+`"}`, withCookie(c.bob))
	if got := decodeJSONBody[map[string]any](t, rec); rec.Code != http.StatusOK || got["type"] != "category" || got["categoryId"] != c.errands {
		t.Fatalf("accept: %d %s", rec.Code, rec.Body)
	}
	if rec := s.req("GET", "/api/notes/"+c.prescriptions.ID, "", withCookie(c.bob)); rec.Code != http.StatusOK {
		t.Errorf("note after accepting: %d", rec.Code)
	}
}

func TestSharedWithMeCategories(t *testing.T) {
	s := newServer(t)
	c := newSharedCategories(t, s)
	s.shareCategorySQL(t, "ann@example.org", c.errands, "bob@example.org", "read")
	s.shareCategorySQL(t, "ann@example.org", c.pharmacy, "bob@example.org", "read")
	s.shareNoteSQL(t, "ann@example.org", c.groceries.ID, "bob@example.org", "read")

	type listed struct {
		Categories []shareListed `json:"categories"`
		Notes      []shareListed `json:"notes"`
	}
	get := func() listed {
		t.Helper()
		rec := s.req("GET", "/api/shared-with-me", "", withCookie(c.bob))
		var l listed
		if err := json.Unmarshal(rec.Body.Bytes(), &l); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("shared with me: %d %s", rec.Code, rec.Body)
		}
		return l
	}
	l := get()
	if len(l.Categories) != 1 || l.Categories[0].ID != c.errands || l.Categories[0].Level != "read" || len(l.Notes) != 0 {
		t.Errorf("same levels: %+v", l)
	}

	if _, err := s.db.Exec(`UPDATE shares SET level = 'edit' WHERE note_category_id = ? OR note_id = ?`, c.pharmacy, c.groceries.ID); err != nil {
		t.Fatal(err)
	}
	l = get()
	if len(l.Categories) != 2 || len(l.Notes) != 1 {
		t.Errorf("higher levels below: %+v", l)
	}

	if _, err := s.db.Exec(`UPDATE users SET delete_after = '2026-01-01T00:00:00.000Z' WHERE email = 'ann@example.org'`); err != nil {
		t.Fatal(err)
	}
	if l := get(); len(l.Categories) != 0 || len(l.Notes) != 0 {
		t.Errorf("owner scheduled for deletion: %+v", l)
	}
	if rec := s.req("GET", "/api/note-categories?include=shared", "", withCookie(c.bob)); strings.Contains(rec.Body.String(), "Errands") {
		t.Errorf("side panel while the owner is scheduled for deletion: %s", rec.Body)
	}
}

type shareListed struct {
	ID    string `json:"id"`
	Level string `json:"level"`
}

// The owner's notes list mustn't fail on notes outside any category once one
// of their categories is shared: NULL IN (...) is NULL, not false.
func TestOwnerListsUncategorizedNotesAfterSharingACategory(t *testing.T) {
	s := newServer(t)
	c := newSharedCategories(t, s)
	if rec := s.req("POST", "/api/notes", `{"title":"Loose"}`, withCookie(c.ann)); rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	s.shareCategorySQL(t, "ann@example.org", c.errands, "bob@example.org", "edit")

	rec := s.req("GET", "/api/notes?include=shared", "", withCookie(c.ann))
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
	shared := map[string]bool{}
	for _, n := range decodeJSONBody[[]struct {
		Title  string `json:"title"`
		Shared bool   `json:"shared"`
	}](t, rec) {
		shared[n.Title] = n.Shared
	}
	want := map[string]bool{"Loose": false, "Groceries": true, "Prescriptions": true}
	for title, w := range want {
		if got, ok := shared[title]; !ok || got != w {
			t.Errorf("%s: shared %v (listed %v), want %v", title, got, ok, w)
		}
	}
}
