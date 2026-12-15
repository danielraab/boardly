package caldav

import (
	"errors"
	"net/http"

	"boardly/internal/notes"
)

// putNote answers PUT into a note collection.
func (q *request) putNote(c collection) error {
	href := resourceHref(q.p.UserID, c.id, q.t.name)
	if !c.canEdit {
		return needPrivileges(href, "write-content")
	}
	body, err := q.readBody()
	if err != nil {
		return err
	}
	in, err := parseJournal(body)
	if err != nil {
		return err
	}
	in.Origin = q.h.Origin
	inScope := func(id string) bool {
		_, err := q.h.Notes.DavCollection(q.ctx, q.noteScope(), id)
		return err == nil
	}
	check := func(current *notes.DavNote) error {
		tag := ""
		if current != nil {
			tag = noteETag(*current)
		}
		return checkConditions(q.r, tag)
	}
	created, err := q.h.Notes.DavPut(q.ctx, q.p.UserID, c.note, q.t.name, in, inScope, check)
	var conflict *notes.UIDConflictError
	switch {
	case errors.As(err, &conflict):
		return noUIDConflict("")
	case errors.Is(err, notes.ErrReadOnly):
		priv := "write-content"
		if !c.bind {
			priv = "bind"
		}
		return needPrivileges(href, priv)
	case errors.Is(err, notes.ErrInvalidDocument):
		return errMaxResourceSize
	case errors.Is(err, notes.ErrInvalidTitle), errors.Is(err, notes.ErrInvalidColor),
		errors.Is(err, notes.ErrInvalidJournal), errors.Is(err, notes.ErrInvalidDavName):
		return errValidObject
	case errors.Is(err, notes.ErrNotFound):
		return errConflict
	case err != nil:
		return err
	}
	q.written(created, href)
	return nil
}

// deleteNote answers DELETE of a note.
func (q *request) deleteNote(c collection, r resource) error {
	href := resourceHref(q.p.UserID, c.id, r.name)
	err := q.h.Notes.DavDelete(q.ctx, q.p.UserID, c.note, r.name, func(current *notes.DavNote) error {
		return checkConditions(q.r, noteETag(*current))
	})
	switch {
	case errors.Is(err, notes.ErrNotFound):
		return errNotFound
	case errors.Is(err, notes.ErrReadOnly):
		return needPrivileges(href, "unbind")
	case err != nil:
		return err
	}
	q.w.WriteHeader(http.StatusNoContent)
	return nil
}

// moveNote answers MOVE of a note to another note collection.
func (q *request) moveNote(from, to collection, name string, overwrite bool) error {
	src := resourceHref(q.p.UserID, from.id, q.t.name)
	created, err := q.h.Notes.DavMove(q.ctx, q.p.UserID, from.note, q.t.name, to.note, name, overwrite,
		func(current *notes.DavNote) error { return checkConditions(q.r, noteETag(*current)) })
	switch {
	case errors.Is(err, notes.ErrDestinationExists):
		return errPreconditionFailed
	case errors.Is(err, notes.ErrReadOnly):
		return needPrivileges(src, "unbind")
	case errors.Is(err, notes.ErrInvalidDavName):
		return errForbidden
	case errors.Is(err, notes.ErrNotFound):
		return errNotFound
	case err != nil:
		return err
	}
	q.moved(created, resourceHref(q.p.UserID, to.id, name))
	return nil
}

// mkcategory creates a category for MKCALENDAR of a VJOURNAL collection: at
// the top level for the note scope all, or below the token's root category.
func (q *request) mkcategory(title string, color *string) error {
	sc := q.noteScope()
	var parent *string
	switch sc.Mode {
	case notes.ScopeAll:
	case notes.ScopeCategory:
		parent = &sc.CategoryID
	default:
		return needPrivileges(collectionHref(q.p.UserID, q.t.collection), "bind")
	}
	if len([]rune(title)) > notes.MaxCategoryTitle {
		return errValidCalendarData
	}
	c, err := q.h.Notes.CreateCategory(q.ctx, q.p.UserID, notes.NewCategory{Title: title, Color: color, ParentID: parent})
	if errors.Is(err, notes.ErrInvalidTitle) || errors.Is(err, notes.ErrInvalidParent) {
		return errValidCalendarData
	}
	if err != nil {
		return err
	}
	q.calendarCreated(c.ID)
	return nil
}
