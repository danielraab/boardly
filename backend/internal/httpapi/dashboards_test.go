package httpapi

import (
	"net/http"
	"strings"
	"testing"

	"boardly/internal/dashboards"
)

func (s *server) createDashboard(t *testing.T, cookie string, body map[string]any) dashboards.Dashboard {
	t.Helper()
	rec := s.req("POST", "/api/dashboards", mustJSON(body), withCookie(cookie))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %v: %d %s", body, rec.Code, rec.Body)
	}
	return decodeJSONBody[dashboards.Dashboard](t, rec)
}

func (s *server) setSlug(t *testing.T, cookie, slug string) {
	t.Helper()
	if rec := s.req("PATCH", "/api/me", `{"slug":"`+slug+`"}`, withCookie(cookie)); rec.Code != http.StatusOK {
		t.Fatalf("set slug: %d %s", rec.Code, rec.Body)
	}
}

func TestDashboardsRequireSession(t *testing.T) {
	s := newServer(t)
	for _, r := range [][2]string{
		{"GET", "/api/dashboards"},
		{"POST", "/api/dashboards"},
		{"PATCH", "/api/dashboards/x"},
		{"DELETE", "/api/dashboards/x"},
		{"PUT", "/api/dashboards/x/layout"},
	} {
		if rec := s.req(r[0], r[1], `{}`); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s: %d, want 401", r[0], r[1], rec.Code)
		}
	}
}

func TestDashboardsCRUD(t *testing.T) {
	s := newServer(t)
	ann := s.signIn(t, "ann@example.org")
	bob := s.signIn(t, "bob@example.org")

	home := s.createDashboard(t, ann, map[string]any{"title": "Home", "slug": "Home", "isDefault": true})
	if home.Slug != "home" || !home.IsDefault || home.IsPublic {
		t.Fatalf("created %+v", home)
	}
	work := s.createDashboard(t, ann, map[string]any{"title": "Work", "slug": "work"})

	for body, want := range map[string]struct {
		status int
		code   string
	}{
		`{"title":"X","slug":"home"}`: {http.StatusConflict, "slug_taken"},
		`{"title":"X","slug":"a_b"}`:  {http.StatusBadRequest, "invalid_slug"},
		`{"title":" ","slug":"x"}`:    {http.StatusBadRequest, "invalid_title"},
	} {
		rec := s.req("POST", "/api/dashboards", body, withCookie(ann))
		if rec.Code != want.status || errorCode(t, rec) != want.code {
			t.Errorf("%s: %d %s, want %d %s", body, rec.Code, rec.Body, want.status, want.code)
		}
	}

	rec := s.req("PATCH", "/api/dashboards/"+work.ID, `{"isDefault":true,"isPublic":true}`, withCookie(ann))
	if rec.Code != http.StatusOK {
		t.Fatalf("patch: %d %s", rec.Code, rec.Body)
	}
	list := decodeJSONBody[[]dashboards.Dashboard](t, s.req("GET", "/api/dashboards", "", withCookie(ann)))
	if len(list) != 2 || list[0].IsDefault || !list[1].IsDefault || !list[1].IsPublic {
		t.Fatalf("list = %+v", list)
	}

	if rec := s.req("PATCH", "/api/dashboards/"+work.ID, `{"title":"Mine"}`, withCookie(bob)); rec.Code != http.StatusNotFound || errorCode(t, rec) != "not_found" {
		t.Fatalf("foreign patch: %d %s", rec.Code, rec.Body)
	}
	if rec := s.req("DELETE", "/api/dashboards/"+work.ID, "", withCookie(bob)); rec.Code != http.StatusNotFound {
		t.Fatalf("foreign delete: %d", rec.Code)
	}
	if rec := s.req("DELETE", "/api/dashboards/"+work.ID, "", withCookie(ann)); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	if list := decodeJSONBody[[]dashboards.Dashboard](t, s.req("GET", "/api/dashboards", "", withCookie(bob))); len(list) != 0 {
		t.Fatalf("bob's list = %+v", list)
	}
}

func TestDashboardColumns(t *testing.T) {
	s := newServer(t)
	ann := s.signIn(t, "ann@example.org")

	home := s.createDashboard(t, ann, map[string]any{"title": "Home", "slug": "home"})
	if home.Columns != dashboards.DefaultColumns {
		t.Fatalf("defaults = %+v", home.Columns)
	}
	wide := s.createDashboard(t, ann, map[string]any{"title": "Wide", "slug": "wide", "desktopColumns": 12, "mobileColumns": 3, "mobileBreakpoint": 1024})
	if wide.Columns != (dashboards.Columns{DesktopColumns: 12, MobileColumns: 3, MobileBreakpoint: 1024}) {
		t.Fatalf("custom = %+v", wide.Columns)
	}

	rec := s.req("PATCH", "/api/dashboards/"+home.ID, `{"desktopColumns":8}`, withCookie(ann))
	if got := decodeJSONBody[dashboards.Dashboard](t, rec); rec.Code != http.StatusOK || got.DesktopColumns != 8 || got.MobileColumns != 2 || got.Title != "Home" {
		t.Fatalf("patch: %d %s", rec.Code, rec.Body)
	}

	for _, r := range [][2]string{
		{"POST", `{"title":"X","slug":"x","desktopColumns":0}`},
		{"POST", `{"title":"X","slug":"x","desktopColumns":4,"mobileColumns":5}`},
		{"POST", `{"title":"X","slug":"x","mobileBreakpoint":800}`},
		{"PATCH", `{"mobileColumns":9}`},
		{"PATCH", `{"desktopColumns":13}`},
	} {
		path := "/api/dashboards"
		if r[0] == "PATCH" {
			path += "/" + home.ID
		}
		rec := s.req(r[0], path, r[1], withCookie(ann))
		if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "invalid_columns" {
			t.Errorf("%s %s: %d %s, want 400 invalid_columns", r[0], r[1], rec.Code, rec.Body)
		}
	}
}

func TestViewDashboard(t *testing.T) {
	s := newServer(t)
	ann := s.signIn(t, "ann@example.org")
	bob := s.signIn(t, "bob@example.org")
	s.setSlug(t, ann, "ann")
	s.createDashboard(t, ann, map[string]any{"title": "Home", "slug": "home", "isPublic": true, "isDefault": true})
	s.createDashboard(t, ann, map[string]any{"title": "Work", "slug": "work"})

	rec := s.req("GET", "/api/u/Ann/Work", "", withCookie(ann))
	if v := decodeJSONBody[dashboards.View](t, rec); rec.Code != http.StatusOK || !v.IsOwner || v.Dashboard.Title != "Work" || v.OwnerSlug != "ann" || len(v.Dashboards) != 2 {
		t.Fatalf("owner: %d %s", rec.Code, rec.Body)
	}
	// Only the owner gets the flags, false ones included.
	if body := rec.Body.String(); !strings.Contains(body, `"isDefault":false`) || !strings.Contains(body, `"isPublic":false`) {
		t.Errorf("owner/private flags: %s", body)
	}
	rec = s.req("GET", "/api/u/ann/home", "", withCookie(ann))
	if body := rec.Body.String(); !strings.Contains(body, `"isDefault":true`) || !strings.Contains(body, `"isPublic":true`) {
		t.Errorf("owner/public default flags: %s", body)
	}

	for name, opts := range map[string][]func(*http.Request){
		"signed out":     nil,
		"other user":     {withCookie(bob)},
		"invalid cookie": {withCookie("garbage")},
	} {
		rec := s.req("GET", "/api/u/ann/home", "", opts...)
		if v := decodeJSONBody[dashboards.View](t, rec); rec.Code != http.StatusOK || v.IsOwner || len(v.Dashboards) != 1 {
			t.Errorf("%s/public: %d %s", name, rec.Code, rec.Body)
		}
		if body := rec.Body.String(); strings.Contains(body, `"isDefault"`) || strings.Contains(body, `"isPublic"`) {
			t.Errorf("%s/public leaks flags: %s", name, body)
		}
		for _, path := range []string{"/api/u/ann/work", "/api/u/ann/nothing", "/api/u/nobody/home"} {
			if rec := s.req("GET", path, "", opts...); rec.Code != http.StatusNotFound || errorCode(t, rec) != "not_found" {
				t.Errorf("%s %s: %d %s", name, path, rec.Code, rec.Body)
			}
		}
	}
}

func TestSaveLayout(t *testing.T) {
	s := newServer(t)
	ann := s.signIn(t, "ann@example.org")
	bob := s.signIn(t, "bob@example.org")
	s.setSlug(t, ann, "ann")
	home := s.createDashboard(t, ann, map[string]any{"title": "Home", "slug": "home", "isPublic": true})
	path := "/api/dashboards/" + home.ID + "/layout"

	rec := s.req("PUT", path, `{"version":0,"sections":[{"kind":"section","width":3,"title":"Links","border":true,"height":"auto","children":[]},
		{"kind":"section","width":6,"title":null,"border":false,"height":4,"children":[{"kind":"section","width":2,"title":"Tools","border":true,"height":"auto","children":[]}]}]}`, withCookie(ann))
	l := decodeJSONBody[dashboards.Layout](t, rec)
	if rec.Code != http.StatusOK || l.Version != 1 || len(l.Sections) != 2 || len(l.Sections[1].Children) != 1 || l.Sections[1].Height != 4 {
		t.Fatalf("save: %d %s", rec.Code, rec.Body)
	}

	for name, r := range map[string]struct {
		cookie, body string
		status       int
		code         string
	}{
		"stale version":   {ann, `{"version":0,"sections":[]}`, http.StatusConflict, "layout_conflict"},
		"foreign":         {bob, `{"version":1,"sections":[]}`, http.StatusNotFound, "not_found"},
		"unknown field":   {ann, `{"version":1,"sections":[{"kind":"section","width":3,"color":"red"}]}`, http.StatusBadRequest, "invalid_layout"},
		"bad height":      {ann, `{"version":1,"sections":[{"kind":"section","width":3,"height":"tall"}]}`, http.StatusBadRequest, "invalid_layout"},
		"width 13":        {ann, `{"version":1,"sections":[{"kind":"section","width":13}]}`, http.StatusBadRequest, "invalid_layout"},
		"missing kind":    {ann, `{"version":1,"sections":[{"width":3}]}`, http.StatusBadRequest, "invalid_layout"},
		"unknown kind":    {ann, `{"version":1,"sections":[{"kind":"section","width":6,"children":[{"kind":"clock","width":2,"config":{}}]}]}`, http.StatusBadRequest, "invalid_layout"},
		"missing version": {ann, `{"sections":[]}`, http.StatusBadRequest, "invalid_layout"},
	} {
		rec := s.req("PUT", path, r.body, withCookie(r.cookie))
		if rec.Code != r.status || errorCode(t, rec) != r.code {
			t.Errorf("%s: %d %s, want %d %s", name, rec.Code, rec.Body, r.status, r.code)
		}
	}

	// The lookup carries the layout; only the owner gets the dashboard ID.
	owner := decodeJSONBody[dashboards.View](t, s.req("GET", "/api/u/ann/home", "", withCookie(ann)))
	if owner.ID != home.ID || owner.LayoutVersion != 1 || len(owner.Sections) != 2 || owner.Columns != dashboards.DefaultColumns {
		t.Fatalf("owner view = %+v", owner)
	}
	rec = s.req("GET", "/api/u/ann/home", "")
	if v := decodeJSONBody[dashboards.View](t, rec); v.ID != "" || len(v.Sections) != 2 || strings.Contains(rec.Body.String(), home.ID) ||
		!strings.Contains(rec.Body.String(), `"kind":"section"`) {
		t.Fatalf("visitor view: %s", rec.Body)
	}
}

func TestRecentFavouritesWidget(t *testing.T) {
	s := newServer(t)
	ann := s.signIn(t, "ann@example.org")
	s.setSlug(t, ann, "ann")
	home := s.createDashboard(t, ann, map[string]any{"title": "Home", "slug": "home", "isPublic": true})
	work := s.create(t, ann, map[string]any{"kind": "folder", "title": "Work"})
	s.create(t, ann, map[string]any{"parentId": work.ID, "kind": "link", "title": "Docs", "url": "https://example.org/docs"})

	rec := s.req("PUT", "/api/dashboards/"+home.ID+"/layout", `{"version":0,"sections":[{"kind":"section","width":6,"children":[
		{"kind":"recent_favourites","width":2,"config":{"folderId":"`+work.ID+`","limit":5,"days":7,"size":"M","showIfPublic":true}}]}]}`, withCookie(ann))
	if rec.Code != http.StatusOK {
		t.Fatalf("save: %d %s", rec.Code, rec.Body)
	}
	for name, opts := range map[string][]func(*http.Request){"owner": {withCookie(ann)}, "visitor": nil} {
		body := s.req("GET", "/api/u/ann/home", "", opts...).Body.String()
		if !strings.Contains(body, `"title":"Docs"`) || !strings.Contains(body, `"createdAt":"`) || strings.Contains(body, `"Work"`) {
			t.Errorf("%s: %s", name, body)
		}
	}
}

func TestNoteWidget(t *testing.T) {
	s := newServer(t)
	ann := s.signIn(t, "ann@example.org")
	s.setSlug(t, ann, "ann")
	home := s.createDashboard(t, ann, map[string]any{"title": "Home", "slug": "home", "isPublic": true})
	rec := s.req("POST", "/api/notes", `{"title":"Groceries"}`, withCookie(ann))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create note: %d %s", rec.Code, rec.Body)
	}
	note := decodeJSONBody[struct{ ID string }](t, rec)

	rec = s.req("PUT", "/api/dashboards/"+home.ID+"/layout", `{"version":0,"sections":[{"kind":"section","width":6,"children":[
		{"kind":"note","width":2,"config":{"noteId":"`+note.ID+`","size":"M","showIfPublic":true}}]}]}`, withCookie(ann))
	if rec.Code != http.StatusOK {
		t.Fatalf("save: %d %s", rec.Code, rec.Body)
	}
	owner := s.req("GET", "/api/u/ann/home", "", withCookie(ann)).Body.String()
	if !strings.Contains(owner, `"title":"Groceries"`) || !strings.Contains(owner, `"version":1`) {
		t.Errorf("owner: %s", owner)
	}
	visitor := s.req("GET", "/api/u/ann/home", "").Body.String()
	if !strings.Contains(visitor, `"title":"Groceries"`) || strings.Contains(visitor, `"version":1`) {
		t.Errorf("visitor: %s", visitor)
	}
}

func TestRecentNotesWidget(t *testing.T) {
	s := newServer(t)
	ann := s.signIn(t, "ann@example.org")
	s.setSlug(t, ann, "ann")
	home := s.createDashboard(t, ann, map[string]any{"title": "Home", "slug": "home", "isPublic": true})
	rec := s.req("POST", "/api/notes", `{"text":"call the plumber\nsecret details"}`, withCookie(ann))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create note: %d %s", rec.Code, rec.Body)
	}
	note := decodeJSONBody[struct{ ID string }](t, rec)

	rec = s.req("PUT", "/api/dashboards/"+home.ID+"/layout", `{"version":0,"sections":[{"kind":"section","width":6,"children":[
		{"kind":"recent_notes","width":2,"config":{"sortBy":"created","limit":5,"days":7,"size":"M","showIfPublic":true}}]}]}`, withCookie(ann))
	if rec.Code != http.StatusOK {
		t.Fatalf("save: %d %s", rec.Code, rec.Body)
	}
	owner := s.req("GET", "/api/u/ann/home", "", withCookie(ann)).Body.String()
	if !strings.Contains(owner, `"title":"call the plumber"`) || !strings.Contains(owner, `"id":"`+note.ID+`"`) {
		t.Errorf("owner: %s", owner)
	}
	visitor := s.req("GET", "/api/u/ann/home", "").Body.String()
	if !strings.Contains(visitor, `"title":"call the plumber"`) || !strings.Contains(visitor, `"time":"`) ||
		strings.Contains(visitor, note.ID) || strings.Contains(visitor, "secret details") {
		t.Errorf("visitor: %s", visitor)
	}
}

func TestNoteListWidget(t *testing.T) {
	s := newServer(t)
	ann := s.signIn(t, "ann@example.org")
	s.setSlug(t, ann, "ann")
	home := s.createDashboard(t, ann, map[string]any{"title": "Home", "slug": "home", "isPublic": true})
	rec := s.req("POST", "/api/note-categories", `{"title":"Work"}`, withCookie(ann))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create category: %d %s", rec.Code, rec.Body)
	}
	work := decodeJSONBody[struct{ ID string }](t, rec)
	rec = s.req("POST", "/api/notes", `{"text":"call the plumber\nsecret details","categoryId":"`+work.ID+`"}`, withCookie(ann))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create note: %d %s", rec.Code, rec.Body)
	}
	note := decodeJSONBody[struct{ ID string }](t, rec)

	rec = s.req("PUT", "/api/dashboards/"+home.ID+"/layout", `{"version":0,"sections":[{"kind":"section","width":6,"children":[
		{"kind":"note_list","width":2,"config":{"category":"category","categoryId":"`+work.ID+`","subcategories":true,"sort":"updated","limit":5,"size":"M","showIfPublic":true}},
		{"kind":"note_list","width":2,"config":{"category":"all","sort":"title","limit":5,"size":"M","title":"Private"}}]}]}`, withCookie(ann))
	if rec.Code != http.StatusOK {
		t.Fatalf("save: %d %s", rec.Code, rec.Body)
	}
	owner := s.req("GET", "/api/u/ann/home", "", withCookie(ann)).Body.String()
	if !strings.Contains(owner, `"title":"call the plumber"`) || !strings.Contains(owner, `"id":"`+note.ID+`"`) || !strings.Contains(owner, "Private") {
		t.Errorf("owner: %s", owner)
	}
	visitor := s.req("GET", "/api/u/ann/home", "").Body.String()
	if !strings.Contains(visitor, `"title":"call the plumber"`) || strings.Contains(visitor, note.ID) ||
		strings.Contains(visitor, "secret details") || strings.Contains(visitor, "Private") {
		t.Errorf("visitor: %s", visitor)
	}
}

func TestSelectedNotesWidget(t *testing.T) {
	s := newServer(t)
	ann := s.signIn(t, "ann@example.org")
	s.setSlug(t, ann, "ann")
	home := s.createDashboard(t, ann, map[string]any{"title": "Home", "slug": "home", "isPublic": true})
	create := func(text string) string {
		t.Helper()
		rec := s.req("POST", "/api/notes", `{"text":"`+text+`"}`, withCookie(ann))
		if rec.Code != http.StatusCreated {
			t.Fatalf("create note: %d %s", rec.Code, rec.Body)
		}
		return decodeJSONBody[struct{ ID string }](t, rec).ID
	}
	note := create(`call the plumber\nsecret details`)
	gone := create("Gone")
	if rec := s.req("DELETE", "/api/notes/"+gone, "", withCookie(ann)); rec.Code != http.StatusNoContent {
		t.Fatalf("delete note: %d %s", rec.Code, rec.Body)
	}

	rec := s.req("PUT", "/api/dashboards/"+home.ID+"/layout", `{"version":0,"sections":[{"kind":"section","width":6,"children":[
		{"kind":"selected_notes","width":2,"config":{"noteIds":["`+gone+`","`+note+`"],"size":"M","showIfPublic":true}},
		{"kind":"selected_notes","width":2,"config":{"noteIds":["`+note+`"],"size":"M","title":"Private"}},
		{"kind":"selected_notes","width":2,"config":{"noteIds":["`+gone+`"],"size":"M","title":"All gone","showIfPublic":true}}]}]}`, withCookie(ann))
	if rec.Code != http.StatusOK {
		t.Fatalf("save: %d %s", rec.Code, rec.Body)
	}
	owner := s.req("GET", "/api/u/ann/home", "", withCookie(ann)).Body.String()
	if !strings.Contains(owner, `"title":"call the plumber"`) || !strings.Contains(owner, `"id":"`+note+`"`) ||
		!strings.Contains(owner, "Private") || !strings.Contains(owner, `"missing":true`) {
		t.Errorf("owner: %s", owner)
	}
	// The note's ID is only in the public widget's config, not in its rows.
	visitor := s.req("GET", "/api/u/ann/home", "").Body.String()
	if !strings.Contains(visitor, `"title":"call the plumber"`) || strings.Count(visitor, note) != 1 ||
		strings.Contains(visitor, "secret details") || strings.Contains(visitor, "Private") || strings.Contains(visitor, "All gone") {
		t.Errorf("visitor: %s", visitor)
	}
}

func TestEditorSavesLayoutAPI(t *testing.T) {
	s := newServer(t)
	ann := s.signIn(t, "ann@example.org")
	bob := s.signIn(t, "bob@example.org")
	carol := s.signIn(t, "carol@example.org")
	s.setSlug(t, ann, "ann")
	s.setSlug(t, bob, "bob")
	work := s.createDashboard(t, ann, map[string]any{"title": "Work", "slug": "work", "isPublic": true})
	path := "/api/dashboards/" + work.ID + "/layout"
	note := func(id, title string) string {
		return `{"id":"` + id + `","kind":"feed","width":2,"config":{"feedIds":[],"show":"latest","count":10,"size":"M","title":"` + title + `","showIfPublic":true}}`
	}

	rec := s.req("PUT", path, `{"version":0,"sections":[{"kind":"section","width":6,"children":[`+note("", "n-ann")+`]}]}`, withCookie(ann))
	l := decodeJSONBody[dashboards.Layout](t, rec)
	if rec.Code != http.StatusOK {
		t.Fatalf("save: %d %s", rec.Code, rec.Body)
	}
	section, annWidget := l.Sections[0].ID, l.Sections[0].Children[0].ID

	s.shareDirectly(t, ann, bob, work.ID, "bob@example.org")
	s.shareDirectly(t, ann, carol, work.ID, "carol@example.org")
	wantError(t, s.req("PUT", path, `{"version":1,"sections":[]}`, withCookie(bob)), http.StatusNotFound, "not_found")
	var shareID string
	if _, err := s.db.Exec(`UPDATE shares SET level = 'edit' WHERE user_id = (SELECT id FROM users WHERE email = 'bob@example.org')`); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRow(`SELECT id FROM shares WHERE user_id = (SELECT id FROM users WHERE email = 'bob@example.org')`).Scan(&shareID); err != nil {
		t.Fatal(err)
	}

	// The lookup gives Bob the ID and his access, and Ann's widget with its owner.
	rec = s.req("GET", "/api/u/ann/work", "", withCookie(bob))
	if v := decodeJSONBody[dashboards.View](t, rec); v.ID != work.ID || v.Access != "edit" ||
		!strings.Contains(rec.Body.String(), `"mine":false,"state":"ok","owner":{"slug":"ann"`) {
		t.Fatalf("editor view: %s", rec.Body)
	}

	tree := func(children ...string) string {
		return `[{"id":"` + section + `","kind":"section","width":6,"children":[` + strings.Join(children, ",") + `]}]`
	}
	// Bob adds his own widget; a stale version conflicts, override saves.
	rec = s.req("PUT", path, `{"version":1,"sections":`+tree(note(annWidget, "changed"), note("", "n-bob"))+`}`, withCookie(bob))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"title":"n-ann"`) || strings.Contains(rec.Body.String(), "changed") {
		t.Fatalf("editor save: %d %s", rec.Code, rec.Body)
	}
	wantError(t, s.req("PUT", path, `{"version":1,"sections":`+tree(note(annWidget, "n-ann"))+`}`, withCookie(ann)), http.StatusConflict, "layout_conflict")
	wantError(t, s.req("PUT", path, `{"version":2,"sections":`+tree()+`}`, withCookie(bob)), http.StatusForbidden, "layout_forbidden")
	wantError(t, s.req("PUT", path, `{"version":2,"sections":[]}`, withCookie(carol)), http.StatusNotFound, "not_found")

	// Ann overrides with her old draft: Bob's unseen widget is kept.
	rec = s.req("PUT", path, `{"version":1,"override":true,"sections":`+tree(note(annWidget, "n-ann"))+`}`, withCookie(ann))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"owner":{"slug":"bob"`) {
		t.Fatalf("override: %d %s", rec.Code, rec.Body)
	}

	// Bob's widget isn't public, but Carol, who can view, sees it.
	if body := s.req("GET", "/api/u/ann/work", "").Body.String(); strings.Contains(body, "n-bob") || !strings.Contains(body, "n-ann") {
		t.Errorf("public view: %s", body)
	}
	if body := s.req("GET", "/api/u/ann/work", "", withCookie(carol)).Body.String(); !strings.Contains(body, `"title":"n-bob"`) || strings.Contains(body, `"owner"`) {
		t.Errorf("reader view: %s", body)
	}
}
