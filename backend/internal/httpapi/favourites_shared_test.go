package httpapi

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"boardly/internal/favourites"
)

func (s *server) userID(t *testing.T, email string) string {
	t.Helper()
	var id string
	if err := s.db.QueryRow(`SELECT id FROM users WHERE email = ?`, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// shareFolderSQL shares the owner's folder with a user, as an accepted
// invitation would.
func (s *server) shareFolderSQL(t *testing.T, ownerEmail, folderID, viewerEmail, level string) {
	t.Helper()
	if _, err := s.db.Exec(
		`INSERT INTO shares (id, owner_id, favourite_folder_id, user_id, level, created_at)
		 VALUES (?, ?, ?, ?, ?, '2026-01-01T00:00:00.000Z')`,
		uuid.NewString(), s.userID(t, ownerEmail), folderID, s.userID(t, viewerEmail), level); err != nil {
		t.Fatal(err)
	}
}

// recipes builds Ann's tree: Recipes/Italian/Pasta and the private Work/Pay.
type recipesTree struct {
	ann, bob                string
	recipes, italian, pasta string
	work, pay               string
}

func newRecipes(t *testing.T, s *server) recipesTree {
	t.Helper()
	r := recipesTree{ann: s.signIn(t, "ann@example.org"), bob: s.signIn(t, "bob@example.org")}
	r.recipes = s.create(t, r.ann, map[string]any{"kind": "folder", "title": "Recipes"}).ID
	r.italian = s.create(t, r.ann, map[string]any{"kind": "folder", "title": "Italian", "parentId": r.recipes}).ID
	r.pasta = s.create(t, r.ann, map[string]any{"kind": "link", "url": "https://example.org/pasta", "parentId": r.italian, "tags": []string{"italian"}}).ID
	r.work = s.create(t, r.ann, map[string]any{"kind": "folder", "title": "Work"}).ID
	r.pay = s.create(t, r.ann, map[string]any{"kind": "link", "url": "https://example.org/pay", "parentId": r.work, "tags": []string{"salary"}}).ID
	return r
}

func TestSharedFolderReader(t *testing.T) {
	s := newServer(t)
	r := newRecipes(t, s)
	s.shareFolderSQL(t, "ann@example.org", r.recipes, "bob@example.org", "read")

	rec := s.req("GET", "/api/favourites?shared="+r.recipes, "", withCookie(r.bob))
	if rec.Code != http.StatusOK {
		t.Fatalf("shared listing: %d %s", rec.Code, rec.Body)
	}
	got := decodeJSONBody[struct {
		Node  favourites.Node   `json:"node"`
		Owner favourites.Person `json:"owner"`
		Level string            `json:"level"`
	}](t, rec)
	if got.Level != "read" || got.Owner.Slug == "" || len(got.Node.Children) != 1 || got.Node.Children[0].Children[0].Tags[0] != "italian" {
		t.Errorf("listing = %+v", got)
	}
	if strings.Contains(rec.Body.String(), "Work") {
		t.Errorf("listing contains a node outside: %s", rec.Body)
	}
	// Bob's own tree doesn't contain the shared folder.
	if titles := childTitles(s.tree(t, r.bob)); len(titles) != 0 {
		t.Errorf("Bob's tree = %v", titles)
	}

	for _, c := range []struct{ method, path, body string }{
		{"POST", "/api/favourites", `{"kind":"folder","title":"X","parentId":"` + r.italian + `"}`},
		{"PATCH", "/api/favourites/" + r.pasta, `{"title":"X"}`},
		{"DELETE", "/api/favourites/" + r.pasta, ""},
		{"POST", "/api/favourites/" + r.pasta + "/move", `{"parentId":"` + r.recipes + `","position":0}`},
		{"POST", "/api/favourites/bulk", `{"ids":["` + r.pasta + `"],"action":"delete"}`},
		{"POST", "/api/favourites/" + r.pasta + "/offline", ""},
		{"GET", "/api/favourites?shared=" + r.work, ""},
		{"GET", "/api/favourites/" + r.pay + "/offline", ""},
	} {
		wantError(t, s.req(c.method, c.path, c.body, withCookie(r.bob)), http.StatusNotFound, "not_found")
	}
	if rec := s.req("GET", "/api/favourites/"+r.pasta+"/offline", "", withCookie(r.bob)); rec.Code != http.StatusOK {
		t.Errorf("reader's offline status: %d %s", rec.Code, rec.Body)
	}
}

func TestSharedFolderEditor(t *testing.T) {
	s := newServer(t)
	r := newRecipes(t, s)
	s.shareFolderSQL(t, "ann@example.org", r.recipes, "bob@example.org", "edit")

	risotto := s.create(t, r.bob, map[string]any{"kind": "link", "url": "https://example.org/risotto", "parentId": r.italian, "tags": []string{"SALARY"}})
	if risotto.CreatedBy == nil || risotto.CreatedBy.Slug == "" {
		t.Errorf("created node has no createdBy: %+v", risotto)
	}
	if len(risotto.Tags) != 1 || risotto.Tags[0] != "salary" {
		t.Errorf("tags = %v, want Ann's tag salary", risotto.Tags)
	}
	// Ann sees it with "Added by".
	var found *favourites.Node
	for _, c := range s.tree(t, r.ann).Children {
		if c.ID == r.recipes {
			for _, i := range c.Children[0].Children {
				if i.ID == risotto.ID {
					found = i
				}
			}
		}
	}
	if found == nil || found.CreatedBy == nil {
		t.Fatalf("Ann's tree lacks Bob's link or its createdBy: %+v", found)
	}
	for _, own := range s.tree(t, r.ann).Children {
		if own.CreatedBy != nil {
			t.Errorf("Ann's own node %s has createdBy", own.ID)
		}
	}

	if rec := s.req("PATCH", "/api/favourites/"+r.pasta, `{"title":"Penne"}`, withCookie(r.bob)); rec.Code != http.StatusOK {
		t.Errorf("rename inside: %d %s", rec.Code, rec.Body)
	}
	if rec := s.req("POST", "/api/favourites/"+r.pasta+"/move", `{"parentId":"`+r.recipes+`","position":0}`, withCookie(r.bob)); rec.Code != http.StatusNoContent {
		t.Errorf("move inside: %d %s", rec.Code, rec.Body)
	}
	wantError(t, s.req("PATCH", "/api/favourites/"+r.recipes, `{"title":"X"}`, withCookie(r.bob)), http.StatusBadRequest, "root_immutable")
	wantError(t, s.req("DELETE", "/api/favourites/"+r.recipes+"?children=delete", "", withCookie(r.bob)), http.StatusBadRequest, "root_immutable")

	// Moving into Bob's own tree or out to Ann's private folder.
	bobs := s.create(t, r.bob, map[string]any{"kind": "folder", "title": "Mine"}).ID
	wantError(t, s.req("POST", "/api/favourites/"+r.pasta+"/move", `{"parentId":"`+bobs+`","position":0}`, withCookie(r.bob)), http.StatusNotFound, "not_found")
	wantError(t, s.req("POST", "/api/favourites/"+r.pasta+"/move", `{"parentId":"`+r.work+`","position":0}`, withCookie(r.bob)), http.StatusNotFound, "not_found")

	// A bulk delete with a node outside changes nothing.
	wantError(t, s.req("POST", "/api/favourites/bulk", `{"ids":["`+r.pasta+`","`+r.pay+`"],"action":"delete"}`, withCookie(r.bob)), http.StatusNotFound, "not_found")
	wantError(t, s.req("POST", "/api/favourites/bulk", `{"ids":["`+r.pasta+`","`+bobs+`"],"action":"delete"}`, withCookie(r.bob)), http.StatusNotFound, "not_found")
	if rec := s.req("POST", "/api/favourites/bulk", `{"ids":["`+r.pasta+`"],"action":"addTags","tags":["quick"]}`, withCookie(r.bob)); rec.Code != http.StatusNoContent {
		t.Errorf("bulk inside: %d %s", rec.Code, rec.Body)
	}

	// Tag suggestions only from the shared folder.
	rec := s.req("GET", "/api/tags?shared="+r.recipes+"&all=true", "", withCookie(r.bob))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"Work"`) {
		t.Errorf("tags: %d %s", rec.Code, rec.Body)
	}
	wantError(t, s.req("GET", "/api/tags?shared="+r.work, "", withCookie(r.bob)), http.StatusNotFound, "not_found")

	// The offline capture is allowed.
	if rec := s.req("POST", "/api/favourites/"+r.pasta+"/offline", "", withCookie(r.bob)); rec.Code != http.StatusAccepted {
		t.Errorf("editor's capture: %d %s", rec.Code, rec.Body)
	}
	if rec := s.req("DELETE", "/api/favourites/"+r.pasta, "", withCookie(r.bob)); rec.Code != http.StatusNoContent {
		t.Errorf("delete inside: %d %s", rec.Code, rec.Body)
	}
}

func TestSharedFolderMixedLevels(t *testing.T) {
	s := newServer(t)
	r := newRecipes(t, s)
	s.shareFolderSQL(t, "ann@example.org", r.recipes, "bob@example.org", "read")
	s.shareFolderSQL(t, "ann@example.org", r.italian, "bob@example.org", "edit")

	rec := s.req("GET", "/api/favourites?shared="+r.recipes, "", withCookie(r.bob))
	got := decodeJSONBody[struct {
		Node favourites.Node `json:"node"`
	}](t, rec)
	if got.Node.Level != favourites.LevelRead || got.Node.Children[0].Level != favourites.LevelEdit {
		t.Errorf("levels: root %v, italian %v", got.Node.Level, got.Node.Children[0].Level)
	}
	wantError(t, s.req("PATCH", "/api/favourites/"+r.italian, `{"title":"X"}`, withCookie(r.bob)), http.StatusBadRequest, "root_immutable")
	if rec := s.req("PATCH", "/api/favourites/"+r.pasta, `{"title":"X"}`, withCookie(r.bob)); rec.Code != http.StatusOK {
		t.Errorf("rename inside Italian: %d %s", rec.Code, rec.Body)
	}
	if rec := s.req("POST", "/api/favourites", `{"kind":"folder","title":"New","parentId":"`+r.italian+`"}`, withCookie(r.bob)); rec.Code != http.StatusCreated {
		t.Errorf("add to Italian: %d %s", rec.Code, rec.Body)
	}
	wantError(t, s.req("POST", "/api/favourites", `{"kind":"folder","title":"New","parentId":"`+r.recipes+`"}`, withCookie(r.bob)), http.StatusNotFound, "not_found")
}

func TestSharedFolderOwnerOnlyFeatures(t *testing.T) {
	s := newServer(t)
	r := newRecipes(t, s)
	s.shareFolderSQL(t, "ann@example.org", r.recipes, "bob@example.org", "edit")
	var tagID string
	if err := s.db.QueryRow(`SELECT id FROM tags WHERE name = 'italian'`).Scan(&tagID); err != nil {
		t.Fatal(err)
	}
	wantError(t, s.req("PATCH", "/api/tags/"+tagID, `{"name":"x"}`, withCookie(r.bob)), http.StatusNotFound, "not_found")
	wantError(t, s.req("DELETE", "/api/tags/"+tagID, "", withCookie(r.bob)), http.StatusNotFound, "not_found")
	wantError(t, s.req("POST", "/api/app-tokens", `{"name":"x","app":"karakeep","rootId":"`+r.recipes+`"}`, withCookie(r.bob)), http.StatusBadRequest, "invalid_root")
	// The owner's own shared listing isn't a shared view.
	wantError(t, s.req("GET", "/api/favourites?shared="+r.recipes, "", withCookie(r.ann)), http.StatusNotFound, "not_found")
}

func TestSharedFolderOwnerScheduledForDeletion(t *testing.T) {
	s := newServer(t)
	r := newRecipes(t, s)
	s.shareFolderSQL(t, "ann@example.org", r.recipes, "bob@example.org", "read")
	if _, err := s.db.Exec(`UPDATE users SET delete_after = '2099-01-01T00:00:00.000Z' WHERE email = 'ann@example.org'`); err != nil {
		t.Fatal(err)
	}
	wantError(t, s.req("GET", "/api/favourites?shared="+r.recipes, "", withCookie(r.bob)), http.StatusNotFound, "not_found")
}

func TestFolderSharesAPI(t *testing.T) {
	s := newServer(t)
	r := newRecipes(t, s)
	family := s.createGroup(t, r.ann, "Family")
	s.addMember(t, r.ann, family, r.bob, "bob@example.org", "member")

	root := s.tree(t, r.ann).ID
	wantError(t, s.req("POST", "/api/shares/folder/"+root, `{"groupId":"`+family.ID+`","level":"read"}`, withCookie(r.ann)), http.StatusBadRequest, "cannot_share_root")
	wantError(t, s.req("POST", "/api/shares/folder/"+r.pasta, `{"groupId":"`+family.ID+`","level":"read"}`, withCookie(r.ann)), http.StatusNotFound, "not_found")
	wantError(t, s.req("POST", "/api/shares/folder/"+root+"/invitations", `{"email":"c@example.org","level":"read","locale":"en"}`, withCookie(r.ann)), http.StatusBadRequest, "cannot_share_root")

	rec := s.req("POST", "/api/shares/folder/"+r.recipes, `{"groupId":"`+family.ID+`","level":"edit"}`, withCookie(r.ann))
	if rec.Code != http.StatusCreated {
		t.Fatalf("share with group: %d %s", rec.Code, rec.Body)
	}
	// Bob now edits through the group, but can't manage the shares.
	if rec := s.req("PATCH", "/api/favourites/"+r.pasta, `{"title":"X"}`, withCookie(r.bob)); rec.Code != http.StatusOK {
		t.Errorf("edit through the group: %d %s", rec.Code, rec.Body)
	}
	wantError(t, s.req("GET", "/api/shares/folder/"+r.recipes, "", withCookie(r.bob)), http.StatusNotFound, "not_found")

	rec = s.req("POST", "/api/shares/folder/"+r.recipes+"/invitations", `{"email":"carol@example.org","level":"read","locale":"en"}`, withCookie(r.ann))
	if rec.Code != http.StatusCreated {
		t.Fatalf("invite: %d %s", rec.Code, rec.Body)
	}
	rec = s.req("GET", "/api/shares/folder/"+r.recipes, "", withCookie(r.ann))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "carol@example.org") || !strings.Contains(rec.Body.String(), `"level":"edit"`) {
		t.Errorf("list: %d %s", rec.Code, rec.Body)
	}

	// Carol signs up and accepts.
	carol := s.signIn(t, "carol@example.org")
	open := decodeJSONBody[[]map[string]any](t, s.req("GET", "/api/invitations", "", withCookie(carol)))
	if len(open) != 1 || open[0]["type"] != "folder" || open[0]["title"] != "Recipes" {
		t.Fatalf("open invitations = %v", open)
	}
	rec = s.req("POST", "/api/invitations/accept", `{"invitationId":"`+open[0]["id"].(string)+`"}`, withCookie(carol))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"folderId":"`+r.recipes+`"`) {
		t.Fatalf("accept: %d %s", rec.Code, rec.Body)
	}

	got := decodeJSONBody[struct {
		Folders []map[string]any `json:"folders"`
	}](t, s.req("GET", "/api/shared-with-me", "", withCookie(carol)))
	if len(got.Folders) != 1 || got.Folders[0]["name"] != "Recipes" || got.Folders[0]["level"] != "read" {
		t.Errorf("shared with Carol = %v", got.Folders)
	}
	got = decodeJSONBody[struct {
		Folders []map[string]any `json:"folders"`
	}](t, s.req("GET", "/api/shared-with-me", "", withCookie(r.ann)))
	if len(got.Folders) != 0 {
		t.Errorf("shared with Ann = %v", got.Folders)
	}
}
