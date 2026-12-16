package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"

	"boardly/internal/notes"
	"boardly/internal/todos"
)

// maxTodoBytes caps a todo request: the largest description plus the other
// fields.
const maxTodoBytes = notes.MaxDescriptionSize + 16<<10

// todosError maps store errors to API errors. Other errors pass through.
func todosError(err error) error {
	switch {
	case errors.Is(err, todos.ErrNotFound):
		return NewError(http.StatusNotFound, "not_found", "Not found")
	case errors.Is(err, todos.ErrInvalidProject):
		return invalid("invalid_project", "Projects need a title of at most 200 characters, a known colour, and a parent of yours that keeps them at most 3 levels deep")
	case errors.Is(err, todos.ErrInvalidSection):
		return invalid("invalid_section", "Sections need a title of at most 200 characters in a project of yours")
	case errors.Is(err, todos.ErrInvalidTodo):
		return invalid("invalid_todo", "The todo's title, priority, due date, project, section or parent is not valid")
	case errors.Is(err, todos.ErrInvalidPosition):
		return invalid("invalid_request", "position must be a non-negative integer")
	case errors.Is(err, todos.ErrProjectInUse):
		return NewError(http.StatusConflict, "project_in_use", "The project or a project below it is shared on its own")
	case errors.Is(err, todos.ErrVersionConflict):
		return NewError(http.StatusConflict, "version_conflict", "The todo was changed elsewhere")
	case errors.Is(err, todos.ErrRecurringTodo):
		return NewError(http.StatusConflict, "recurring_todo", "The todo repeats in another app; tick it off there")
	case errors.Is(err, notes.ErrInvalidDocument):
		return invalid("invalid_document", "The description is not a valid description document")
	}
	return err
}

// positionField takes an optional non-negative integer position from body.
func positionField(body map[string]json.RawMessage) (*int, error) {
	bad := invalid("invalid_request", "position must be a non-negative integer")
	var position *int
	if ok, err := field(body, "position", &position, bad); err != nil {
		return nil, err
	} else if ok && (position == nil || *position < 0) {
		return nil, bad
	}
	return position, nil
}

// stringField takes a required-if-present string: null is reported as bad.
func stringField(body map[string]json.RawMessage, name string, bad error) (*string, error) {
	var s *string
	if ok, err := field(body, name, &s, bad); err != nil {
		return nil, err
	} else if ok && s == nil {
		return nil, bad
	}
	return s, nil
}

// nullableField takes a field that may be null: the outer pointer is nil
// when the field is missing.
func nullableField[T any](body map[string]json.RawMessage, name string, bad error) (**T, error) {
	var v *T
	ok, err := field(body, name, &v, bad)
	if err != nil || !ok {
		return nil, err
	}
	return &v, nil
}

func (a *api) listTodoProjects(w http.ResponseWriter, r *http.Request) error {
	var shared bool
	switch r.URL.Query().Get("include") {
	case "":
	case "shared":
		shared = true
	default:
		return invalid("invalid_request", "include must be shared")
	}
	user, _ := CurrentUser(r.Context())
	list, err := a.todos.Projects(r.Context(), user.ID, shared)
	if err != nil {
		return err
	}
	WriteJSON(w, http.StatusOK, list)
	return nil
}

// projectFields takes the editable fields of a project from body.
func projectFields(body map[string]json.RawMessage) (todos.ProjectPatch, error) {
	bad := invalid("invalid_project", "A field has the wrong type")
	var p todos.ProjectPatch
	var err error
	if p.Title, err = stringField(body, "title", bad); err != nil {
		return p, err
	}
	if p.Color, err = nullableField[string](body, "color", bad); err != nil {
		return p, err
	}
	if p.ParentID, err = nullableField[string](body, "parentId", bad); err != nil {
		return p, err
	}
	if p.Position, err = positionField(body); err != nil {
		return p, err
	}
	return p, unknownFields(body, "invalid_project")
}

func (a *api) createTodoProject(w http.ResponseWriter, r *http.Request) error {
	body, err := decodeFields(r, maxBodyBytes, invalid("invalid_request", "The request body is too large"))
	if err != nil {
		return err
	}
	p, err := projectFields(body)
	if err != nil {
		return err
	}
	if p.Position != nil {
		return invalid("invalid_project", "Unknown field position")
	}
	n := todos.NewProject{}
	if p.Title != nil {
		n.Title = *p.Title
	}
	if p.Color != nil {
		n.Color = *p.Color
	}
	if p.ParentID != nil {
		n.ParentID = *p.ParentID
	}
	user, _ := CurrentUser(r.Context())
	created, err := a.todos.CreateProject(r.Context(), user.ID, n)
	if err != nil {
		return todosError(err)
	}
	WriteJSON(w, http.StatusCreated, created)
	return nil
}

func (a *api) updateTodoProject(w http.ResponseWriter, r *http.Request) error {
	body, err := decodeFields(r, maxBodyBytes, invalid("invalid_request", "The request body is too large"))
	if err != nil {
		return err
	}
	p, err := projectFields(body)
	if err != nil {
		return err
	}
	user, _ := CurrentUser(r.Context())
	updated, err := a.todos.UpdateProject(r.Context(), user.ID, r.PathValue("id"), p)
	if err != nil {
		return todosError(err)
	}
	WriteJSON(w, http.StatusOK, updated)
	return nil
}

func (a *api) deleteTodoProject(w http.ResponseWriter, r *http.Request) error {
	user, _ := CurrentUser(r.Context())
	if err := a.todos.DeleteProject(r.Context(), user.ID, r.PathValue("id")); err != nil {
		return todosError(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *api) saveTodoProjectPrefs(w http.ResponseWriter, r *http.Request) error {
	body, err := decodeFields(r, maxBodyBytes, invalid("invalid_request", "The request body is too large"))
	if err != nil {
		return err
	}
	bad := invalid("invalid_request", "Give showCompleted as a boolean, view as list or board, or both")
	var patch todos.PrefsPatch
	showOK, err := field(body, "showCompleted", &patch.ShowCompleted, bad)
	if err != nil {
		return err
	}
	viewOK, err := field(body, "view", &patch.View, bad)
	if err != nil {
		return err
	}
	if (!showOK && !viewOK) || (showOK && patch.ShowCompleted == nil) || (viewOK && patch.View == nil) {
		return bad
	}
	if err := unknownFields(body, "invalid_request"); err != nil {
		return err
	}
	user, _ := CurrentUser(r.Context())
	prefs, err := a.todos.SetPrefs(r.Context(), user.ID, r.PathValue("id"), patch)
	if errors.Is(err, todos.ErrInvalidPrefs) {
		return bad
	}
	if err != nil {
		return todosError(err)
	}
	WriteJSON(w, http.StatusOK, prefs)
	return nil
}

// projectTodos is the answer to GET /api/todo-projects/{id}/todos.
type projectTodos struct {
	Sections []todos.Section `json:"sections"`
	Todos    []todos.Todo    `json:"todos"`
}

func (a *api) listProjectTodos(w http.ResponseWriter, r *http.Request) error {
	var all bool
	switch r.URL.Query().Get("done") {
	case "", "open":
	case "all":
		all = true
	default:
		return invalid("invalid_request", "done must be open or all")
	}
	user, _ := CurrentUser(r.Context())
	secs, list, err := a.todos.ProjectTodos(r.Context(), user.ID, r.PathValue("id"), all)
	if err != nil {
		return todosError(err)
	}
	WriteJSON(w, http.StatusOK, projectTodos{Sections: secs, Todos: list})
	return nil
}

// allTodos is the answer to GET /api/todos.
type allTodos struct {
	Todos []todos.ListedTodo `json:"todos"`
}

// listAllTodos lists the todos of every project the user can open: their own
// and, unless shared=false, those shared with them.
func (a *api) listAllTodos(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	var recent bool
	switch q.Get("done") {
	case "", "open":
	case "recent":
		recent = true
	default:
		return invalid("invalid_request", "done must be open or recent")
	}
	shared := true
	switch q.Get("shared") {
	case "", "true":
	case "false":
		shared = false
	default:
		return invalid("invalid_request", "shared must be true or false")
	}
	user, _ := CurrentUser(r.Context())
	_, list, err := a.todos.AllTodos(r.Context(), user.ID, shared, recent)
	if err != nil {
		return err
	}
	WriteJSON(w, http.StatusOK, allTodos{Todos: list})
	return nil
}

func (a *api) createTodoSection(w http.ResponseWriter, r *http.Request) error {
	body, err := decodeFields(r, maxBodyBytes, invalid("invalid_request", "The request body is too large"))
	if err != nil {
		return err
	}
	bad := invalid("invalid_section", "A field has the wrong type")
	project, err := stringField(body, "projectId", bad)
	if err != nil {
		return err
	}
	title, err := stringField(body, "title", bad)
	if err != nil {
		return err
	}
	position, err := positionField(body)
	if err != nil {
		return err
	}
	if err := unknownFields(body, "invalid_section"); err != nil {
		return err
	}
	if project == nil || title == nil {
		return invalid("invalid_section", "projectId and title are required")
	}
	user, _ := CurrentUser(r.Context())
	sec, err := a.todos.CreateSection(r.Context(), user.ID, todos.NewSection{ProjectID: *project, Title: *title, Position: position})
	if err != nil {
		return todosError(err)
	}
	WriteJSON(w, http.StatusCreated, sec)
	return nil
}

func (a *api) updateTodoSection(w http.ResponseWriter, r *http.Request) error {
	body, err := decodeFields(r, maxBodyBytes, invalid("invalid_request", "The request body is too large"))
	if err != nil {
		return err
	}
	var p todos.SectionPatch
	if p.Title, err = stringField(body, "title", invalid("invalid_section", "title must be a string")); err != nil {
		return err
	}
	if p.Position, err = positionField(body); err != nil {
		return err
	}
	if err := unknownFields(body, "invalid_section"); err != nil {
		return err
	}
	user, _ := CurrentUser(r.Context())
	sec, err := a.todos.UpdateSection(r.Context(), user.ID, r.PathValue("id"), p)
	if err != nil {
		return todosError(err)
	}
	WriteJSON(w, http.StatusOK, sec)
	return nil
}

func (a *api) deleteTodoSection(w http.ResponseWriter, r *http.Request) error {
	user, _ := CurrentUser(r.Context())
	if _, err := a.todos.DeleteSection(r.Context(), user.ID, r.PathValue("id")); err != nil {
		return todosError(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// todoFields takes the fields of a todo shared by create and update from
// body.
func todoFields(body map[string]json.RawMessage) (todos.TodoPatch, error) {
	bad := invalid("invalid_todo", "A field has the wrong type")
	var p todos.TodoPatch
	var err error
	if p.Title, err = stringField(body, "title", bad); err != nil {
		return p, err
	}
	if raw, ok := body["description"]; ok {
		delete(body, "description")
		p.Description = raw
	}
	if p.Priority, err = stringField(body, "priority", bad); err != nil {
		return p, err
	}
	if p.Due, err = dueField(body, bad); err != nil {
		return p, err
	}
	var done *bool
	if ok, err := field(body, "done", &done, bad); err != nil {
		return p, err
	} else if ok && done == nil {
		return p, bad
	}
	p.Done = done
	if p.ProjectID, err = stringField(body, "projectId", bad); err != nil {
		return p, err
	}
	if p.SectionID, err = nullableField[string](body, "sectionId", bad); err != nil {
		return p, err
	}
	if p.ParentID, err = nullableField[string](body, "parentId", bad); err != nil {
		return p, err
	}
	if p.Position, err = positionField(body); err != nil {
		return p, err
	}
	return p, nil
}

// dueField takes the due date from body: missing, null or an object whose
// time and timeZone may be missing or null.
func dueField(body map[string]json.RawMessage, bad error) (**todos.Due, error) {
	raw, ok := body["due"]
	if !ok {
		return nil, nil
	}
	delete(body, "due")
	var due *todos.Due
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&due); err != nil {
		return nil, bad
	}
	return &due, nil
}

func (a *api) createTodo(w http.ResponseWriter, r *http.Request) error {
	body, err := decodeFields(r, maxTodoBytes, todosError(notes.ErrInvalidDocument))
	if err != nil {
		return err
	}
	p, err := todoFields(body)
	if err != nil {
		return err
	}
	if err := unknownFields(body, "invalid_todo"); err != nil {
		return err
	}
	if p.ProjectID == nil || p.Title == nil {
		return invalid("invalid_todo", "projectId and title are required")
	}
	n := todos.NewTodo{ProjectID: *p.ProjectID, Title: *p.Title, Description: p.Description, Position: p.Position}
	if p.SectionID != nil {
		n.SectionID = *p.SectionID
	}
	if p.ParentID != nil {
		n.ParentID = *p.ParentID
	}
	if p.Priority != nil {
		if *p.Priority == "" {
			return todosError(todos.ErrInvalidTodo)
		}
		n.Priority = *p.Priority
	}
	if p.Due != nil {
		n.Due = *p.Due
	}
	if p.Done != nil {
		n.Done = *p.Done
	}
	user, _ := CurrentUser(r.Context())
	created, err := a.todos.CreateTodo(r.Context(), user.ID, n)
	if err != nil {
		return todosError(err)
	}
	WriteJSON(w, http.StatusCreated, created)
	return nil
}

func (a *api) getTodo(w http.ResponseWriter, r *http.Request) error {
	user, _ := CurrentUser(r.Context())
	t, err := a.todos.Todo(r.Context(), user.ID, r.PathValue("id"))
	if err != nil {
		return todosError(err)
	}
	WriteJSON(w, http.StatusOK, t)
	return nil
}

// savedTodo is the answer to a PATCH of a todo: the todo and every other todo
// whose version went up through the change.
type savedTodo struct {
	Todo    todos.Todo   `json:"todo"`
	Changed []todos.Todo `json:"changed"`
}

func (a *api) updateTodo(w http.ResponseWriter, r *http.Request) error {
	body, err := decodeFields(r, maxTodoBytes, todosError(notes.ErrInvalidDocument))
	if err != nil {
		return err
	}
	var version *int
	if ok, err := field(body, "version", &version, invalid("invalid_request", "version must be an integer")); err != nil {
		return err
	} else if !ok || version == nil {
		return invalid("invalid_request", "The version the change is based on is required")
	}
	p, err := todoFields(body)
	if err != nil {
		return err
	}
	if err := unknownFields(body, "invalid_todo"); err != nil {
		return err
	}
	p.Version = *version
	user, _ := CurrentUser(r.Context())
	t, changed, err := a.todos.UpdateTodo(r.Context(), user.ID, r.PathValue("id"), p)
	if err != nil {
		return todosError(err)
	}
	WriteJSON(w, http.StatusOK, savedTodo{Todo: t, Changed: changed})
	return nil
}

func (a *api) deleteTodo(w http.ResponseWriter, r *http.Request) error {
	user, _ := CurrentUser(r.Context())
	if err := a.todos.DeleteTodo(r.Context(), user.ID, r.PathValue("id")); err != nil {
		return todosError(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
