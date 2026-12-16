package httpapi

import (
	"net/http"
	"strings"
	"testing"

	"boardly/internal/todos"
)

// todoProject creates a project as the signed-in cookie and returns it.
func (s *server) todoProject(t *testing.T, cookie, title, parent string) todos.Project {
	t.Helper()
	body := `{"title":"` + title + `"}`
	if parent != "" {
		body = `{"title":"` + title + `","parentId":"` + parent + `"}`
	}
	rec := s.req("POST", "/api/todo-projects", body, withCookie(cookie))
	if rec.Code != http.StatusCreated {
		t.Fatalf("project %s: %d %s", title, rec.Code, rec.Body)
	}
	return decodeJSONBody[todos.Project](t, rec)
}

// inviteToProject invites the address to the project and accepts it as the
// viewer, returning the answer to the accept.
func (s *server) inviteToProject(t *testing.T, owner, viewer, projectID, email, level string) map[string]any {
	t.Helper()
	rec := s.req("POST", "/api/shares/project/"+projectID+"/invitations",
		`{"email":"`+email+`","level":"`+level+`","locale":"en"}`, withCookie(owner))
	if rec.Code != http.StatusCreated {
		t.Fatalf("invite %s: %d %s", email, rec.Code, rec.Body)
	}
	id := decodeJSONBody[map[string]any](t, rec)["id"].(string)
	rec = s.req("POST", "/api/invitations/accept", `{"invitationId":"`+id+`"}`, withCookie(viewer))
	if rec.Code != http.StatusOK {
		t.Fatalf("accept: %d %s", rec.Code, rec.Body)
	}
	return decodeJSONBody[map[string]any](t, rec)
}

func TestSharedTodoProjectsAPI(t *testing.T) {
	s := newServer(t)
	ann := s.signIn(t, "ann@example.org")
	bob := s.signIn(t, "bob@example.org")
	carol := s.signIn(t, "carol@example.org")
	home := s.todoProject(t, ann, "Home", "")
	garden := s.todoProject(t, ann, "Garden", home.ID)
	rec := s.req("POST", "/api/todos", `{"projectId":"`+home.ID+`","title":"Call plumber"}`, withCookie(ann))
	plumber := decodeJSONBody[todos.Todo](t, rec)
	if strings.Contains(rec.Body.String(), "createdBy") {
		t.Errorf("owner's own todo has createdBy: %s", rec.Body)
	}

	// Before sharing, Bob has no access.
	wantTodoError(t, "todos before sharing", s.req("GET", "/api/todo-projects/"+home.ID+"/todos", "", withCookie(bob)), http.StatusNotFound, "not_found")

	// Accepting an invitation gives access and answers with the project.
	accepted := s.inviteToProject(t, ann, bob, home.ID, "bob@example.org", "read")
	if accepted["type"] != "project" || accepted["projectId"] != home.ID {
		t.Errorf("accepted = %v", accepted)
	}

	// The list: own projects only, then with include=shared.
	rec = s.req("GET", "/api/todo-projects", "", withCookie(bob))
	if list := decodeJSONBody[[]todos.Project](t, rec); len(list) != 0 {
		t.Errorf("Bob's own projects = %+v", list)
	}
	rec = s.req("GET", "/api/todo-projects?include=shared", "", withCookie(bob))
	list := decodeJSONBody[[]todos.Project](t, rec)
	if len(list) != 2 || list[0].ID != home.ID || list[0].ParentID != nil || list[0].Level != todos.LevelRead ||
		list[0].Owner.Slug == "" || list[1].ID != garden.ID || list[1].Shared {
		t.Errorf("with shared = %s", rec.Body)
	}
	if strings.Contains(rec.Body.String(), "ann@example.org") {
		t.Errorf("list contains Ann's address: %s", rec.Body)
	}
	wantTodoError(t, "unknown include", s.req("GET", "/api/todo-projects?include=all", "", withCookie(bob)), http.StatusBadRequest, "invalid_request")
	rec = s.req("GET", "/api/todo-projects", "", withCookie(ann))
	if own := decodeJSONBody[[]todos.Project](t, rec); len(own) != 2 || !own[0].Shared || !own[1].Shared || own[0].Level != todos.LevelOwner {
		t.Errorf("Ann's projects = %s", rec.Body)
	}

	// Read: see, but not change.
	if rec := s.req("GET", "/api/todo-projects/"+home.ID+"/todos", "", withCookie(bob)); rec.Code != http.StatusOK {
		t.Errorf("reader lists todos: %d %s", rec.Code, rec.Body)
	}
	wantTodoError(t, "reader ticks off", s.req("PATCH", "/api/todos/"+plumber.ID, `{"version":1,"done":true}`, withCookie(bob)), http.StatusNotFound, "not_found")
	wantTodoError(t, "reader adds", s.req("POST", "/api/todos", `{"projectId":"`+home.ID+`","title":"x"}`, withCookie(bob)), http.StatusBadRequest, "invalid_todo")
	wantTodoError(t, "reader adds a section", s.req("POST", "/api/todo-sections", `{"projectId":"`+home.ID+`","title":"x"}`, withCookie(bob)), http.StatusBadRequest, "invalid_section")
	if rec := s.req("PUT", "/api/todo-projects/"+home.ID+"/prefs", `{"view":"board"}`, withCookie(bob)); rec.Code != http.StatusOK {
		t.Errorf("reader saves their view: %d %s", rec.Code, rec.Body)
	}

	// The editor can't manage the shares.
	s.inviteToProject(t, ann, bob, home.ID, "bob@example.org", "edit")
	wantTodoError(t, "editor lists shares", s.req("GET", "/api/shares/project/"+home.ID, "", withCookie(bob)), http.StatusNotFound, "not_found")
	wantTodoError(t, "editor shares", s.req("POST", "/api/shares/project/"+home.ID, `{"groupId":"x","level":"read"}`, withCookie(bob)), http.StatusNotFound, "not_found")
	wantTodoError(t, "editor invites", s.req("POST", "/api/shares/project/"+home.ID+"/invitations", `{"email":"c@example.org","level":"read"}`, withCookie(bob)), http.StatusNotFound, "not_found")

	// Edit: add a todo, which records Bob.
	rec = s.req("POST", "/api/todos", `{"projectId":"`+home.ID+`","title":"Fix fence"}`, withCookie(bob))
	fence := decodeJSONBody[todos.Todo](t, rec)
	if rec.Code != http.StatusCreated || fence.CreatedBy == nil || fence.CreatedBy.ID != s.userID(t, "bob@example.org") {
		t.Fatalf("editor adds: %d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "bob@example.org") {
		t.Errorf("createdBy contains Bob's address: %s", rec.Body)
	}
	rec = s.req("GET", "/api/todos/"+fence.ID, "", withCookie(ann))
	if got := decodeJSONBody[todos.Todo](t, rec); got.CreatedBy == nil {
		t.Errorf("Ann's view of Fix fence: %s", rec.Body)
	}
	if rec := s.req("PATCH", "/api/todos/"+plumber.ID, `{"version":1,"done":true}`, withCookie(bob)); rec.Code != http.StatusOK {
		t.Errorf("editor ticks off: %d %s", rec.Code, rec.Body)
	}
	bobs := s.todoProject(t, bob, "Errands", "")
	wantTodoError(t, "editor moves a todo out", s.req("PATCH", "/api/todos/"+fence.ID, `{"version":1,"projectId":"`+bobs.ID+`"}`, withCookie(bob)), http.StatusBadRequest, "invalid_todo")

	// The shared project stays fixed; subprojects belong to Ann.
	wantTodoError(t, "editor renames Home", s.req("PATCH", "/api/todo-projects/"+home.ID, `{"title":"x"}`, withCookie(bob)), http.StatusNotFound, "not_found")
	garage := s.todoProject(t, bob, "Garage", home.ID)
	if garage.Owner.ID != s.userID(t, "ann@example.org") || garage.Level != todos.LevelEdit {
		t.Errorf("Garage = %+v", garage)
	}

	// A subproject shared on its own can't be deleted by the editor.
	s.inviteToProject(t, ann, carol, garden.ID, "carol@example.org", "read")
	wantTodoError(t, "editor deletes Garden", s.req("DELETE", "/api/todo-projects/"+garden.ID, "", withCookie(bob)), http.StatusConflict, "project_in_use")
	if rec := s.req("DELETE", "/api/todo-projects/"+garage.ID, "", withCookie(bob)); rec.Code != http.StatusNoContent {
		t.Errorf("editor deletes Garage: %d %s", rec.Code, rec.Body)
	}

	// Shared with me lists the projects.
	rec = s.req("GET", "/api/shared-with-me", "", withCookie(carol))
	if body := rec.Body.String(); !strings.Contains(body, `"projects":[{"id":"`+garden.ID+`"`) || !strings.Contains(body, `"level":"read"`) {
		t.Errorf("Carol's shared with me = %s", body)
	}

	// Deleting the project ends the shares.
	if rec := s.req("DELETE", "/api/todo-projects/"+home.ID, "", withCookie(ann)); rec.Code != http.StatusNoContent {
		t.Fatalf("owner deletes Home: %d %s", rec.Code, rec.Body)
	}
	rec = s.req("GET", "/api/shared-with-me", "", withCookie(bob))
	if !strings.Contains(rec.Body.String(), `"projects":[]`) {
		t.Errorf("Bob's shared with me after the delete = %s", rec.Body)
	}
}

func TestAllTodosAPI(t *testing.T) {
	s := newServer(t)
	ann := s.signIn(t, "ann@example.org")
	bob := s.signIn(t, "bob@example.org")
	home := s.todoProject(t, ann, "Home", "")
	club := s.todoProject(t, bob, "Club", "")
	create := func(cookie, body string) todos.Todo {
		t.Helper()
		rec := s.req("POST", "/api/todos", body, withCookie(cookie))
		if rec.Code != http.StatusCreated {
			t.Fatalf("create %s: %d %s", body, rec.Code, rec.Body)
		}
		return decodeJSONBody[todos.Todo](t, rec)
	}
	mow := create(ann, `{"projectId":"`+home.ID+`","title":"Call plumber"}`)
	create(ann, `{"projectId":"`+home.ID+`","parentId":"`+mow.ID+`","title":"Buy fuel","done":true}`)
	create(ann, `{"projectId":"`+home.ID+`","parentId":"`+mow.ID+`","title":"Rake leaves"}`)
	create(bob, `{"projectId":"`+club.ID+`","title":"Book room"}`)
	s.inviteToProject(t, ann, bob, home.ID, "bob@example.org", "read")

	type listed struct {
		todos.Todo
		SubtaskCount     int `json:"subtaskCount"`
		SubtaskDoneCount int `json:"subtaskDoneCount"`
	}
	list := func(cookie, query string) map[string]listed {
		t.Helper()
		rec := s.req("GET", "/api/todos"+query, "", withCookie(cookie))
		if rec.Code != http.StatusOK {
			t.Fatalf("list %s: %d %s", query, rec.Code, rec.Body)
		}
		out := map[string]listed{}
		for _, td := range decodeJSONBody[struct{ Todos []listed }](t, rec).Todos {
			out[td.Title] = td
		}
		return out
	}

	got := list(bob, "")
	if len(got) != 3 || got["Book room"].ID == "" || got["Call plumber"].ID == "" || got["Rake leaves"].ID == "" {
		t.Errorf("Bob's todos = %v", got)
	}
	if p := got["Call plumber"]; p.SubtaskCount != 2 || p.SubtaskDoneCount != 1 {
		t.Errorf("counts = %d/%d", p.SubtaskDoneCount, p.SubtaskCount)
	}
	if got := list(bob, "?shared=false"); len(got) != 1 || got["Book room"].ID == "" {
		t.Errorf("without shared = %v", got)
	}
	if got := list(ann, "?done=recent"); len(got) != 3 || !got["Buy fuel"].Done {
		t.Errorf("Ann with done = %v", got)
	}
	for _, q := range []string{"?done=some", "?done=all", "?shared=yes"} {
		wantTodoError(t, q, s.req("GET", "/api/todos"+q, "", withCookie(ann)), http.StatusBadRequest, "invalid_request")
	}
	if rec := s.req("GET", "/api/todos", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("signed out: %d", rec.Code)
	}
}
