package notes

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"boardly/internal/attachments"
	"boardly/internal/db"
)

// The store's side of CalDAV for notes (see the caldav-notes spec): note
// categories, "Notes" and "Shared notes" as collections, notes as resources
// named by their dav_name, and the changes since a revision. What a
// collection holds depends on the viewer, so revisions and tombstones carry
// the viewer where it matters (see migration 0041).

// Fixed collection IDs. Category IDs are UUIDs, so they can't clash.
const (
	DavNotesID       = "notes"
	DavSharedNotesID = "shared-notes"
)

// MaxDavName bounds a note's UID and resource name, in characters.
const MaxDavName = 255

// DavTombstoneAge is how long removed resources are remembered for sync.
const DavTombstoneAge = 30 * 24 * time.Hour

// Errors of the CalDAV operations.
var (
	// ErrReadOnly means a write the viewer has no right to.
	ErrReadOnly = errors.New("no right to write")
	// ErrDestinationExists means a move onto an existing resource without
	// overwriting.
	ErrDestinationExists = errors.New("destination exists")
	// ErrInvalidJournal means a journal start that isn't valid.
	ErrInvalidJournal = errors.New("invalid journal start")
	// ErrInvalidDavName means a UID or resource name that is empty, too
	// long or has line breaks.
	ErrInvalidDavName = errors.New("invalid uid or resource name")
)

// UIDConflictError means a new resource whose UID another note of the owner
// already has, which the write can't move.
type UIDConflictError struct{}

func (e *UIDConflictError) Error() string { return "uid conflict" }

// JournalStart is the start of a journal: a date with an optional time and
// time zone, in the shape of a todo's due date.
type JournalStart struct {
	Date     string  `json:"date"`
	Time     *string `json:"time"`
	TimeZone *string `json:"timeZone"`
}

var clockRe = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

// CheckJournalStart returns ErrInvalidJournal unless j is nil or a valid
// journal start, with the rules of a todo's due date.
func CheckJournalStart(j *JournalStart) error {
	if j == nil {
		return nil
	}
	if _, err := time.Parse(time.DateOnly, j.Date); err != nil || len(j.Date) != len(time.DateOnly) {
		return ErrInvalidJournal
	}
	if j.Time != nil && !clockRe.MatchString(*j.Time) {
		return ErrInvalidJournal
	}
	if z := j.TimeZone; z != nil {
		if j.Time == nil || *z == "" || *z == "Local" || strings.Contains(*z, "..") {
			return ErrInvalidJournal
		}
		if _, err := time.LoadLocation(*z); err != nil {
			return ErrInvalidJournal
		}
	}
	return nil
}

func journalColumns(j *JournalStart) (date, clock, zone *string) {
	if j == nil {
		return nil, nil, nil
	}
	return &j.Date, j.Time, j.TimeZone
}

func validDavName(s string) bool {
	return s != "" && utf8.RuneCountInString(s) <= MaxDavName && !strings.ContainsAny(s, "\r\n")
}

// DavCollection is a note collection as one viewer sees it.
type DavCollection struct {
	// ID is the category's ID, DavNotesID or DavSharedNotesID.
	ID string
	// CategoryID is the category, nil for "Notes" and "Shared notes".
	CategoryID *string
	// OwnerID owns the category and its notes; the viewer for "Notes" and
	// "Shared notes".
	OwnerID string
	// DisplayName is the titles of the category and its ancestors within the
	// scope or the share, from the top, joined with " / ", and the owner's
	// name for a category of someone else.
	DisplayName string
	Color       *string
	// Order is the collection's place among the note collections.
	Order int
	// Level is the viewer's level on the category: LevelOwner, LevelEdit or
	// LevelRead. "Shared notes" has LevelRead, and its notes their own.
	Level Level
	// CTag is the highest revision of what the collection returns for the
	// viewer; Pruned the highest revision of its removed tombstones, or of
	// the viewer's last share change for collections of others.
	CTag   int64
	Pruned int64
	// key is the collection's ID in note_dav_tombstones.
	key string
}

// Shared reports whether the collection holds notes of others.
func (c DavCollection) Shared() bool { return c.ID == DavSharedNotesID || c.Level != LevelOwner }

// DavNote is a note as a resource of a collection, for one viewer.
type DavNote struct {
	Viewed
	UID     string
	DavName string
	// Name is the resource name in the collection it was read from:
	// DavName, or "<id>.ics" in "Shared notes".
	Name      string
	ICalExtra *string
	// Revision is the note's revision for the viewer: the higher of the
	// note's and the viewer's flags'. It is the resource's ETag.
	Revision int64
	Journal  *JournalStart
}

// davColumns follow viewColumns in the queries of DavNote.
const davColumns = `, notes.uid, notes.dav_name, notes.ical_extra, notes.dav_revision, COALESCE(f.dav_revision, 0),
	notes.journal_date, notes.journal_time, notes.journal_tz`

func davNoteQuery(viewerID, cond string, args ...any) (string, []any) {
	all := append(sharedCategoriesArgs(viewerID), viewerID, viewerID, viewerID)
	return sharedCategoriesCTE + `SELECT ` + qualifiedNoteColumns + `, ` + viewColumns + davColumns +
			` FROM notes ` + viewJoins + ` WHERE ` + cond,
		append(all, args...)
}

func scanDavNote(row interface{ Scan(...any) error }, viewerID string) (DavNote, bool, error) {
	var d DavNote
	var noteRev, flagRev int64
	var date, clock, zone *string
	v, ok, err := scanViewed(row, viewerID, &d.UID, &d.DavName, &d.ICalExtra, &noteRev, &flagRev, &date, &clock, &zone)
	if err != nil || !ok {
		return DavNote{}, ok, err
	}
	d.Viewed = v
	d.Name = d.DavName
	d.Revision = max(noteRev, flagRev)
	if date != nil {
		d.Journal = &JournalStart{Date: *date, Time: clock, TimeZone: zone}
	}
	return d, true, nil
}

func davNotesWhere(ctx context.Context, q db.Querier, viewerID, cond string, args ...any) ([]DavNote, error) {
	query, all := davNoteQuery(viewerID, cond, args...)
	rows, err := q.QueryContext(ctx, query, all...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DavNote{}
	for rows.Next() {
		d, ok, err := scanDavNote(rows, viewerID)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, d)
		}
	}
	return out, rows.Err()
}

// collectionCond is the condition of the notes a collection holds before
// the archived ones and, for "Shared notes", those in a category the viewer
// can see are left out.
func collectionCond(viewerID string, c DavCollection) (string, []any) {
	switch c.ID {
	case DavNotesID:
		return `notes.user_id = ? AND notes.category_id IS NULL`, []any{viewerID}
	case DavSharedNotesID:
		return `notes.user_id <> ? AND notes.id IN (SELECT s.note_id FROM shares s WHERE s.note_id IS NOT NULL AND ` + viewerShare + `)`,
			[]any{viewerID, viewerID, viewerID}
	}
	return `notes.category_id = ?`, []any{c.ID}
}

// collectionNotes returns the notes of a collection for the viewer, in no
// particular order, with Name set. extra narrows them down further.
func collectionNotes(ctx context.Context, q db.Querier, viewerID string, c DavCollection, extra string, args ...any) ([]DavNote, error) {
	cond, all := collectionCond(viewerID, c)
	if extra != "" {
		cond += ` AND ` + extra
		all = append(all, args...)
	}
	list, err := davNotesWhere(ctx, q, viewerID, cond, all...)
	if err != nil {
		return nil, err
	}
	out := list[:0]
	for _, n := range list {
		if n.Archived {
			continue
		}
		if c.ID == DavSharedNotesID {
			// A note in a category the viewer can see is there, not here.
			if n.CategoryID != nil {
				continue
			}
			n.Name = n.ID + ".ics"
		} else if c.CategoryID != nil && (n.CategoryID == nil || *n.CategoryID != *c.CategoryID) {
			continue
		}
		out = append(out, n)
	}
	return out, nil
}

// DavCollections returns the note collections of the scope in their order:
// the own categories in a depth-first walk with siblings by title, the
// shared ones likewise, "Notes" and "Shared notes".
func (s *Store) DavCollections(ctx context.Context, sc Scope) ([]DavCollection, error) {
	out := []DavCollection{}
	if sc.Mode != ScopeAll && sc.Mode != ScopeCategory {
		return out, nil
	}
	own, err := s.Categories(ctx, sc.UserID)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]Category, len(own))
	for _, c := range own {
		byID[c.ID] = c
	}
	inScope := map[string]bool{}
	for _, c := range own {
		if sc.Mode == ScopeAll {
			inScope[c.ID] = true
			continue
		}
		for id := c.ID; ; {
			if id == sc.CategoryID {
				inScope[c.ID] = true
				break
			}
			p := byID[id].ParentID
			if p == nil {
				break
			}
			id = *p
		}
	}
	type entry struct {
		c     Category
		owner *Person
		level Level
	}
	var entries []entry
	var walk func(list []Category, parent func(Category) *string, in func(string) bool, add func(Category))
	walk = func(list []Category, parent func(Category) *string, in func(string) bool, add func(Category)) {
		children := map[string][]Category{}
		var roots []Category
		for _, c := range list {
			if !in(c.ID) {
				continue
			}
			if p := parent(c); p != nil && in(*p) {
				children[*p] = append(children[*p], c)
			} else {
				roots = append(roots, c)
			}
		}
		// Categories have no position: siblings go by title.
		byTitle := func(a, b Category) int {
			if n := cmp.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)); n != 0 {
				return n
			}
			return cmp.Compare(a.ID, b.ID)
		}
		var visit func(c Category)
		visit = func(c Category) {
			add(c)
			kids := children[c.ID]
			slices.SortFunc(kids, byTitle)
			for _, k := range kids {
				visit(k)
			}
		}
		slices.SortFunc(roots, byTitle)
		for _, r := range roots {
			visit(r)
		}
	}
	paths := map[string][]string{}
	pathOf := func(c Category, parent *string) []string {
		var base []string
		if parent != nil {
			base = paths[*parent]
		}
		p := append(slices.Clip(base), c.Title)
		paths[c.ID] = p
		return p
	}
	walk(own, func(c Category) *string { return c.ParentID }, func(id string) bool { return inScope[id] }, func(c Category) {
		parent := c.ParentID
		if parent != nil && !inScope[*parent] {
			parent = nil
		}
		pathOf(c, parent)
		entries = append(entries, entry{c: c, level: LevelOwner})
	})
	var shared []SharedCategory
	if sc.IncludeShared {
		if shared, err = s.SharedCategories(ctx, sc.UserID); err != nil {
			return nil, err
		}
		sharedByID := map[string]SharedCategory{}
		list := make([]Category, len(shared))
		for i, c := range shared {
			sharedByID[c.ID], list[i] = c, c.Category
		}
		walk(list, func(c Category) *string { return c.ParentID }, func(id string) bool { _, ok := sharedByID[id]; return ok }, func(c Category) {
			pathOf(c, c.ParentID)
			sc := sharedByID[c.ID]
			owner := sc.Owner
			entries = append(entries, entry{c: c, owner: &owner, level: sc.Level})
		})
	}
	shareRev, err := shareRevision(ctx, s.DB, sc.UserID)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		name := strings.Join(paths[e.c.ID], " / ")
		owner := sc.UserID
		if e.owner != nil {
			name += " (" + personName(*e.owner) + ")"
			owner = e.owner.ID
		}
		id := e.c.ID
		out = append(out, DavCollection{
			ID: id, CategoryID: &id, OwnerID: owner, DisplayName: name, Color: e.c.Color,
			Order: len(out), Level: e.level, key: id,
		})
	}
	if sc.Mode == ScopeAll {
		out = append(out, DavCollection{ID: DavNotesID, OwnerID: sc.UserID, DisplayName: "Notes", Order: len(out),
			Level: LevelOwner, key: "notes:" + sc.UserID})
	}
	if sc.IncludeShared {
		out = append(out, DavCollection{ID: DavSharedNotesID, OwnerID: sc.UserID, DisplayName: "Shared notes", Order: len(out),
			Level: LevelRead, key: "shared-notes:" + sc.UserID})
	}
	for i := range out {
		if err := s.collectionRevisions(ctx, sc.UserID, &out[i], byID, shareRev); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func personName(p Person) string {
	if p.Name != nil && strings.TrimSpace(*p.Name) != "" {
		return *p.Name
	}
	return p.Slug
}

func shareRevision(ctx context.Context, q db.Querier, userID string) (int64, error) {
	var rev int64
	err := q.QueryRowContext(ctx, `SELECT notes_dav_share_revision FROM users WHERE id = ?`, userID).Scan(&rev)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return rev, err
}

// collectionRevisions sets the CTag and Pruned of c for the viewer: the
// highest revision of the category and its ancestors (its name), its notes
// and its tombstones, and for collections of others the viewer's share
// revision, which also invalidates older tokens.
func (s *Store) collectionRevisions(ctx context.Context, viewerID string, c *DavCollection, own map[string]Category, shareRev int64) error {
	list, err := collectionNotes(ctx, s.DB, viewerID, *c, "")
	if err != nil {
		return err
	}
	ctag := int64(0)
	for _, n := range list {
		ctag = max(ctag, n.Revision)
	}
	var tombs, pruned int64
	if err := s.DB.QueryRowContext(ctx,
		`SELECT COALESCE((SELECT MAX(revision) FROM note_dav_tombstones WHERE collection_id = ?1 AND (viewer_id IS NULL OR viewer_id = ?2)), 0),
		        COALESCE((SELECT revision FROM note_dav_pruned WHERE collection_id = ?1), 0)`, c.key, viewerID,
	).Scan(&tombs, &pruned); err != nil {
		return err
	}
	ctag = max(ctag, tombs)
	if c.CategoryID != nil {
		// The category and its ancestors: their titles are in the name.
		var rev int64
		if err := s.DB.QueryRowContext(ctx,
			`WITH RECURSIVE up (id, parent_id, rev) AS (
				SELECT id, parent_id, dav_revision FROM note_categories WHERE id = ?
				UNION ALL SELECT c.id, c.parent_id, c.dav_revision FROM note_categories c JOIN up ON c.id = up.parent_id
			 ) SELECT COALESCE(MAX(rev), 0) FROM up`, *c.CategoryID,
		).Scan(&rev); err != nil {
			return err
		}
		ctag = max(ctag, rev)
	}
	if c.Shared() {
		ctag = max(ctag, shareRev)
		pruned = max(pruned, shareRev)
	}
	c.CTag, c.Pruned = ctag, pruned
	return nil
}

// DavCollection returns the note collection id of the scope, or ErrNotFound.
func (s *Store) DavCollection(ctx context.Context, sc Scope, id string) (DavCollection, error) {
	all, err := s.DavCollections(ctx, sc)
	if err != nil {
		return DavCollection{}, err
	}
	for _, c := range all {
		if c.ID == id {
			return c, nil
		}
	}
	return DavCollection{}, ErrNotFound
}

// DavNotes returns the notes of a collection, oldest first. It doesn't check
// the scope: the caller resolved the collection.
func (s *Store) DavNotes(ctx context.Context, viewerID string, c DavCollection) ([]DavNote, error) {
	list, err := collectionNotes(ctx, s.DB, viewerID, c, "")
	if err != nil {
		return nil, err
	}
	slices.SortFunc(list, func(a, b DavNote) int {
		if n := a.CreatedAt.Compare(b.CreatedAt); n != 0 {
			return n
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return list, nil
}

// DavNote returns the note of a collection with the resource name, or
// ErrNotFound.
func (s *Store) DavNote(ctx context.Context, viewerID string, c DavCollection, name string) (DavNote, error) {
	return davNoteByName(ctx, s.DB, viewerID, c, name)
}

func davNoteByName(ctx context.Context, q db.Querier, viewerID string, c DavCollection, name string) (DavNote, error) {
	var list []DavNote
	var err error
	if c.ID == DavSharedNotesID {
		id, ok := strings.CutSuffix(name, ".ics")
		if !ok {
			return DavNote{}, ErrNotFound
		}
		list, err = collectionNotes(ctx, q, viewerID, c, `notes.id = ?`, id)
	} else {
		list, err = collectionNotes(ctx, q, viewerID, c, `notes.dav_name = ?`, name)
	}
	if err != nil {
		return DavNote{}, err
	}
	if len(list) == 0 {
		return DavNote{}, ErrNotFound
	}
	return list[0], nil
}

// DavChanges returns the notes of a collection changed after the revision
// since, and the names of the resources removed after it that aren't there
// again.
func (s *Store) DavChanges(ctx context.Context, viewerID string, c DavCollection, since int64) ([]DavNote, []string, error) {
	list, err := s.DavNotes(ctx, viewerID, c)
	if err != nil {
		return nil, nil, err
	}
	present := map[string]bool{}
	changed := []DavNote{}
	for _, n := range list {
		present[n.Name] = true
		if n.Revision > since {
			changed = append(changed, n)
		}
	}
	slices.SortStableFunc(changed, func(a, b DavNote) int { return cmp.Compare(a.Revision, b.Revision) })
	rows, err := s.DB.QueryContext(ctx,
		`SELECT dav_name FROM note_dav_tombstones
		 WHERE collection_id = ? AND (viewer_id IS NULL OR viewer_id = ?) AND revision > ?
		 GROUP BY dav_name ORDER BY MAX(revision)`, c.key, viewerID, since)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	removed := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, nil, err
		}
		if !present[name] {
			removed = append(removed, name)
		}
	}
	return changed, removed, rows.Err()
}

// DavNoteInput is a note as a CalDAV client sent it.
type DavNoteInput struct {
	UID string
	// Title is the SUMMARY; nil or empty is no title.
	Title *string
	// Description is the DESCRIPTION as Markdown, nil when it is missing.
	Description *string
	// Location is the trailing location from GEO and LOCATION, nil for none.
	Location *Block
	// Color is the note colour; nil is none, unless KeepColor.
	Color     *string
	KeepColor bool
	// Pinned is the viewer's pinned flag, nil to leave it.
	Pinned  *bool
	Journal *JournalStart
	// Extra is the calendar data stored as received.
	Extra *string
	// Origin is the start of attachment URLs in the Markdown.
	Origin string
}

// DavDescription is a note's DESCRIPTION: its content without the trailing
// location as Markdown, with attachments as links that start with origin.
// The second result is the trailing location.
func DavDescription(n Note, origin string) (string, *Block) {
	body, loc, ids := SplitMemoTail(n.Content)
	return ToMarkdown(JoinMemoTail(body, nil, ids), NoteMarkdownAttachments(origin, n)), loc
}

// davContent is the content a write gives the note current (nil for a new
// one): the description read as in "Content replaced from Markdown", unless
// it is the current one, followed by the location.
func davContent(current *Note, in DavNoteInput, att *MarkdownAttachments) Doc {
	old := EmptyDoc()
	desc := ""
	if current != nil {
		body, _, ids := SplitMemoTail(current.Content)
		old = JoinMemoTail(body, nil, ids)
		desc, _ = DavDescription(*current, att.Origin)
	}
	text := ""
	if in.Description != nil {
		text = *in.Description
	}
	doc := old
	if current == nil || text != desc {
		if strings.TrimSpace(text) == "" {
			doc = EmptyDoc()
		} else {
			doc = ReplaceContentFromMarkdown(old, text, att)
		}
	}
	body, loc, ids := SplitMemoTail(doc)
	if loc != nil {
		// A location the text ends with stays text, before the attachments.
		body = JoinMemoTail(body, loc, nil)
	}
	return JoinMemoTail(body, in.Location, ids)
}

// checkBind returns ErrReadOnly unless the viewer may add notes to the
// collection c.
func (s *Store) checkBind(ctx context.Context, q db.Querier, viewerID string, c DavCollection) error {
	switch {
	case c.ID == DavSharedNotesID:
		return ErrReadOnly
	case c.CategoryID == nil:
		return nil
	}
	a, err := categoryAccess(ctx, q, viewerID, *c.CategoryID)
	if errors.Is(err, ErrNotFound) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if !a.Level.CanEdit() {
		return ErrReadOnly
	}
	return nil
}

// checkMove returns ErrReadOnly unless the viewer may move the note id to
// the collection c: they may change its category, as on the web, and c is a
// category of the note's owner they can edit, or "Notes" for their own
// note.
func checkMove(ctx context.Context, q db.Querier, viewerID, id string, c DavCollection) error {
	a, err := access(ctx, q, viewerID, id)
	if err != nil {
		return err
	}
	if !a.CanChangeCategory() {
		return ErrReadOnly
	}
	switch {
	case c.ID == DavSharedNotesID:
		return ErrReadOnly
	case c.CategoryID == nil:
		if a.OwnerID != viewerID {
			return ErrReadOnly
		}
		return nil
	}
	to, err := categoryAccess(ctx, q, viewerID, *c.CategoryID)
	if errors.Is(err, ErrNotFound) {
		return ErrReadOnly
	}
	if err != nil {
		return err
	}
	if to.OwnerID != a.OwnerID || !to.Level.CanEdit() {
		return ErrReadOnly
	}
	return nil
}

// DavPut creates or replaces the note with the resource name in a
// collection, or moves the owner's note with the same UID there. inScope
// reports whether the viewer's scope holds a collection. check gets the
// current note of the resource, nil when there is none, and can stop the
// write with an error of its own. It reports whether the resource was
// created. Errors are ErrNotFound, ErrReadOnly, ErrInvalidTitle,
// ErrInvalidColor, ErrInvalidDocument, ErrInvalidJournal, ErrInvalidDavName,
// *UIDConflictError and check's.
func (s *Store) DavPut(ctx context.Context, viewerID string, c DavCollection, name string, in DavNoteInput,
	inScope func(collectionID string) bool, check func(current *DavNote) error,
) (bool, error) {
	title, err := normalizeNoteTitle(in.Title)
	if err != nil {
		return false, err
	}
	if err := checkColor(in.Color); err != nil {
		return false, err
	}
	if err := CheckJournalStart(in.Journal); err != nil {
		return false, err
	}
	if !validDavName(in.UID) || !validDavName(name) {
		return false, ErrInvalidDavName
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	var current *DavNote
	if n, err := davNoteByName(ctx, tx, viewerID, c, name); err == nil {
		current = &n
	} else if !errors.Is(err, ErrNotFound) {
		return false, err
	}
	if err := check(current); err != nil {
		return false, err
	}
	ownerID := c.OwnerID
	if current != nil {
		ownerID = current.Owner.ID
	} else if c.CategoryID != nil {
		a, err := categoryAccess(ctx, tx, viewerID, *c.CategoryID)
		if err != nil {
			return false, err
		}
		ownerID = a.OwnerID
	}
	// The note this write changes: the resource's, or the owner's note with
	// the UID in another collection, which moves here.
	target := current
	moved := false
	var otherID string
	err = tx.QueryRowContext(ctx, `SELECT id FROM notes WHERE user_id = ? AND uid = ?`, ownerID, in.UID).Scan(&otherID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return false, err
	case current != nil && otherID == current.ID:
	case current != nil:
		return false, &UIDConflictError{}
	default:
		other, collection, err := s.visibleNote(ctx, tx, viewerID, otherID)
		if err != nil || collection == c.ID || !inScope(collection) {
			return false, &UIDConflictError{}
		}
		if err := checkMove(ctx, tx, viewerID, otherID, c); err != nil {
			return false, err
		}
		target, moved = &other, true
	}
	if target == nil {
		if err := s.checkBind(ctx, tx, viewerID, c); err != nil {
			return false, err
		}
	} else if !target.Level.CanEdit() {
		return false, ErrReadOnly
	}
	att, err := s.userAttachments(ctx, tx, ownerID, in.Origin)
	if err != nil {
		return false, err
	}
	var currentNote *Note
	if target != nil {
		currentNote = &target.Note
	}
	doc := davContent(currentNote, in, att)
	_, content, err := parseContentDoc(doc)
	if err != nil {
		return false, err
	}
	date, clock, zone := journalColumns(in.Journal)
	now := db.FormatTime(s.Now())
	if target == nil {
		id := uuid.NewString()
		ownPinned := false
		if ownerID == viewerID && in.Pinned != nil {
			ownPinned = *in.Pinned
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO notes (id, user_id, created_by, category_id, title, color, content, pinned, archived, version, created_at, updated_at,
				uid, dav_name, ical_extra, journal_date, journal_time, journal_tz)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, 1, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, ownerID, viewerID, c.CategoryID, title, in.Color, content, ownPinned, now, now,
			in.UID, name, in.Extra, date, clock, zone,
		); err != nil {
			return false, err
		}
		if err := setAttachments(ctx, tx, ownerID, id, doc); err != nil {
			return false, err
		}
		if ownerID != viewerID {
			if err := setFlags(ctx, tx, viewerID, id, in.Pinned, nil); err != nil {
				return false, err
			}
		}
		return true, tx.Commit()
	}

	n := target
	color := in.Color
	if in.KeepColor {
		color = n.Color
	}
	changed := moved || !sameStr(title, n.Title) || !sameStr(color, n.Color) || content != mustJSON(n.Content) ||
		in.UID != n.UID || (!moved && c.ID != DavSharedNotesID && name != n.DavName) || !sameStr(in.Extra, n.ICalExtra) ||
		!sameJournal(in.Journal, n.Journal)
	if changed {
		if err := keepVersion(ctx, tx, n.Note, nil); err != nil {
			return false, err
		}
		sets := []string{"title = ?", "color = ?", "content = ?", "uid = ?", "ical_extra = ?",
			"journal_date = ?", "journal_time = ?", "journal_tz = ?", "version = version + 1", "updated_at = ?"}
		args := []any{title, color, content, in.UID, in.Extra, date, clock, zone, now}
		switch {
		case moved:
			sets, args = append(sets, "category_id = ?", "dav_name = ?"), append(args, c.CategoryID, name)
		case c.ID != DavSharedNotesID:
			sets, args = append(sets, "dav_name = ?"), append(args, name)
		}
		args = append(args, n.ID)
		if _, err := tx.ExecContext(ctx, `UPDATE notes SET `+strings.Join(sets, ", ")+` WHERE id = ?`, args...); err != nil {
			return false, err
		}
		if err := setAttachments(ctx, tx, n.Owner.ID, n.ID, doc); err != nil {
			return false, err
		}
	}
	if in.Pinned != nil && *in.Pinned != n.Pinned {
		if n.Level == LevelOwner {
			// The owner's flag, without a new version, as on the web.
			if _, err := tx.ExecContext(ctx, `UPDATE notes SET pinned = ? WHERE id = ?`, *in.Pinned, n.ID); err != nil {
				return false, err
			}
		} else if err := setFlags(ctx, tx, viewerID, n.ID, in.Pinned, nil); err != nil {
			return false, err
		}
	}
	return moved, tx.Commit()
}

func sameStr(a, b *string) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }

func sameJournal(a, b *JournalStart) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Date == b.Date && sameStr(a.Time, b.Time) && sameStr(a.TimeZone, b.TimeZone)
}

func mustJSON(d Doc) string {
	b, _ := json.Marshal(d)
	return string(b)
}

// parseContentDoc validates a document built by the server.
func parseContentDoc(d Doc) (Doc, string, error) {
	raw, err := json.Marshal(d)
	if err != nil {
		return Doc{}, "", err
	}
	return parseContent(raw)
}

func (s *Store) userAttachments(ctx context.Context, q db.Querier, userID, origin string) (*MarkdownAttachments, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT id, name, content_type, size, created_at FROM attachments WHERE user_id = ?`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := &MarkdownAttachments{Origin: origin, ByID: map[string]NoteAttachment{}}
	for rows.Next() {
		var a NoteAttachment
		var created string
		if err := rows.Scan(&a.ID, &a.Name, &a.ContentType, &a.Size, &created); err != nil {
			return nil, err
		}
		if a.CreatedAt, err = db.ParseTime(created); err != nil {
			return nil, err
		}
		a.URL = attachments.URL(a.ID, a.Name)
		m.ByID[a.ID] = a
	}
	return m, rows.Err()
}

// visibleNote returns the note id as the viewer sees it, with the ID of the
// collection that holds it for them, or ErrNotFound when it is in none
// (archived for them, or not theirs to see).
func (s *Store) visibleNote(ctx context.Context, q db.Querier, viewerID, id string) (DavNote, string, error) {
	list, err := davNotesWhere(ctx, q, viewerID, `notes.id = ?`, id)
	if err != nil {
		return DavNote{}, "", err
	}
	if len(list) == 0 || list[0].Archived {
		return DavNote{}, "", ErrNotFound
	}
	n := list[0]
	switch {
	case n.CategoryID != nil:
		return n, *n.CategoryID, nil
	case n.Level == LevelOwner:
		return n, DavNotesID, nil
	}
	n.Name = n.ID + ".ics"
	return n, DavSharedNotesID, nil
}

// DavDelete deletes the note with the resource name in a collection, with
// the rights it needs on the web. check gets the note and can stop the
// delete. Errors are ErrNotFound, ErrReadOnly and check's.
func (s *Store) DavDelete(ctx context.Context, viewerID string, c DavCollection, name string, check func(current *DavNote) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	n, err := davNoteByName(ctx, tx, viewerID, c, name)
	if err != nil {
		return err
	}
	a, err := access(ctx, tx, viewerID, n.ID)
	if err != nil {
		return err
	}
	if !a.CanChangeCategory() {
		return ErrReadOnly
	}
	if err := check(&n); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM notes WHERE id = ?`, n.ID); err != nil {
		return err
	}
	return tx.Commit()
}

// DavMove moves the note with the resource name name in the collection from
// to the resource newName in the collection to. With overwrite, a note
// already at the destination is deleted first. check gets the moved note and
// can stop the move. It reports whether the destination was new. Errors are
// ErrNotFound, ErrReadOnly, ErrDestinationExists and check's.
func (s *Store) DavMove(ctx context.Context, viewerID string, from DavCollection, name string, to DavCollection, newName string,
	overwrite bool, check func(current *DavNote) error,
) (bool, error) {
	if !validDavName(newName) {
		return false, ErrInvalidDavName
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	n, err := davNoteByName(ctx, tx, viewerID, from, name)
	if err != nil {
		return false, err
	}
	if from.ID == to.ID {
		// A rename within the collection.
		if from.ID == DavSharedNotesID || !n.Level.CanEdit() {
			return false, ErrReadOnly
		}
	} else if err := checkMove(ctx, tx, viewerID, n.ID, to); err != nil {
		return false, err
	}
	if err := check(&n); err != nil {
		return false, err
	}
	dest, err := davNoteByName(ctx, tx, viewerID, to, newName)
	created := errors.Is(err, ErrNotFound)
	if err != nil && !created {
		return false, err
	}
	if !created {
		if dest.ID == n.ID {
			return false, tx.Commit()
		}
		if !overwrite {
			return false, ErrDestinationExists
		}
		a, err := access(ctx, tx, viewerID, dest.ID)
		if err != nil {
			return false, err
		}
		if !a.CanChangeCategory() {
			return false, ErrReadOnly
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM notes WHERE id = ?`, dest.ID); err != nil {
			return false, err
		}
	}
	if from.ID == to.ID {
		if _, err := tx.ExecContext(ctx, `UPDATE notes SET dav_name = ? WHERE id = ?`, newName, n.ID); err != nil {
			return false, err
		}
		return created, tx.Commit()
	}
	if err := keepVersion(ctx, tx, n.Note, nil); err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE notes SET category_id = ?, dav_name = ?, version = version + 1, updated_at = ? WHERE id = ?`,
		to.CategoryID, newName, db.FormatTime(s.Now()), n.ID,
	); err != nil {
		return false, err
	}
	return created, tx.Commit()
}

// freeDavName returns the resource name the note id keeps in the category
// (nil for none) of its owner: its own, unless another note there has it,
// then "<id>.ics", or a random one.
func freeDavName(ctx context.Context, q db.Querier, ownerID string, categoryID *string, id, name string) (string, error) {
	for _, candidate := range []string{name, id + ".ics", uuid.NewString() + ".ics"} {
		var taken bool
		if err := q.QueryRowContext(ctx,
			`SELECT EXISTS (SELECT 1 FROM notes WHERE user_id = ? AND category_id IS ? AND dav_name = ? AND id <> ?)`,
			ownerID, categoryID, candidate, id,
		).Scan(&taken); err != nil {
			return "", err
		}
		if !taken {
			return candidate, nil
		}
	}
	return uuid.NewString() + ".ics", nil
}

// SweepDavTombstones removes the note tombstones older than
// DavTombstoneAge and records the highest removed revision of each
// collection. It returns how many it removed.
func (s *Store) SweepDavTombstones(ctx context.Context) (int64, error) {
	cutoff := db.FormatTime(s.Now().Add(-DavTombstoneAge))
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO note_dav_pruned (collection_id, revision)
		 SELECT collection_id, MAX(revision) FROM note_dav_tombstones WHERE deleted_at < ? GROUP BY collection_id
		 ON CONFLICT (collection_id) DO UPDATE SET revision = MAX(revision, excluded.revision)`, cutoff,
	); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM note_dav_tombstones WHERE deleted_at < ?`, cutoff)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	return n, tx.Commit()
}

// RunDavTombstoneCleanup sweeps now and then every interval until ctx is
// done.
func (s *Store) RunDavTombstoneCleanup(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if n, err := s.SweepDavTombstones(ctx); err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "cleaning up CalDAV note tombstones failed", "error", err)
		} else if n > 0 {
			slog.InfoContext(ctx, "deleted CalDAV note tombstones", "count", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
