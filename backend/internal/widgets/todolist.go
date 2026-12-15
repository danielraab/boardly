package widgets

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"boardly/internal/dashboards"
	"boardly/internal/todos"
)

// KindTodoList shows the open todos of one of the owner's todo projects, or
// of one shared with them.
const KindTodoList = "todo_list"

// Sorts of a todo list.
const (
	todoSortManual   = "manual"
	todoSortDue      = "due"
	todoSortPriority = "priority"
	todoSortCreated  = "created"
)

// maxTodoCount bounds the number of rows of a todo list.
const maxTodoCount = 100

type todoListConfig struct {
	ProjectID          string  `json:"projectId"`
	IncludeSubprojects bool    `json:"includeSubprojects"`
	Sort               string  `json:"sort"`
	Count              int     `json:"count"`
	Title              *string `json:"title"`
	Size               Size    `json:"size"`
	ShowIfPublic       bool    `json:"showIfPublic"`
}

// listedTodo is what a visitor gets of a shown todo: only what its row
// shows. Depth is 0 for a top-level todo, and ProjectTitle is only set when
// the list includes subprojects.
type listedTodo struct {
	Depth        int        `json:"depth"`
	Title        string     `json:"title"`
	Priority     string     `json:"priority"`
	Due          *todos.Due `json:"due"`
	ProjectTitle *string    `json:"projectTitle,omitempty"`
}

// ownerListedTodo adds what the owner needs to open and tick off the todo.
type ownerListedTodo struct {
	ID        string `json:"id"`
	ProjectID string `json:"projectId"`
	listedTodo
	HasDescription bool `json:"hasDescription"`
	Version        int  `json:"version"`
	// CanComplete is whether the owner's level on the project allows ticking
	// the todo off.
	CanComplete bool `json:"canComplete"`
	// Recurring is whether the todo repeats in a CalDAV client, which
	// keeps the owner from ticking it off here.
	Recurring bool `json:"recurring"`
}

type todoListData struct {
	Todos []listedTodo `json:"todos"`
}

type ownerTodoListData struct {
	Todos []ownerListedTodo `json:"todos"`
}

// TodoList returns the todo list kind. Like the note list's category, its
// project doesn't have to exist when the layout is saved. Whether the owner
// may read the project is checked on every lookup.
func TodoList(store *todos.Store) dashboards.Kind {
	return dashboards.Kind{
		Normalize: func(_ context.Context, _ string, raw json.RawMessage) (json.RawMessage, error) {
			var c todoListConfig
			if err := decodeConfig(raw, &c); err != nil {
				return nil, err
			}
			if c.ProjectID == "" || len(c.ProjectID) > maxIDLength {
				return nil, fmt.Errorf("%w: invalid project", dashboards.ErrInvalidLayout)
			}
			switch c.Sort {
			case todoSortManual, todoSortDue, todoSortPriority, todoSortCreated:
			default:
				return nil, fmt.Errorf("%w: sort must be manual, due, priority or created", dashboards.ErrInvalidLayout)
			}
			if c.Count < 1 || c.Count > maxTodoCount {
				return nil, fmt.Errorf("%w: count must be 1 to %d", dashboards.ErrInvalidLayout, maxTodoCount)
			}
			if !c.Size.valid() {
				return nil, fmt.Errorf("%w: size must be S, M or L", dashboards.ErrInvalidLayout)
			}
			var err error
			if c.Title, err = normalizeTitle(c.Title); err != nil {
				return nil, err
			}
			return json.Marshal(c)
		},
		Resolve: func(ctx context.Context, viewer dashboards.Viewer, raw json.RawMessage) (any, bool, error) {
			var c todoListConfig
			if err := json.Unmarshal(raw, &c); err != nil {
				return nil, false, err
			}
			if !viewer.IsOwner && !c.ShowIfPublic {
				return nil, false, nil
			}
			projects, open, err := store.OpenTodos(ctx, viewer.OwnerID, c.ProjectID, c.IncludeSubprojects)
			if errors.Is(err, todos.ErrNotFound) {
				if viewer.IsOwner {
					return missingFolder, true, nil
				}
				return nil, false, nil
			}
			if err != nil {
				return nil, false, err
			}
			rows := listTodos(projects, open, c.Sort, c.Count)
			byProject := make(map[string]todos.ListedProject, len(projects))
			for _, p := range projects {
				byProject[p.ID] = p
			}
			visitor := make([]listedTodo, len(rows))
			owned := make([]ownerListedTodo, len(rows))
			for i, r := range rows {
				p := byProject[r.ProjectID]
				visitor[i] = listedTodo{Depth: r.depth, Title: r.Title, Priority: r.Priority, Due: r.Due}
				if c.IncludeSubprojects {
					title := p.Title
					visitor[i].ProjectTitle = &title
				}
				owned[i] = ownerListedTodo{ID: r.ID, ProjectID: r.ProjectID, listedTodo: visitor[i],
					HasDescription: r.Description != nil, Version: r.Version, CanComplete: p.Level.CanEdit(), Recurring: r.Recurring}
			}
			if !viewer.IsOwner {
				return todoListData{Todos: visitor}, true, nil
			}
			return ownerTodoListData{Todos: owned}, true, nil
		},
	}
}

// todoRow is a todo of a list in the order it is shown, with its depth.
type todoRow struct {
	todos.ListedTodo
	depth int
}

// listTodos builds the trees of the open todos, sorts the siblings at every
// level by order, flattens them depth first and keeps the first count rows.
// A done todo has no open subtask, so the parent of every open subtask is
// there too; a subtask whose parent is missing anyway is left out.
func listTodos(projects []todos.ListedProject, open []todos.ListedTodo, order string, count int) []todoRow {
	projectOrder := make(map[string]int, len(projects))
	for i, p := range projects {
		projectOrder[p.ID] = i
	}
	children := map[string][]todos.ListedTodo{}
	var top []todos.ListedTodo
	for _, t := range open {
		if t.ParentID == nil {
			top = append(top, t)
		} else {
			children[*t.ParentID] = append(children[*t.ParentID], t)
		}
	}
	compare := todoCompare(order, projectOrder)
	rows := make([]todoRow, 0, min(count, len(open)))
	var walk func(level []todos.ListedTodo, depth int)
	walk = func(level []todos.ListedTodo, depth int) {
		slices.SortFunc(level, compare)
		for _, t := range level {
			if len(rows) == count {
				return
			}
			rows = append(rows, todoRow{ListedTodo: t, depth: depth})
			walk(children[t.ID], depth+1)
		}
	}
	walk(top, 0)
	return rows
}

var priorityRank = map[string]int{
	todos.PriorityUrgent: 0, todos.PriorityHigh: 1, todos.PriorityNormal: 2, todos.PriorityLow: 3,
}

// todoCompare returns the order of siblings for a sort, with ties broken by
// position, then ID.
func todoCompare(order string, projectOrder map[string]int) func(a, b todos.ListedTodo) int {
	tie := func(a, b todos.ListedTodo) int {
		return cmp.Or(cmp.Compare(a.Position, b.Position), cmp.Compare(a.ID, b.ID))
	}
	switch order {
	case todoSortDue:
		return func(a, b todos.ListedTodo) int {
			return cmp.Or(compareDue(a.Due, b.Due), tie(a, b))
		}
	case todoSortPriority:
		return func(a, b todos.ListedTodo) int {
			return cmp.Or(cmp.Compare(priorityRank[a.Priority], priorityRank[b.Priority]), compareDue(a.Due, b.Due), tie(a, b))
		}
	case todoSortCreated:
		return func(a, b todos.ListedTodo) int {
			return cmp.Or(b.CreatedAt.Compare(a.CreatedAt), tie(a, b))
		}
	}
	return func(a, b todos.ListedTodo) int {
		return cmp.Or(
			cmp.Compare(projectOrder[a.ProjectID], projectOrder[b.ProjectID]),
			cmp.Compare(a.SectionPosition, b.SectionPosition),
			tie(a, b))
	}
}

// compareDue orders due dates earliest first, and todos without one last.
func compareDue(a, b *todos.Due) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return 1
	case b == nil:
		return -1
	}
	return dueTime(a).Compare(dueTime(b))
}

// dueTime is the moment a due date stands for when sorting: a date-only one
// at the start of its day and a floating time at its time, both in the
// server's zone, and a time with a zone in that zone.
func dueTime(d *todos.Due) time.Time {
	loc := time.Local
	if d.TimeZone != nil {
		if l, err := time.LoadLocation(*d.TimeZone); err == nil {
			loc = l
		}
	}
	clock := "00:00"
	if d.Time != nil {
		clock = *d.Time
	}
	t, err := time.ParseInLocation("2006-01-02 15:04", d.Date+" "+clock, loc)
	if err != nil {
		return time.Time{}
	}
	return t
}
