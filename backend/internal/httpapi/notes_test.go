package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"boardly/internal/notes"
)

func TestNotesRequireSignIn(t *testing.T) {
	s := newServer(t)
	for _, tt := range []struct{ method, path, body string }{
		{"GET", "/api/notes", ""},
		{"POST", "/api/notes", `{}`},
		{"GET", "/api/notes/x", ""},
		{"PATCH", "/api/notes/x", `{}`},
		{"DELETE", "/api/notes/x", ""},
		{"GET", "/api/note-categories", ""},
		{"POST", "/api/note-categories", `{}`},
		{"PATCH", "/api/note-categories/x", `{}`},
		{"DELETE", "/api/note-categories/x", ""},
	} {
		if rec := s.req(tt.method, tt.path, tt.body); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s = %d, want 401", tt.method, tt.path, rec.Code)
		}
	}
}

func TestNotesAPI(t *testing.T) {
	s := newServer(t)
	ann := s.signIn(t, "ann@example.org")
	bob := s.signIn(t, "bob@example.org")

	rec := s.req("POST", "/api/notes", `{"title":" Groceries ","color":"green","icon":{"type":"symbol","name":"shopping-cart"},
		"content":{"v":1,"blocks":[{"type":"list","style":"task","items":[{"content":[{"type":"text","text":"milk"}]}]}]}}`, withCookie(ann))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	n := decodeJSONBody[notes.Note](t, rec)
	if *n.Title != "Groceries" || *n.Color != "green" || n.Icon.Name != "shopping-cart" || n.Version != 1 {
		t.Errorf("created = %+v", n)
	}
	if !strings.Contains(rec.Body.String(), `"checked":false`) || !strings.Contains(rec.Body.String(), `"categoryId":null`) {
		t.Errorf("created body = %s", rec.Body)
	}

	rec = s.req("POST", "/api/notes", `{}`, withCookie(ann))
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"content":{"v":1,"blocks":[]}`) {
		t.Fatalf("empty create: %d %s", rec.Code, rec.Body)
	}

	rec = s.req("POST", "/api/notes", `{"title":"Plan","text":"milk\neggs"}`, withCookie(ann))
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(),
		`"content":{"v":1,"blocks":[{"type":"paragraph","content":[{"type":"text","text":"milk"},{"type":"break"},{"type":"text","text":"eggs"}]}]}`) {
		t.Fatalf("create from text: %d %s", rec.Code, rec.Body)
	}

	rec = s.req("GET", "/api/notes", "", withCookie(ann))
	if list := decodeJSONBody[[]notes.Note](t, rec); rec.Code != http.StatusOK || len(list) != 3 {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
	if rec := s.req("GET", "/api/notes", "", withCookie(bob)); rec.Body.String() != "[]\n" && rec.Body.String() != "[]" {
		t.Errorf("Bob's list = %s", rec.Body)
	}

	rec = s.req("PATCH", "/api/notes/"+n.ID, `{"version":1,"title":null,"color":null}`, withCookie(ann))
	if rec.Code != http.StatusOK {
		t.Fatalf("patch: %d %s", rec.Code, rec.Body)
	}
	if p := decodeJSONBody[notes.Note](t, rec); p.Title != nil || p.Color != nil || p.Icon == nil || p.Version != 2 {
		t.Errorf("patched = %+v", p)
	}

	s.clock.Advance(time.Second) // the archived note becomes the last changed
	rec = s.req("PATCH", "/api/notes/"+n.ID, `{"version":2,"archived":true}`, withCookie(ann))
	if a := decodeJSONBody[notes.Note](t, rec); rec.Code != http.StatusOK || !a.Archived || a.Pinned || a.Version != 3 {
		t.Fatalf("archive: %d %s", rec.Code, rec.Body)
	}
	rec = s.req("GET", "/api/notes", "", withCookie(ann))
	if list := decodeJSONBody[[]notes.Note](t, rec); len(list) != 3 || list[0].ID != n.ID || !list[0].Archived {
		t.Errorf("list after archiving = %s", rec.Body)
	}
	rec = s.req("POST", "/api/notes", `{"pinned":true}`, withCookie(ann))
	if c := decodeJSONBody[notes.Note](t, rec); rec.Code != http.StatusCreated || !c.Pinned || c.Archived {
		t.Errorf("create pinned: %d %s", rec.Code, rec.Body)
	}

	for name, tt := range map[string]struct {
		method, path, body, cookie string
		code                       int
		errCode                    string
	}{
		"future version":       {"PATCH", "/api/notes/" + n.ID, `{"version":9,"title":"x"}`, ann, 409, "version_conflict"},
		"baseSent not a bool":  {"PATCH", "/api/notes/" + n.ID, `{"version":3,"baseSent":"yes"}`, ann, 400, "invalid_request"},
		"missing version":      {"PATCH", "/api/notes/" + n.ID, `{"title":"x"}`, ann, 400, "invalid_request"},
		"other user's get":     {"GET", "/api/notes/" + n.ID, "", bob, 404, "not_found"},
		"other user's patch":   {"PATCH", "/api/notes/" + n.ID, `{"version":2}`, bob, 404, "not_found"},
		"other user's delete":  {"DELETE", "/api/notes/" + n.ID, "", bob, 404, "not_found"},
		"long title":           {"POST", "/api/notes", `{"title":"` + strings.Repeat("x", 201) + `"}`, ann, 400, "invalid_note"},
		"unknown colour":       {"POST", "/api/notes", `{"color":"magenta"}`, ann, 400, "invalid_note"},
		"unknown symbol":       {"POST", "/api/notes", `{"icon":{"type":"symbol","name":"nope"}}`, ann, 400, "invalid_note"},
		"unknown category":     {"POST", "/api/notes", `{"categoryId":"nope"}`, ann, 400, "invalid_note"},
		"unknown field":        {"POST", "/api/notes", `{"starred":true}`, ann, 400, "invalid_note"},
		"pinned not a boolean": {"PATCH", "/api/notes/" + n.ID, `{"version":3,"pinned":"yes"}`, ann, 400, "invalid_note"},
		"archived null":        {"POST", "/api/notes", `{"archived":null}`, ann, 400, "invalid_note"},
		"wrong type":           {"POST", "/api/notes", `{"title":3}`, ann, 400, "invalid_note"},
		"invalid document":     {"POST", "/api/notes", `{"content":{"v":1,"blocks":[{"type":"iframe"}]}}`, ann, 400, "invalid_document"},
		"script link":          {"POST", "/api/notes", `{"content":{"v":1,"blocks":[{"type":"paragraph","content":[{"type":"link","url":"javascript:alert(1)","content":[]}]}]}}`, ann, 400, "invalid_document"},
		"too large":            {"POST", "/api/notes", `{"content":{"v":1,"blocks":[{"type":"code","text":"` + strings.Repeat("x", 600<<10) + `"}]}}`, ann, 400, "invalid_document"},
		"not an object":        {"POST", "/api/notes", `[]`, ann, 400, "invalid_request"},
		"content and text":     {"POST", "/api/notes", `{"text":"a","content":{"v":1,"blocks":[]}}`, ann, 400, "invalid_request"},
		"text not a string":    {"POST", "/api/notes", `{"text":3}`, ann, 400, "invalid_request"},
		"text null":            {"POST", "/api/notes", `{"text":null}`, ann, 400, "invalid_request"},
		"text too large":       {"POST", "/api/notes", `{"text":"` + strings.Repeat("x", 512<<10-20) + `"}`, ann, 400, "invalid_document"},
		"unknown note":         {"GET", "/api/notes/nope", "", ann, 404, "not_found"},
		"category title blank": {"POST", "/api/note-categories", `{"title":"  "}`, ann, 400, "invalid_category"},
		"category no title":    {"POST", "/api/note-categories", `{}`, ann, 400, "invalid_category"},
		"category colour":      {"POST", "/api/note-categories", `{"title":"A","color":"magenta"}`, ann, 400, "invalid_category"},
		"category parent":      {"POST", "/api/note-categories", `{"title":"A","parentId":"nope"}`, ann, 400, "invalid_parent"},
		"unknown category id":  {"PATCH", "/api/note-categories/nope", `{"title":"A"}`, ann, 404, "not_found"},
	} {
		t.Run(name, func(t *testing.T) {
			rec := s.req(tt.method, tt.path, tt.body, withCookie(tt.cookie))
			if rec.Code != tt.code || !strings.Contains(rec.Body.String(), `"code":"`+tt.errCode+`"`) {
				t.Errorf("= %d %s, want %d %s", rec.Code, rec.Body, tt.code, tt.errCode)
			}
		})
	}

	// Categories: create, nest, reject cycles, and delete.
	rec = s.req("POST", "/api/note-categories", `{"title":"Home","color":"blue","icon":{"type":"symbol","name":"home"}}`, withCookie(ann))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create category: %d %s", rec.Code, rec.Body)
	}
	home := decodeJSONBody[notes.Category](t, rec)
	rec = s.req("POST", "/api/note-categories", `{"title":"Garden","parentId":"`+home.ID+`"}`, withCookie(ann))
	garden := decodeJSONBody[notes.Category](t, rec)
	if rec.Code != http.StatusCreated || *garden.ParentID != home.ID {
		t.Fatalf("create subcategory: %d %s", rec.Code, rec.Body)
	}
	if rec := s.req("PATCH", "/api/note-categories/"+home.ID, `{"parentId":"`+garden.ID+`"}`, withCookie(ann)); rec.Code != 400 || !strings.Contains(rec.Body.String(), "invalid_parent") {
		t.Errorf("cycle: %d %s", rec.Code, rec.Body)
	}
	if rec := s.req("PATCH", "/api/notes/"+n.ID, `{"version":3,"categoryId":"`+home.ID+`"}`, withCookie(ann)); rec.Code != 200 {
		t.Fatalf("set category: %d %s", rec.Code, rec.Body)
	}
	if rec := s.req("PATCH", "/api/notes/"+n.ID, `{"version":4,"categoryId":"`+home.ID+`"}`, withCookie(bob)); rec.Code != 404 {
		t.Errorf("Bob sets category: %d", rec.Code)
	}
	if rec := s.req("DELETE", "/api/note-categories/"+home.ID, "", withCookie(bob)); rec.Code != 404 {
		t.Errorf("Bob deletes category: %d", rec.Code)
	}
	if rec := s.req("DELETE", "/api/note-categories/"+home.ID, "", withCookie(ann)); rec.Code != http.StatusNoContent {
		t.Fatalf("delete category: %d %s", rec.Code, rec.Body)
	}
	rec = s.req("GET", "/api/notes/"+n.ID, "", withCookie(ann))
	if got := decodeJSONBody[notes.Note](t, rec); got.CategoryID != nil || got.Version != 4 {
		t.Errorf("note after category delete = %+v", got)
	}
	rec = s.req("GET", "/api/note-categories", "", withCookie(ann))
	if list := decodeJSONBody[[]notes.Category](t, rec); len(list) != 1 || list[0].ParentID != nil {
		t.Errorf("categories after delete = %s", rec.Body)
	}

	if rec := s.req("DELETE", "/api/notes/"+n.ID, "", withCookie(ann)); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	if rec := s.req("GET", "/api/notes/"+n.ID, "", withCookie(ann)); rec.Code != http.StatusNotFound {
		t.Errorf("deleted note: %d", rec.Code)
	}
}

func TestNotesMerge(t *testing.T) {
	s := newServer(t)
	ann := s.signIn(t, "ann@example.org")
	roses := s.mustUploadAttachment(t, ann, "roses.pdf", testPDF)
	para := func(text string) string {
		return `{"type":"paragraph","content":[{"type":"text","text":"` + text + `"}]}`
	}
	content := func(blocks ...string) string { return `"content":{"v":1,"blocks":[` + strings.Join(blocks, ",") + `]}` }
	type saved struct {
		notes.Note
		Merge *string `json:"merge"`
	}
	patch := func(id, body string, opts ...func(*http.Request)) saved {
		t.Helper()
		rec := s.req("PATCH", "/api/notes/"+id, body, append([]func(*http.Request){withCookie(ann)}, opts...)...)
		if rec.Code != http.StatusOK {
			t.Fatalf("patch %s: %d %s", body, rec.Code, rec.Body)
		}
		return decodeJSONBody[saved](t, rec)
	}
	text := func(n notes.Note) string {
		out := []string{}
		for _, b := range n.Content.Blocks {
			if b.Type == notes.BlockParagraph {
				out = append(out, *(*b.Content)[0].Text)
			} else {
				out = append(out, b.Type)
			}
		}
		return strings.Join(out, " | ")
	}

	rec := s.req("POST", "/api/notes", `{`+content(para("eggs"), para("milk"))+`}`, withCookie(ann))
	n := decodeJSONBody[notes.Note](t, rec)

	if got := patch(n.ID, `{"version":1,"title":"Groceries"}`); got.Merge != nil || got.Version != 2 {
		t.Errorf("current base: merge %v, version %d", got.Merge, got.Version)
	}
	// Another tab adds an attachment and changes "milk".
	patch(n.ID, `{"version":2,`+content(para("eggs"), para("oat milk"), `{"type":"attachment","id":"`+roses.ID+`"}`)+`}`)
	got := patch(n.ID, `{"version":2,`+content(para("6 eggs"), para("milk"))+`}`)
	if got.Merge == nil || *got.Merge != "clean" || text(got.Note) != "6 eggs | oat milk | attachment" || *got.Title != "Groceries" {
		t.Fatalf("merged = %v %q", got.Merge, text(got.Note))
	}
	if len(got.Attachments) != 1 || got.Attachments[0].ID != roses.ID {
		t.Errorf("attachments of the merged note = %+v", got.Attachments)
	}
	// Typing on in the same paragraph, based on what was sent.
	got = patch(n.ID, `{"version":4,"baseSent":true,`+content(para("6 eggs, large"), para("milk"))+`}`)
	if got.Merge == nil || *got.Merge != "clean" || text(got.Note) != "6 eggs, large | oat milk | attachment" {
		t.Errorf("baseSent = %v %q", got.Merge, text(got.Note))
	}

	for _, tt := range []struct{ lang, marker string }{
		{"", notes.MergeMarkerEnglish},
		{"de-AT,de;q=0.9", notes.MergeMarkerGerman},
		{"fr,en;q=0.8,de;q=0.5", notes.MergeMarkerEnglish},
	} {
		current := decodeJSONBody[notes.Note](t, s.req("GET", "/api/notes/"+n.ID, "", withCookie(ann)))
		base := current.Version
		patch(n.ID, `{"version":`+strconv.Itoa(base)+`,`+content(para("Meet at 9"))+`}`)
		got := patch(n.ID, `{"version":`+strconv.Itoa(base)+`,`+content(para("Meet at 8:30"))+`}`, func(r *http.Request) {
			if tt.lang != "" {
				r.Header.Set("Accept-Language", tt.lang)
			}
		})
		if got.Merge == nil || *got.Merge != "conflicts" || text(got.Note) != "Meet at 9 | "+tt.marker+" | Meet at 8:30" {
			t.Errorf("%q: conflict = %v %q", tt.lang, got.Merge, text(got.Note))
		}
	}

	// A merge that would be too large is refused.
	big := func(c string) string { return `{"type":"code","text":"` + strings.Repeat(c, 300<<10) + `"}` }
	current := decodeJSONBody[notes.Note](t, s.req("GET", "/api/notes/"+n.ID, "", withCookie(ann)))
	base := strconv.Itoa(current.Version)
	patch(n.ID, `{"version":`+base+`,`+content(big("a"))+`}`)
	rec = s.req("PATCH", "/api/notes/"+n.ID, `{"version":`+base+`,`+content(big("b"))+`}`, withCookie(ann))
	if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "invalid_document" {
		t.Errorf("too large merge: %d %s", rec.Code, rec.Body)
	}

	if _, err := s.db.Exec(`DELETE FROM note_revisions WHERE note_id = ? AND version = 2`, n.ID); err != nil {
		t.Fatal(err)
	}
	rec = s.req("PATCH", "/api/notes/"+n.ID, `{"version":2,"title":"x"}`, withCookie(ann))
	if rec.Code != http.StatusConflict || errorCode(t, rec) != "version_conflict" {
		t.Errorf("base not kept: %d %s", rec.Code, rec.Body)
	}
}

func TestNotePresence(t *testing.T) {
	s := newServer(t)
	ann := s.signIn(t, "ann@example.org")
	bob := s.signIn(t, "bob@example.org")
	n := decodeJSONBody[notes.Note](t, s.req("POST", "/api/notes", `{"title":"Groceries"}`, withCookie(ann)))
	type answer struct {
		Version int `json:"version"`
		Others  []struct {
			Name string `json:"name"`
		} `json:"others"`
	}
	presence := func(clientID string) answer {
		t.Helper()
		rec := s.req("POST", "/api/notes/"+n.ID+"/presence", `{"clientId":"`+clientID+`"}`, withCookie(ann))
		if rec.Code != http.StatusOK {
			t.Fatalf("presence %s: %d %s", clientID, rec.Code, rec.Body)
		}
		return decodeJSONBody[answer](t, rec)
	}

	if got := presence("a"); got.Version != 1 || len(got.Others) != 0 {
		t.Errorf("alone = %+v", got)
	}
	got := presence("b")
	if len(got.Others) != 1 || got.Others[0].Name == "" {
		t.Errorf("second tab = %+v", got)
	}
	if got := presence("a"); len(got.Others) != 1 {
		t.Errorf("first tab = %+v", got)
	}
	if n := decodeJSONBody[notes.Note](t, s.req("GET", "/api/notes/"+n.ID, "", withCookie(ann))); n.Version != 1 {
		t.Errorf("presence changed the note: version %d", n.Version)
	}

	s.clock.Advance(31 * time.Second)
	presence("b")
	s.clock.Advance(time.Second)
	if got := presence("b"); len(got.Others) != 0 {
		t.Errorf("after a expired = %+v", got)
	}
	presence("a")
	if rec := s.req("DELETE", "/api/notes/"+n.ID+"/presence/a", "", withCookie(ann)); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	if got := presence("b"); len(got.Others) != 0 {
		t.Errorf("after delete = %+v", got)
	}

	for name, tt := range map[string]struct {
		method, path, body, cookie string
		code                       int
		errCode                    string
	}{
		"signed out":      {"POST", "/api/notes/" + n.ID + "/presence", `{"clientId":"a"}`, "", 401, "unauthenticated"},
		"other user":      {"POST", "/api/notes/" + n.ID + "/presence", `{"clientId":"a"}`, bob, 404, "not_found"},
		"other user's":    {"DELETE", "/api/notes/" + n.ID + "/presence/a", "", bob, 404, "not_found"},
		"unknown note":    {"POST", "/api/notes/nope/presence", `{"clientId":"a"}`, ann, 404, "not_found"},
		"no client ID":    {"POST", "/api/notes/" + n.ID + "/presence", `{}`, ann, 400, "invalid_request"},
		"bad client ID":   {"POST", "/api/notes/" + n.ID + "/presence", `{"clientId":"a b"}`, ann, 400, "invalid_request"},
		"long client ID":  {"POST", "/api/notes/" + n.ID + "/presence", `{"clientId":"` + strings.Repeat("a", 65) + `"}`, ann, 400, "invalid_request"},
		"bad client path": {"DELETE", "/api/notes/" + n.ID + "/presence/a.b", "", ann, 400, "invalid_request"},
	} {
		t.Run(name, func(t *testing.T) {
			rec := s.req(tt.method, tt.path, tt.body, withCookie(tt.cookie))
			if rec.Code != tt.code || !strings.Contains(rec.Body.String(), `"code":"`+tt.errCode+`"`) {
				t.Errorf("= %d %s, want %d %s", rec.Code, rec.Body, tt.code, tt.errCode)
			}
		})
	}
}
