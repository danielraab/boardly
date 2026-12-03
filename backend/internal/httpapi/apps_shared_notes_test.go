package httpapi

import (
	"net/http"
	"testing"

	"boardly/internal/memos"
	"boardly/internal/notes"
)

func TestMemosSharedNotes(t *testing.T) {
	s := newServer(t)
	n := newSharedNotes(t, s)
	s.shareNoteSQL(t, "ann@example.org", n.groceries.ID, "bob@example.org", "read")
	c := s.memosToken(t, n.bob, "")
	name := "memos/" + n.groceries.ID

	if got := c.list(t, ""); len(got.Memos) != 0 {
		t.Fatalf("without the setting: %+v", got.Memos)
	}
	var tokenID string
	for _, tok := range decodeJSONBody[[]struct{ ID string }](t, s.req("GET", "/api/app-tokens", "", withCookie(n.bob))) {
		tokenID = tok.ID
	}
	if rec := s.req("PATCH", "/api/app-tokens/"+tokenID, `{"includeShared":true}`, withCookie(n.bob)); rec.Code != http.StatusOK {
		t.Fatalf("include shared: %d %s", rec.Code, rec.Body)
	}
	got := c.list(t, "")
	if len(got.Memos) != 1 || got.Memos[0].Name != name || got.Memos[0].Creator != c.user {
		t.Fatalf("with the setting: %+v", got.Memos)
	}

	// Pinning changes only Bob's flag.
	rec := c.do("PATCH", memosV1+"/"+name, `{"pinned":true}`)
	if rec.Code != http.StatusOK || !decodeJSONBody[memos.Memo](t, rec).Pinned {
		t.Fatalf("pin: %d %s", rec.Code, rec.Body)
	}
	ann := decodeJSONBody[notes.Viewed](t, s.req("GET", "/api/notes/"+n.groceries.ID, "", withCookie(n.ann)))
	if ann.Pinned || ann.Version != n.groceries.Version {
		t.Errorf("Ann's note after Bob pinned: %+v", ann)
	}

	wantMemosError(t, c.do("PATCH", memosV1+"/"+name, `{"content":"# Groceries\n\nbread"}`), http.StatusNotFound, memos.CodeNotFound)
	wantMemosError(t, c.do("DELETE", memosV1+"/"+name, ""), http.StatusNotFound, memos.CodeNotFound)

	if _, err := s.db.Exec(`UPDATE shares SET level = 'edit'`); err != nil {
		t.Fatal(err)
	}
	if rec := c.do("PATCH", memosV1+"/"+name, `{"content":"# Groceries\n\nbread"}`); rec.Code != http.StatusOK {
		t.Fatalf("edit content: %d %s", rec.Code, rec.Body)
	}
	ann = decodeJSONBody[notes.Viewed](t, s.req("GET", "/api/notes/"+n.groceries.ID, "", withCookie(n.ann)))
	if notes.FirstLine(ann.Content) != "bread" {
		t.Errorf("Ann's content: %+v", ann.Content)
	}
	wantMemosError(t, c.do("DELETE", memosV1+"/"+name, ""), http.StatusNotFound, memos.CodeNotFound)

	// New memos are always Bob's own.
	created := c.create(t, map[string]any{"content": "mine"})
	if v := decodeJSONBody[notes.Viewed](t, s.req("GET", "/api/notes/"+created.Name[len("memos/"):], "", withCookie(n.bob))); v.Level != notes.LevelOwner {
		t.Errorf("created memo level = %q", v.Level)
	}
}

func TestKarakeepSharedNotes(t *testing.T) {
	s := newServer(t)
	n := newSharedNotes(t, s)
	s.shareNoteSQL(t, "ann@example.org", n.groceries.ID, "bob@example.org", "read")
	folder := s.create(t, n.bob, map[string]any{"kind": "folder", "title": "Reading"})
	rec := s.req("POST", "/api/app-tokens", mustJSON(map[string]any{
		"name": "Phone", "app": "karakeep", "rootId": folder.ID, "includeShared": true,
	}), withCookie(n.bob))
	if rec.Code != http.StatusCreated {
		t.Fatalf("token: %d %s", rec.Code, rec.Body)
	}
	bearer := withBearer(decodeJSONBody[createdToken](t, rec).Secret)
	id := n.groceries.ID

	if rec := s.trpcQuery("bookmarks.getBookmark", input(map[string]string{"bookmarkId": id}), bearer); rec.Code != http.StatusOK {
		t.Fatalf("get shared note: %d %s", rec.Code, rec.Body)
	}
	if rec := s.trpcMutation("bookmarks.updateBookmark", input(map[string]any{"bookmarkId": id, "favourited": true}), bearer); rec.Code != http.StatusOK {
		t.Fatalf("favourite: %d %s", rec.Code, rec.Body)
	}
	bob := decodeJSONBody[notes.Viewed](t, s.req("GET", "/api/notes/"+id, "", withCookie(n.bob)))
	ann := decodeJSONBody[notes.Viewed](t, s.req("GET", "/api/notes/"+id, "", withCookie(n.ann)))
	if !bob.Pinned || ann.Pinned || ann.Version != n.groceries.Version {
		t.Errorf("after favouriting: Bob pinned %v, Ann pinned %v, version %d", bob.Pinned, ann.Pinned, ann.Version)
	}
	if rec := s.trpcMutation("bookmarks.updateBookmark", input(map[string]any{"bookmarkId": id, "title": "Mine"}), bearer); trpcErrorCode(t, rec) != "NOT_FOUND" {
		t.Errorf("reader renames: %s", rec.Body)
	}
	if rec := s.trpcMutation("bookmarks.deleteBookmark", input(map[string]string{"bookmarkId": id}), bearer); trpcErrorCode(t, rec) != "NOT_FOUND" {
		t.Errorf("reader deletes: %s", rec.Body)
	}

	rec = s.req("POST", "/api/app-tokens", mustJSON(map[string]any{
		"name": "LW", "app": "linkwarden", "rootId": folder.ID, "includeShared": true,
	}), withCookie(n.bob))
	if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "invalid_request" {
		t.Errorf("Linkwarden with shared notes: %d %s", rec.Code, rec.Body)
	}
}
