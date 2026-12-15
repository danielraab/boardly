package todos

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"

	"boardly/internal/db"
)

// Section is a named group of todos in a project.
type Section struct {
	ID        string `json:"id"`
	ProjectID string `json:"projectId"`
	Title     string `json:"title"`
	Position  int    `json:"position"`
	// TodoCount is the number of the section's todos, done ones and subtasks
	// included.
	TodoCount int       `json:"todoCount"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// NewSection is the input of CreateSection. A nil Position means last.
type NewSection struct {
	ProjectID string
	Title     string
	Position  *int
}

// SectionPatch lists the fields to change; nil fields stay as they are.
type SectionPatch struct {
	Title    *string
	Position *int
}

const sectionSelect = `SELECT s.id, s.project_id, s.title, s.position,
	(SELECT COUNT(*) FROM todos t WHERE t.section_id = s.id), s.created_at, s.updated_at
	FROM todo_sections s JOIN todo_projects p ON p.id = s.project_id`

func scanSection(row interface{ Scan(...any) error }) (Section, error) {
	var sec Section
	var created, updated string
	if err := row.Scan(&sec.ID, &sec.ProjectID, &sec.Title, &sec.Position, &sec.TodoCount, &created, &updated); err != nil {
		return Section{}, err
	}
	var err error
	if sec.CreatedAt, err = parseTime(created); err != nil {
		return Section{}, err
	}
	if sec.UpdatedAt, err = parseTime(updated); err != nil {
		return Section{}, err
	}
	return sec, nil
}

// section returns the section id, or ErrNotFound, without checking access.
func section(ctx context.Context, q db.Querier, id string) (Section, error) {
	sec, err := scanSection(q.QueryRowContext(ctx, sectionSelect+` WHERE s.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Section{}, ErrNotFound
	}
	return sec, err
}

// editableSection returns the section id, or ErrNotFound unless the viewer
// may change its project's sections.
func editableSection(ctx context.Context, q db.Querier, viewerID, id string) (Section, error) {
	sec, err := section(ctx, q, id)
	if err != nil {
		return Section{}, err
	}
	if _, err := editable(ctx, q, viewerID, sec.ProjectID); err != nil {
		return Section{}, err
	}
	return sec, nil
}

func sections(ctx context.Context, q db.Querier, projectID string) ([]Section, error) {
	rows, err := q.QueryContext(ctx, sectionSelect+` WHERE s.project_id = ? ORDER BY s.position, s.id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Section{}
	for rows.Next() {
		sec, err := scanSection(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sec)
	}
	return out, rows.Err()
}

func sectionSiblings(ctx context.Context, q db.Querier, projectID string) ([]string, error) {
	return queryIDs(ctx, q, `SELECT id FROM todo_sections WHERE project_id = ? ORDER BY position, id`, projectID)
}

// CreateSection adds a section to a project on which the viewer has the
// level edit or is the owner. Errors are ErrInvalidSection and
// ErrInvalidPosition.
func (s *Store) CreateSection(ctx context.Context, viewerID string, n NewSection) (Section, error) {
	title, err := normalizeTitle(n.Title, MaxSectionTitle, false, ErrInvalidSection)
	if err != nil {
		return Section{}, err
	}
	if err := checkPosition(n.Position); err != nil {
		return Section{}, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Section{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := editable(ctx, tx, viewerID, n.ProjectID); err != nil {
		return Section{}, asInvalid(err, ErrInvalidSection)
	}
	siblings, err := sectionSiblings(ctx, tx, n.ProjectID)
	if err != nil {
		return Section{}, err
	}
	id := uuid.NewString()
	now := s.now()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO todo_sections (id, project_id, title, position, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		id, n.ProjectID, title, len(siblings), now, now,
	); err != nil {
		return Section{}, err
	}
	if err := placeAt(ctx, tx, "todo_sections", siblings, id, n.Position); err != nil {
		return Section{}, err
	}
	sec, err := section(ctx, tx, id)
	if err != nil {
		return Section{}, err
	}
	return sec, tx.Commit()
}

// UpdateSection renames or reorders a section of a project on which the
// viewer has the level edit or is the owner. Errors are ErrNotFound,
// ErrInvalidSection and ErrInvalidPosition.
func (s *Store) UpdateSection(ctx context.Context, viewerID, id string, p SectionPatch) (Section, error) {
	if err := checkPosition(p.Position); err != nil {
		return Section{}, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Section{}, err
	}
	defer func() { _ = tx.Rollback() }()
	sec, err := editableSection(ctx, tx, viewerID, id)
	if err != nil {
		return Section{}, err
	}
	if p.Title != nil {
		oldTitle := sec.Title
		if sec.Title, err = normalizeTitle(*p.Title, MaxSectionTitle, false, ErrInvalidSection); err != nil {
			return Section{}, err
		}
		// CalDAV clients get the title as X-STATUS of each todo in the
		// section: the update trigger gives them new revisions.
		if sec.Title != oldTitle {
			if _, err := tx.ExecContext(ctx, `UPDATE todos SET dav_revision = dav_revision WHERE section_id = ?`, id); err != nil {
				return Section{}, err
			}
		}
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE todo_sections SET title = ?, updated_at = ? WHERE id = ?`, sec.Title, s.now(), id,
	); err != nil {
		return Section{}, err
	}
	if p.Position != nil {
		siblings, err := sectionSiblings(ctx, tx, sec.ProjectID)
		if err != nil {
			return Section{}, err
		}
		if err := placeAt(ctx, tx, "todo_sections", without(siblings, id), id, p.Position); err != nil {
			return Section{}, err
		}
	}
	if sec, err = section(ctx, tx, id); err != nil {
		return Section{}, err
	}
	return sec, tx.Commit()
}

// DeleteSection deletes a section of a project on which the viewer has the
// level edit or is the owner, with its todos and their subtasks, and
// returns how many todos were deleted.
func (s *Store) DeleteSection(ctx context.Context, viewerID, id string) (int, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	sec, err := editableSection(ctx, tx, viewerID, id)
	if err != nil {
		return 0, err
	}
	// Subtasks share their parent's section, so this deletes whole subtrees.
	// Rows that the parent's cascade removes aren't counted by the DELETE, so
	// the count comes from the section.
	deleted := sec.TodoCount
	if _, err := tx.ExecContext(ctx, `DELETE FROM todos WHERE section_id = ?`, id); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM todo_sections WHERE id = ?`, id); err != nil {
		return 0, err
	}
	siblings, err := sectionSiblings(ctx, tx, sec.ProjectID)
	if err != nil {
		return 0, err
	}
	if err := writePositions(ctx, tx, "todo_sections", siblings); err != nil {
		return 0, err
	}
	return deleted, tx.Commit()
}
