package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"boardly/internal/notes"
)

// categoryOf returns the parent and title of the category id in the store.
func (s *server) categoryOf(t *testing.T, id string) (parent *string, title string, ok bool) {
	t.Helper()
	err := s.db.QueryRow(`SELECT parent_id, title FROM note_categories WHERE id = ?`, id).Scan(&parent, &title)
	return parent, title, err == nil
}

func TestCreateSubcategoryInSharedCategory(t *testing.T) {
	s := newServer(t)
	c := newSharedCategories(t, s)
	body := `{"title":"Hardware store","parentId":"` + c.errands + `"}`

	wantError(t, s.req("POST", "/api/note-categories", body, withCookie(c.bob)), http.StatusBadRequest, "invalid_parent")
	s.shareCategorySQL(t, "ann@example.org", c.errands, "bob@example.org", "read")
	wantError(t, s.req("POST", "/api/note-categories", body, withCookie(c.bob)), http.StatusBadRequest, "invalid_parent")

	if _, err := s.db.Exec(`UPDATE shares SET level = 'edit' WHERE note_category_id = ?`, c.errands); err != nil {
		t.Fatal(err)
	}
	rec := s.req("POST", "/api/note-categories", body, withCookie(c.bob))
	got := decodeJSONBody[listedCategory](t, rec)
	if rec.Code != http.StatusCreated || got.Owner.ID != s.userID(t, "ann@example.org") || got.Level != notes.LevelEdit ||
		got.ParentID == nil || *got.ParentID != c.errands {
		t.Fatalf("with edit: %d %s", rec.Code, rec.Body)
	}
	var owner string
	if err := s.db.QueryRow(`SELECT user_id FROM note_categories WHERE id = ?`, got.ID).Scan(&owner); err != nil || owner != s.userID(t, "ann@example.org") {
		t.Errorf("owner = %q %v, want Ann", owner, err)
	}
	list := decodeJSONBody[[]notes.Category](t, s.req("GET", "/api/note-categories", "", withCookie(c.ann)))
	found := false
	for _, cat := range list {
		found = found || cat.ID == got.ID
	}
	if !found {
		t.Errorf("Ann's list misses the new category: %+v", list)
	}

	image := `{"title":"Pic","parentId":"` + c.errands + `","icon":{"type":"image","imageId":"` + uuid.NewString() + `"}}`
	wantError(t, s.req("POST", "/api/note-categories", image, withCookie(c.bob)), http.StatusBadRequest, "invalid_category")
	symbol := `{"title":"Sym","parentId":"` + c.errands + `","icon":{"type":"symbol","name":"shopping-cart"}}`
	if rec := s.req("POST", "/api/note-categories", symbol, withCookie(c.bob)); rec.Code != http.StatusCreated {
		t.Errorf("symbol icon: %d %s", rec.Code, rec.Body)
	}
}

func TestChangeCategoryInSharedCategory(t *testing.T) {
	s := newServer(t)
	c := newSharedCategories(t, s)
	work := s.noteCategory(t, c.ann, "Work", "")
	bobs := s.noteCategory(t, c.bob, "Bob's", "")
	drugstore := s.noteCategory(t, c.ann, "Drugstore", c.errands)
	s.shareCategorySQL(t, "ann@example.org", c.errands, "bob@example.org", "edit")
	patch := func(id, body string) *httptest.ResponseRecorder {
		t.Helper()
		return s.req("PATCH", "/api/note-categories/"+id, body, withCookie(c.bob))
	}

	rec := patch(c.pharmacy, `{"title":"Chemist","color":"green"}`)
	if got := decodeJSONBody[listedCategory](t, rec); rec.Code != http.StatusOK || got.Title != "Chemist" || got.Level != notes.LevelEdit {
		t.Fatalf("rename a subcategory: %d %s", rec.Code, rec.Body)
	}
	if _, title, _ := s.categoryOf(t, c.pharmacy); title != "Chemist" {
		t.Errorf("title = %q", title)
	}
	wantError(t, patch(c.errands, `{"title":"Chores"}`), http.StatusNotFound, "not_found")
	wantError(t, patch(c.home, `{"title":"House"}`), http.StatusNotFound, "not_found")
	wantError(t, patch(c.pharmacy, `{"icon":{"type":"image","imageId":"`+uuid.NewString()+`"}}`), http.StatusBadRequest, "invalid_category")

	if rec := patch(c.pharmacy, `{"parentId":"`+drugstore+`"}`); rec.Code != http.StatusOK {
		t.Fatalf("move within: %d %s", rec.Code, rec.Body)
	}
	if parent, _, _ := s.categoryOf(t, c.pharmacy); parent == nil || *parent != drugstore {
		t.Errorf("parent after move = %v", parent)
	}
	for name, target := range map[string]string{"top level": `null`, "out": `"` + work + `"`, "own": `"` + bobs + `"`, "above": `"` + c.home + `"`} {
		wantError(t, patch(c.pharmacy, `{"parentId":`+target+`}`), http.StatusBadRequest, "invalid_parent")
		if parent, _, _ := s.categoryOf(t, c.pharmacy); parent == nil || *parent != drugstore {
			t.Errorf("%s: parent = %v", name, parent)
		}
	}
	wantError(t, patch(drugstore, `{"parentId":"`+c.pharmacy+`"}`), http.StatusBadRequest, "invalid_parent")
}

func TestHigherLevelFurtherDownCantChangeCategory(t *testing.T) {
	s := newServer(t)
	c := newSharedCategories(t, s)
	s.shareCategorySQL(t, "ann@example.org", c.errands, "bob@example.org", "read")
	s.shareCategorySQL(t, "ann@example.org", c.pharmacy, "bob@example.org", "edit")
	wantError(t, s.req("PATCH", "/api/note-categories/"+c.pharmacy, `{"title":"Drugstore"}`, withCookie(c.bob)), http.StatusNotFound, "not_found")
	wantError(t, s.req("DELETE", "/api/note-categories/"+c.pharmacy, "", withCookie(c.bob)), http.StatusNotFound, "not_found")
	if rec := s.req("POST", "/api/note-categories", `{"title":"Aisle","parentId":"`+c.pharmacy+`"}`, withCookie(c.bob)); rec.Code != http.StatusCreated {
		t.Errorf("subcategory with edit further down: %d %s", rec.Code, rec.Body)
	}
}

func TestDeleteCategoryInSharedCategory(t *testing.T) {
	s := newServer(t)
	c := newSharedCategories(t, s)
	s.shareCategorySQL(t, "ann@example.org", c.errands, "bob@example.org", "edit")

	wantError(t, s.req("DELETE", "/api/note-categories/"+c.errands, "", withCookie(c.bob)), http.StatusNotFound, "not_found")
	if rec := s.req("DELETE", "/api/note-categories/"+c.pharmacy, "", withCookie(c.bob)); rec.Code != http.StatusNoContent {
		t.Fatalf("delete with edit on the parent: %d %s", rec.Code, rec.Body)
	}
	if _, _, ok := s.categoryOf(t, c.pharmacy); ok {
		t.Error("Pharmacy still exists")
	}
	v := decodeJSONBody[notes.Viewed](t, s.req("GET", "/api/notes/"+c.prescriptions.ID, "", withCookie(c.ann)))
	if v.CategoryID == nil || *v.CategoryID != c.errands {
		t.Errorf("Prescriptions in %v, want Errands", v.CategoryID)
	}
}

func TestDeleteCategoryInUse(t *testing.T) {
	cases := map[string]func(s *server, c sharedCategories, id string){
		"share": func(s *server, c sharedCategories, id string) {
			s.signIn(t, "carol@example.org")
			s.shareCategorySQL(t, "ann@example.org", id, "carol@example.org", "read")
		},
		"invitation": func(s *server, c sharedCategories, id string) {
			rec := s.req("POST", "/api/shares/category/"+id+"/invitations", `{"email":"carol@example.org","level":"read","locale":"en"}`, withCookie(c.ann))
			if rec.Code != http.StatusCreated {
				t.Fatalf("invite: %d %s", rec.Code, rec.Body)
			}
		},
		"token root": func(s *server, c sharedCategories, id string) {
			folder := s.create(t, c.ann, map[string]any{"kind": "folder", "title": "Reading"})
			rec := s.req("POST", "/api/app-tokens", mustJSON(map[string]any{
				"name": "Phone", "app": "karakeep", "rootId": folder.ID, "rootCategoryId": id,
			}), withCookie(c.ann))
			if rec.Code != http.StatusCreated {
				t.Fatalf("token: %d %s", rec.Code, rec.Body)
			}
		},
	}
	for name, use := range cases {
		t.Run(name, func(t *testing.T) {
			s := newServer(t)
			c := newSharedCategories(t, s)
			s.shareCategorySQL(t, "ann@example.org", c.errands, "bob@example.org", "edit")
			use(s, c, c.pharmacy)
			wantError(t, s.req("DELETE", "/api/note-categories/"+c.pharmacy, "", withCookie(c.bob)), http.StatusConflict, "category_in_use")
			if _, _, ok := s.categoryOf(t, c.pharmacy); !ok {
				t.Fatal("Pharmacy was deleted")
			}
			if rec := s.req("DELETE", "/api/note-categories/"+c.pharmacy, "", withCookie(c.ann)); rec.Code != http.StatusNoContent {
				t.Errorf("owner delete: %d %s", rec.Code, rec.Body)
			}
		})
	}
}

func TestDeleteCategoryWithRevokedTokenRoot(t *testing.T) {
	s := newServer(t)
	c := newSharedCategories(t, s)
	s.shareCategorySQL(t, "ann@example.org", c.errands, "bob@example.org", "edit")
	folder := s.create(t, c.ann, map[string]any{"kind": "folder", "title": "Reading"})
	rec := s.req("POST", "/api/app-tokens", mustJSON(map[string]any{
		"name": "Phone", "app": "karakeep", "rootId": folder.ID, "rootCategoryId": c.pharmacy,
	}), withCookie(c.ann))
	if rec.Code != http.StatusCreated {
		t.Fatalf("token: %d %s", rec.Code, rec.Body)
	}
	if _, err := s.db.Exec(`UPDATE app_tokens SET revoked_at = '2026-01-01T00:00:00.000Z'`); err != nil {
		t.Fatal(err)
	}
	if rec := s.req("DELETE", "/api/note-categories/"+c.pharmacy, "", withCookie(c.bob)); rec.Code != http.StatusNoContent {
		t.Errorf("delete with a revoked token root: %d %s", rec.Code, rec.Body)
	}
}

// TestCategoryCreatedByEditorIsInOwnersExport: a subcategory Bob creates in
// Ann's shared category is in Ann's export and not in Bob's.
func TestCategoryCreatedByEditorIsInOwnersExport(t *testing.T) {
	s := newServer(t)
	c := newSharedCategories(t, s)
	s.shareCategorySQL(t, "ann@example.org", c.errands, "bob@example.org", "edit")
	rec := s.req("POST", "/api/note-categories", `{"title":"Hardware store","parentId":"`+c.errands+`"}`, withCookie(c.bob))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	id := decodeJSONBody[notes.Category](t, rec).ID
	if ann := s.req("GET", "/api/me/export", "", withCookie(c.ann)).Body.String(); !strings.Contains(ann, id) || !strings.Contains(ann, "Hardware store") {
		t.Errorf("Ann's export misses the category: %s", ann)
	}
	if bob := s.req("GET", "/api/me/export", "", withCookie(c.bob)).Body.String(); strings.Contains(bob, id) {
		t.Errorf("Bob's export has Ann's category: %s", bob)
	}
}
