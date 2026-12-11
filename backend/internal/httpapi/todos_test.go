package httpapi

import (
	"net/http"
	"strings"
	"testing"

	"boardly/internal/todos"
)

func TestTodosRequireSignIn(t *testing.T) {
	s := newServer(t)
	for _, tt := range []struct{ method, path, body string }{
		{"GET", "/api/todo-projects", ""},
		{"POST", "/api/todo-projects", `{}`},
		{"PATCH", "/api/todo-projects/x", `{}`},
		{"DELETE", "/api/todo-projects/x", ""},
		{"PUT", "/api/todo-projects/x/prefs", `{}`},
		{"GET", "/api/todo-projects/x/todos", ""},
		{"POST", "/api/todo-sections", `{}`},
		{"PATCH", "/api/todo-sections/x", `{}`},
		{"DELETE", "/api/todo-sections/x", ""},
		{"POST", "/api/todos", `{}`},
		{"GET", "/api/todos/x", ""},
		{"PATCH", "/api/todos/x", `{}`},
		{"DELETE", "/api/todos/x", ""},
	} {
		if rec := s.req(tt.method, tt.path, tt.body); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s = %d, want 401", tt.method, tt.path, rec.Code)
		}
	}
}

func wantTodoError(t *testing.T, name string, rec interface {
	Result() *http.Response
}, status int, code string) {
	t.Helper()
	res := rec.Result()
	defer res.Body.Close()
	var body struct {
		Error struct{ Code string } `json:"error"`
	}
	_ = decodeJSON(&http.Request{Body: res.Body}, &body)
	if res.StatusCode != status || body.Error.Code != code {
		t.Errorf("%s: %d %q, want %d %q", name, res.StatusCode, body.Error.Code, status, code)
	}
}

func TestTodoProjectsAPI(t *testing.T) {
	s := newServer(t)
	ann := withCookie(s.signIn(t, "ann@example.org"))
	bob := withCookie(s.signIn(t, "bob@example.org"))

	rec := s.req("POST", "/api/todo-projects", `{"title":" Home ","color":"teal"}`, ann)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	home := decodeJSONBody[todos.Project](t, rec)
	if home.Title != "Home" || *home.Color != "teal" || home.ParentID != nil || home.Prefs.ShowCompleted {
		t.Errorf("created = %+v", home)
	}
	rec = s.req("POST", "/api/todo-projects", `{"title":"Garden","parentId":"`+home.ID+`"}`, ann)
	garden := decodeJSONBody[todos.Project](t, rec)
	if rec.Code != http.StatusCreated || *garden.ParentID != home.ID {
		t.Fatalf("subproject: %d %s", rec.Code, rec.Body)
	}
	for name, body := range map[string]string{
		"empty title":    `{"title":"  "}`,
		"no title":       `{}`,
		"unknown colour": `{"title":"x","color":"brown"}`,
		"unknown parent": `{"title":"x","parentId":"nope"}`,
		"wrong type":     `{"title":5}`,
		"unknown field":  `{"title":"x","icon":"y"}`,
	} {
		wantTodoError(t, name, s.req("POST", "/api/todo-projects", body, ann), http.StatusBadRequest, "invalid_project")
	}
	wantTodoError(t, "negative position", s.req("PATCH", "/api/todo-projects/"+home.ID, `{"position":-1}`, ann), http.StatusBadRequest, "invalid_request")
	wantTodoError(t, "below itself", s.req("PATCH", "/api/todo-projects/"+home.ID, `{"parentId":"`+garden.ID+`"}`, ann), http.StatusBadRequest, "invalid_project")
	wantTodoError(t, "Bob patches", s.req("PATCH", "/api/todo-projects/"+home.ID, `{"title":"x"}`, bob), http.StatusNotFound, "not_found")
	wantTodoError(t, "Bob's todos", s.req("GET", "/api/todo-projects/"+home.ID+"/todos", "", bob), http.StatusNotFound, "not_found")
	wantTodoError(t, "Bob deletes", s.req("DELETE", "/api/todo-projects/"+home.ID, "", bob), http.StatusNotFound, "not_found")

	rec = s.req("PATCH", "/api/todo-projects/"+garden.ID, `{"parentId":null,"position":0,"color":null}`, ann)
	if p := decodeJSONBody[todos.Project](t, rec); rec.Code != http.StatusOK || p.ParentID != nil || p.Position != 0 || p.Color != nil {
		t.Fatalf("move: %d %s", rec.Code, rec.Body)
	}

	// Preferences.
	wantTodoError(t, "prefs without value", s.req("PUT", "/api/todo-projects/"+home.ID+"/prefs", `{}`, ann), http.StatusBadRequest, "invalid_request")
	wantTodoError(t, "prefs not boolean", s.req("PUT", "/api/todo-projects/"+home.ID+"/prefs", `{"showCompleted":"yes"}`, ann), http.StatusBadRequest, "invalid_request")
	wantTodoError(t, "Bob's prefs", s.req("PUT", "/api/todo-projects/"+home.ID+"/prefs", `{"showCompleted":true}`, bob), http.StatusNotFound, "not_found")
	wantTodoError(t, "prefs unknown view", s.req("PUT", "/api/todo-projects/"+home.ID+"/prefs", `{"view":"calendar"}`, ann), http.StatusBadRequest, "invalid_request")
	wantTodoError(t, "prefs null view", s.req("PUT", "/api/todo-projects/"+home.ID+"/prefs", `{"view":null}`, ann), http.StatusBadRequest, "invalid_request")
	wantTodoError(t, "prefs unknown field", s.req("PUT", "/api/todo-projects/"+home.ID+"/prefs", `{"view":"board","sort":"due"}`, ann), http.StatusBadRequest, "invalid_request")
	rec = s.req("PUT", "/api/todo-projects/"+home.ID+"/prefs", `{"showCompleted":true}`, ann)
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"showCompleted":true,"view":"list"}` {
		t.Fatalf("prefs: %d %s", rec.Code, rec.Body)
	}
	rec = s.req("PUT", "/api/todo-projects/"+home.ID+"/prefs", `{"view":"board"}`, ann)
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"showCompleted":true,"view":"board"}` {
		t.Fatalf("prefs view: %d %s", rec.Code, rec.Body)
	}
	rec = s.req("GET", "/api/todo-projects", "", ann)
	list := decodeJSONBody[[]todos.Project](t, rec)
	if len(list) != 2 || list[0].ID != garden.ID || list[0].Prefs.View != "list" || list[1].Prefs != (todos.Prefs{ShowCompleted: true, View: "board"}) {
		t.Errorf("list = %+v", list)
	}
	if rec := s.req("GET", "/api/todo-projects", "", bob); strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("Bob's list = %s", rec.Body)
	}

	// Sections.
	rec = s.req("POST", "/api/todo-sections", `{"projectId":"`+home.ID+`","title":"Garden"}`, ann)
	if rec.Code != http.StatusCreated {
		t.Fatalf("section: %d %s", rec.Code, rec.Body)
	}
	sec := decodeJSONBody[todos.Section](t, rec)
	wantTodoError(t, "section title", s.req("POST", "/api/todo-sections", `{"projectId":"`+home.ID+`","title":""}`, ann), http.StatusBadRequest, "invalid_section")
	wantTodoError(t, "section of Bob", s.req("POST", "/api/todo-sections", `{"projectId":"`+home.ID+`","title":"x"}`, bob), http.StatusBadRequest, "invalid_section")
	wantTodoError(t, "Bob renames section", s.req("PATCH", "/api/todo-sections/"+sec.ID, `{"title":"x"}`, bob), http.StatusNotFound, "not_found")
	rec = s.req("PATCH", "/api/todo-sections/"+sec.ID, `{"title":"Yard"}`, ann)
	if got := decodeJSONBody[todos.Section](t, rec); rec.Code != http.StatusOK || got.Title != "Yard" {
		t.Errorf("rename section: %d %s", rec.Code, rec.Body)
	}
	wantTodoError(t, "done value", s.req("GET", "/api/todo-projects/"+home.ID+"/todos?done=yes", "", ann), http.StatusBadRequest, "invalid_request")
	if rec := s.req("DELETE", "/api/todo-sections/"+sec.ID, "", ann); rec.Code != http.StatusNoContent {
		t.Errorf("delete section: %d", rec.Code)
	}
	if rec := s.req("DELETE", "/api/todo-projects/"+home.ID, "", ann); rec.Code != http.StatusNoContent {
		t.Errorf("delete project: %d", rec.Code)
	}
}

func TestTodosAPI(t *testing.T) {
	s := newServer(t)
	ann := withCookie(s.signIn(t, "ann@example.org"))
	bob := withCookie(s.signIn(t, "bob@example.org"))
	home := decodeJSONBody[todos.Project](t, s.req("POST", "/api/todo-projects", `{"title":"Home"}`, ann))

	rec := s.req("POST", "/api/todos", `{"projectId":"`+home.ID+`","title":"Call plumber","priority":"urgent","due":{"date":"2026-12-24"}}`, ann)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	call := decodeJSONBody[todos.Todo](t, rec)
	if call.Version != 1 || call.Done || call.CompletedAt != nil || call.Priority != "urgent" {
		t.Errorf("created = %+v", call)
	}
	for _, want := range []string{`"due":{"date":"2026-12-24","time":null,"timeZone":null}`, `"completedAt":null`, `"description":null`, `"sectionId":null`} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("body lacks %s: %s", want, rec.Body)
		}
	}
	for name, body := range map[string]string{
		"no title":      `{"projectId":"` + home.ID + `"}`,
		"line break":    `{"projectId":"` + home.ID + `","title":"Call\nplumber"}`,
		"priority":      `{"projectId":"` + home.ID + `","title":"x","priority":"p1"}`,
		"zone, no time": `{"projectId":"` + home.ID + `","title":"x","due":{"date":"2026-12-24","timeZone":"Europe/Vienna"}}`,
		"unknown zone":  `{"projectId":"` + home.ID + `","title":"x","due":{"date":"2026-12-24","time":"18:00","timeZone":"Mars/Olympus"}}`,
		"due field":     `{"projectId":"` + home.ID + `","title":"x","due":{"date":"2026-12-24","at":"x"}}`,
		"done null":     `{"projectId":"` + home.ID + `","title":"x","done":null}`,
	} {
		wantTodoError(t, name, s.req("POST", "/api/todos", body, ann), http.StatusBadRequest, "invalid_todo")
	}
	wantTodoError(t, "Bob in Ann's project", s.req("POST", "/api/todos", `{"projectId":"`+home.ID+`","title":"x"}`, bob), http.StatusBadRequest, "invalid_todo")
	wantTodoError(t, "task list", s.req("POST", "/api/todos", `{"projectId":"`+home.ID+`","title":"x",
		"description":{"v":1,"blocks":[{"type":"list","style":"task","items":[{"content":[{"type":"text","text":"milk"}]}]}]}}`, ann),
		http.StatusBadRequest, "invalid_document")

	mow := decodeJSONBody[todos.Todo](t, s.req("POST", "/api/todos", `{"projectId":"`+home.ID+`","title":"Mow lawn"}`, ann))
	fuel := decodeJSONBody[todos.Todo](t, s.req("POST", "/api/todos", `{"projectId":"`+home.ID+`","parentId":"`+mow.ID+`","title":"Buy fuel"}`, ann))

	// PATCH errors.
	wantTodoError(t, "no version", s.req("PATCH", "/api/todos/"+mow.ID, `{"done":true}`, ann), http.StatusBadRequest, "invalid_request")
	wantTodoError(t, "version not integer", s.req("PATCH", "/api/todos/"+mow.ID, `{"version":"1","done":true}`, ann), http.StatusBadRequest, "invalid_request")
	wantTodoError(t, "stale", s.req("PATCH", "/api/todos/"+mow.ID, `{"version":0,"done":true}`, ann), http.StatusConflict, "version_conflict")
	wantTodoError(t, "Bob patches", s.req("PATCH", "/api/todos/"+mow.ID, `{"version":1,"done":true}`, bob), http.StatusNotFound, "not_found")
	wantTodoError(t, "Bob reads", s.req("GET", "/api/todos/"+mow.ID, "", bob), http.StatusNotFound, "not_found")
	wantTodoError(t, "Bob deletes", s.req("DELETE", "/api/todos/"+mow.ID, "", bob), http.StatusNotFound, "not_found")
	wantTodoError(t, "into own subtask", s.req("PATCH", "/api/todos/"+mow.ID, `{"version":1,"parentId":"`+fuel.ID+`"}`, ann), http.StatusBadRequest, "invalid_todo")

	// Completing with subtasks.
	rec = s.req("PATCH", "/api/todos/"+mow.ID, `{"version":1,"done":true}`, ann)
	if rec.Code != http.StatusOK {
		t.Fatalf("complete: %d %s", rec.Code, rec.Body)
	}
	saved := decodeJSONBody[struct {
		Todo    todos.Todo   `json:"todo"`
		Changed []todos.Todo `json:"changed"`
	}](t, rec)
	if !saved.Todo.Done || saved.Todo.Version != 2 || len(saved.Changed) != 1 || saved.Changed[0].ID != fuel.ID ||
		!saved.Changed[0].Done || saved.Changed[0].Version != 2 {
		t.Errorf("saved = %+v", saved)
	}
	rec = s.req("PATCH", "/api/todos/"+call.ID, `{"version":1,"title":"Call the plumber","due":null}`, ann)
	if !strings.Contains(rec.Body.String(), `"changed":[]`) || !strings.Contains(rec.Body.String(), `"due":null`) {
		t.Errorf("patch without cascade: %d %s", rec.Code, rec.Body)
	}

	// Lists with and without done todos.
	open := decodeJSONBody[projectTodos](t, s.req("GET", "/api/todo-projects/"+home.ID+"/todos", "", ann))
	if len(open.Todos) != 1 || open.Todos[0].ID != call.ID || len(open.Sections) != 0 {
		t.Errorf("open = %+v", open)
	}
	all := decodeJSONBody[projectTodos](t, s.req("GET", "/api/todo-projects/"+home.ID+"/todos?done=all", "", ann))
	if len(all.Todos) != 3 {
		t.Errorf("all = %d todos", len(all.Todos))
	}

	if rec := s.req("GET", "/api/todos/"+fuel.ID, "", ann); rec.Code != http.StatusOK {
		t.Errorf("get: %d", rec.Code)
	}
	if rec := s.req("DELETE", "/api/todos/"+mow.ID, "", ann); rec.Code != http.StatusNoContent {
		t.Errorf("delete: %d", rec.Code)
	}
	wantTodoError(t, "deleted subtask", s.req("GET", "/api/todos/"+fuel.ID, "", ann), http.StatusNotFound, "not_found")
}
