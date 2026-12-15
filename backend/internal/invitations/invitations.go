// Package invitations invites email addresses to dashboards, favourite
// folders, notes, note categories, todo projects and groups. The
// inviter gets the same result for every address: the request never reads the
// users table, and a background job decides what to send.
package invitations

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"time"

	"github.com/google/uuid"

	"boardly/internal/auth"
	"boardly/internal/db"
	"boardly/internal/groups"
	"boardly/internal/jobs"
	"boardly/internal/mail"
	"boardly/internal/notes"
	"boardly/internal/shares"
)

// ValidDays is how long an invitation can be accepted.
const ValidDays = 14

// TTL is how long an invitation can be accepted.
const TTL = ValidDays * 24 * time.Hour

// NoticeInterval is the shortest time between two notices to an address.
const NoticeInterval = 24 * time.Hour

// MailAttempts is how often the mail of an invitation is tried in all.
const MailAttempts = 5

// mailRetryDelays are the waits before the second and later attempts.
var mailRetryDelays = []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour}

// Types of an invitation.
const (
	TypeDashboard = "dashboard"
	TypeFolder    = "folder"
	TypeNote      = "note"
	TypeCategory  = "category"
	TypeProject   = "project"
	TypeGroup     = "group"
)

// Errors returned by the store.
var (
	// ErrNotFound means the dashboard or folder isn't the user's, or the group
	// doesn't exist for them, or the invitation to revoke doesn't exist.
	ErrNotFound       = errors.New("not found")
	ErrInvalidEmail   = errors.New("invalid email")
	ErrInvalidLevel   = errors.New("invalid share level")
	ErrAlreadyInvited = errors.New("already invited")
	ErrCannotSelf     = errors.New("cannot invite own address")
	// ErrDeletionScheduled means the owner of the dashboard or folder is
	// scheduled for deletion, so nobody else could see it.
	ErrDeletionScheduled = errors.New("deletion scheduled")
	// ErrInvitationNotFound means the token or ID is unknown, expired or used.
	ErrInvitationNotFound = errors.New("invitation not found")
	// ErrWrongAccount means a valid token belongs to another address.
	ErrWrongAccount = errors.New("invitation is for another account")
)

// Actor is the signed-in user acting on an invitation.
type Actor struct {
	ID    string
	Email string
}

// Invitation is an open invitation as the inviter's side sees it. Whether the
// address has an account is deliberately not part of it.
type Invitation struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	Level     string `json:"level,omitempty"`
	Role      string `json:"role,omitempty"`
	CreatedAt string `json:"createdAt"`
	ExpiresAt string `json:"expiresAt"`
}

// Preview says who invited someone to what.
type Preview struct {
	Type string `json:"type"`
	// Title is the dashboard's title, the folder's name or the group's name.
	Title string `json:"title"`
	// InviterName is the inviter's name, or their slug when they have none.
	InviterName string `json:"inviterName"`
	Level       string `json:"level,omitempty"`
	Role        string `json:"role,omitempty"`
}

// Open is an open invitation as the invited person sees it.
type Open struct {
	ID string `json:"id"`
	Preview
	ExpiresAt string `json:"expiresAt"`
}

// Accepted says what an accepted invitation led to.
type Accepted struct {
	Type       string `json:"type"`
	OwnerSlug  string `json:"ownerSlug,omitempty"`
	Slug       string `json:"slug,omitempty"`
	GroupID    string `json:"groupId,omitempty"`
	FolderID   string `json:"folderId,omitempty"`
	NoteID     string `json:"noteId,omitempty"`
	CategoryID string `json:"categoryId,omitempty"`
	ProjectID  string `json:"projectId,omitempty"`
}

// Store creates, delivers and accepts invitations.
type Store struct {
	DB   *sql.DB
	Now  func() time.Time
	Jobs *jobs.Queue
	// Mailer sends the invitation and the notice.
	Mailer mail.Sender
	// AppTitle names the product in the emails.
	AppTitle string
	// BaseURL is the address of the web app the invitation links to.
	BaseURL *url.URL
	// RegistrationClosed keeps the notice from suggesting to sign up.
	RegistrationClosed bool
}

var locales = map[string]bool{"en": true, "de": true}

// Invite invites an address to one of the inviter's dashboards or folders.
// A folder has to be one of the inviter's folders other than the root, which
// returns shares.ErrRoot. While the inviter's account is scheduled for
// deletion it returns ErrDeletionScheduled.
func (s *Store) Invite(ctx context.Context, kind shares.Kind, inviter Actor, id, rawEmail, level, locale string) (Invitation, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Invitation{}, err
	}
	defer func() { _ = tx.Rollback() }()

	if err := shares.RequireOwner(ctx, tx, kind, inviter.ID, id); errors.Is(err, shares.ErrNotFound) {
		return Invitation{}, ErrNotFound
	} else if err != nil {
		return Invitation{}, err
	}
	var deleting bool
	if err := tx.QueryRowContext(ctx, `SELECT delete_after IS NOT NULL FROM users WHERE id = ?`, inviter.ID).Scan(&deleting); err != nil {
		return Invitation{}, err
	}
	if deleting {
		return Invitation{}, ErrDeletionScheduled
	}
	if !shares.ValidLevel(level) {
		return Invitation{}, ErrInvalidLevel
	}
	return s.create(ctx, tx, inviter, kind.Column(), id, rawEmail, level, "", locale)
}

// InviteToGroup invites an address to a group. Group admins only; errors for
// others come from groups.RequireAdmin. An empty role means group member.
func (s *Store) InviteToGroup(ctx context.Context, inviter Actor, groupID, rawEmail, role, locale string) (Invitation, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Invitation{}, err
	}
	defer func() { _ = tx.Rollback() }()

	if err := groups.RequireAdmin(ctx, tx, groupID, inviter.ID); err != nil {
		return Invitation{}, err
	}
	if role == "" {
		role = groups.RoleMember
	}
	if !groups.ValidRole(role) {
		return Invitation{}, groups.ErrInvalidRole
	}
	return s.create(ctx, tx, inviter, "group_id", groupID, rawEmail, "", role, locale)
}

// create stores the invitation and queues its mail, and commits tx. It does
// the same for every address and never reads the users table. column is one of
// the constant column names of the callers.
func (s *Store) create(ctx context.Context, tx *sql.Tx, inviter Actor, column, targetID, rawEmail, level, role, locale string) (Invitation, error) {
	email, err := auth.NormalizeEmail(rawEmail)
	if err != nil {
		return Invitation{}, ErrInvalidEmail
	}
	if email == inviter.Email {
		return Invitation{}, ErrCannotSelf
	}
	if !locales[locale] {
		locale = mail.DefaultLocale
	}
	now := s.Now()
	// An expired invitation that the sweep hasn't removed yet isn't open.
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM invitations WHERE `+column+` = ? AND email = ? AND expires_at <= ?`,
		targetID, email, db.FormatTime(now)); err != nil {
		return Invitation{}, err
	}

	inv := Invitation{
		ID: uuid.NewString(), Email: email, Level: level, Role: role,
		CreatedAt: db.FormatTime(now), ExpiresAt: db.FormatTime(now.Add(TTL)),
	}
	_, err = tx.ExecContext(ctx,
		`INSERT INTO invitations (id, inviter_id, email, locale, `+column+`, level, role, created_at, expires_at)
		 VALUES (?, ?, ?, ?, ?, NULLIF(?, ''), NULLIF(?, ''), ?, ?)`,
		inv.ID, inviter.ID, email, locale, targetID, level, role, inv.CreatedAt, inv.ExpiresAt)
	if db.IsUniqueViolation(err) {
		return Invitation{}, ErrAlreadyInvited
	}
	if err != nil {
		return Invitation{}, err
	}
	if err := s.Jobs.Enqueue(ctx, tx, jobs.KindInvitationMail, "", jobs.InvitationMailPayload{InvitationID: inv.ID}); err != nil {
		return Invitation{}, err
	}
	if err := tx.Commit(); err != nil {
		return Invitation{}, err
	}
	s.Jobs.Notify(jobs.KindInvitationMail)
	return inv, nil
}

// Revoke deletes an open invitation to one of the owner's dashboards or
// folders.
func (s *Store) Revoke(ctx context.Context, kind shares.Kind, ownerID, id, invitationID string) error {
	if err := shares.RequireOwner(ctx, s.DB, kind, ownerID, id); errors.Is(err, shares.ErrNotFound) || errors.Is(err, shares.ErrRoot) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	res, err := s.DB.ExecContext(ctx,
		`DELETE FROM invitations WHERE id = ? AND `+kind.Column()+` = ?`, invitationID, id)
	if err != nil {
		return err
	}
	return oneRow(res)
}

// RevokeGroup deletes an open invitation to a group. Group admins only.
func (s *Store) RevokeGroup(ctx context.Context, adminID, groupID, invitationID string) error {
	if err := groups.RequireAdmin(ctx, s.DB, groupID, adminID); err != nil {
		return err
	}
	res, err := s.DB.ExecContext(ctx, `DELETE FROM invitations WHERE id = ? AND group_id = ?`, invitationID, groupID)
	if err != nil {
		return err
	}
	return oneRow(res)
}

func oneRow(res sql.Result) error {
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ListFor returns the open invitations to a dashboard or folder. The caller
// has checked that the user owns it.
func (s *Store) ListFor(ctx context.Context, kind shares.Kind, id string) ([]Invitation, error) {
	return s.listFor(ctx, kind.Column(), id)
}

// ListForGroup returns the open invitations to a group. The caller has checked
// that the user is one of its group admins.
func (s *Store) ListForGroup(ctx context.Context, groupID string) ([]Invitation, error) {
	return s.listFor(ctx, "group_id", groupID)
}

func (s *Store) listFor(ctx context.Context, column, id string) ([]Invitation, error) {
	rows, err := s.DB.QueryContext(ctx,
		`SELECT id, email, COALESCE(level, ''), COALESCE(role, ''), created_at, expires_at FROM invitations
		 WHERE `+column+` = ? AND expires_at > ? ORDER BY email`, id, db.FormatTime(s.Now()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Invitation{}
	for rows.Next() {
		var inv Invitation
		if err := rows.Scan(&inv.ID, &inv.Email, &inv.Level, &inv.Role, &inv.CreatedAt, &inv.ExpiresAt); err != nil {
			return nil, err
		}
		out = append(out, inv)
	}
	return out, rows.Err()
}

// details is an open invitation with everything shown or needed about it.
type details struct {
	id, email, locale, expiresAt string
	dashboardID, folderID        sql.NullString
	noteID, noteContent          sql.NullString
	categoryID                   sql.NullString
	projectID                    sql.NullString
	groupID                      sql.NullString
	ownerID, ownerSlug, slug     sql.NullString
	preview                      Preview
}

// openQuery selects open invitations, leaving out dashboards and folders
// whose owner's account is scheduled for deletion. Its first argument is the
// current time.
const openQuery = `SELECT i.id, i.email, i.locale, i.expires_at, i.dashboard_id, i.favourite_folder_id, i.note_id, n.content, i.note_category_id, i.todo_project_id, i.group_id,
	  o.id, o.slug, d.slug,
	  COALESCE(d.title, f.title, n.title, c.title, p.title, g.name, ''), COALESCE(inviter.name, inviter.slug), COALESCE(i.level, ''), COALESCE(i.role, '')
	FROM invitations i
	JOIN users inviter ON inviter.id = i.inviter_id
	LEFT JOIN dashboards d ON d.id = i.dashboard_id
	LEFT JOIN favourite_nodes f ON f.id = i.favourite_folder_id
	LEFT JOIN notes n ON n.id = i.note_id
	LEFT JOIN note_categories c ON c.id = i.note_category_id
	LEFT JOIN todo_projects p ON p.id = i.todo_project_id
	LEFT JOIN users o ON o.id = COALESCE(d.user_id, f.user_id, n.user_id, c.user_id, p.user_id)
	LEFT JOIN user_groups g ON g.id = i.group_id
	WHERE i.expires_at > ? AND (o.id IS NULL OR o.delete_after IS NULL)
	  AND (i.dashboard_id IS NOT NULL OR i.favourite_folder_id IS NOT NULL OR i.note_id IS NOT NULL OR i.note_category_id IS NOT NULL OR i.todo_project_id IS NOT NULL OR i.group_id IS NOT NULL) `

func scanDetails(row interface{ Scan(...any) error }) (details, error) {
	var d details
	err := row.Scan(&d.id, &d.email, &d.locale, &d.expiresAt, &d.dashboardID, &d.folderID, &d.noteID, &d.noteContent, &d.categoryID, &d.projectID, &d.groupID, &d.ownerID, &d.ownerSlug, &d.slug,
		&d.preview.Title, &d.preview.InviterName, &d.preview.Level, &d.preview.Role)
	if errors.Is(err, sql.ErrNoRows) {
		return details{}, ErrInvitationNotFound
	}
	if err != nil {
		return details{}, err
	}
	switch {
	case d.dashboardID.Valid:
		d.preview.Type = TypeDashboard
	case d.folderID.Valid:
		d.preview.Type = TypeFolder
	case d.noteID.Valid:
		d.preview.Type = TypeNote
		if d.preview.Title == "" {
			d.preview.Title = noteTitle(d.noteContent.String, d.locale)
		}
	case d.categoryID.Valid:
		d.preview.Type = TypeCategory
	case d.projectID.Valid:
		d.preview.Type = TypeProject
	default:
		d.preview.Type = TypeGroup
	}
	return d, nil
}

// noteTitle is the display title of a note without a title: its first line
// of text, else "Untitled note" in the invitation's language.
func noteTitle(content, locale string) string {
	var doc notes.Doc
	if err := json.Unmarshal([]byte(content), &doc); err == nil {
		if t := notes.DisplayTitle(notes.Note{Content: doc}); t != nil {
			return *t
		}
	}
	if locale == "de" {
		return "Unbenannte Notiz"
	}
	return "Untitled note"
}

// ListOpen returns the open invitations sent to the address, newest first,
// also those from before the account existed.
func (s *Store) ListOpen(ctx context.Context, email string) ([]Open, error) {
	rows, err := s.DB.QueryContext(ctx, openQuery+`AND i.email = ? ORDER BY i.created_at DESC, i.id`,
		db.FormatTime(s.Now()), email)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Open{}
	for rows.Next() {
		d, err := scanDetails(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, Open{ID: d.id, Preview: d.preview, ExpiresAt: d.expiresAt})
	}
	return out, rows.Err()
}

func hashToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generating token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// byToken returns the open invitation of a token for the account with email.
func byToken(ctx context.Context, q db.Querier, now, token, email string) (details, error) {
	d, err := scanDetails(q.QueryRowContext(ctx, openQuery+`AND i.token_hash = ?`, now, hashToken(token)))
	if err != nil {
		return details{}, err
	}
	if d.email != email {
		return details{}, ErrWrongAccount
	}
	return d, nil
}

// Preview says who invited the account to what. Errors are
// ErrInvitationNotFound and ErrWrongAccount, which keeps the details from
// anyone else holding the link.
func (s *Store) Preview(ctx context.Context, account Actor, token string) (Preview, error) {
	d, err := byToken(ctx, s.DB, db.FormatTime(s.Now()), token, account.Email)
	if err != nil {
		return Preview{}, err
	}
	return d.preview, nil
}

// Accept redeems an invitation by its token or, from the list of open
// invitations, by its ID. It creates the share or membership and uses up the
// invitation in one transaction; an existing share or membership stays as it
// is. An ID sent to another address is ErrInvitationNotFound.
func (s *Store) Accept(ctx context.Context, account Actor, token, invitationID string) (Accepted, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Accepted{}, err
	}
	defer func() { _ = tx.Rollback() }()

	now := s.Now()
	var d details
	if token != "" {
		d, err = byToken(ctx, tx, db.FormatTime(now), token, account.Email)
	} else {
		d, err = scanDetails(tx.QueryRowContext(ctx, openQuery+`AND i.id = ? AND i.email = ?`,
			db.FormatTime(now), invitationID, account.Email))
	}
	if err != nil {
		return Accepted{}, err
	}

	var result Accepted
	if d.preview.Type != TypeGroup {
		kind, id := shares.KindDashboard, d.dashboardID.String
		result = Accepted{Type: TypeDashboard, OwnerSlug: d.ownerSlug.String, Slug: d.slug.String}
		switch d.preview.Type {
		case TypeFolder:
			kind, id = shares.KindFolder, d.folderID.String
			result = Accepted{Type: TypeFolder, FolderID: id}
		case TypeNote:
			kind, id = shares.KindNote, d.noteID.String
			result = Accepted{Type: TypeNote, NoteID: id}
		case TypeCategory:
			kind, id = shares.KindCategory, d.categoryID.String
			result = Accepted{Type: TypeCategory, CategoryID: id}
		case TypeProject:
			kind, id = shares.KindProject, d.projectID.String
			result = Accepted{Type: TypeProject, ProjectID: id}
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO shares (id, owner_id, `+kind.Column()+`, user_id, level, created_at)
			 VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
			uuid.NewString(), d.ownerID.String, id, account.ID, d.preview.Level, db.FormatTime(now)); err != nil {
			return Accepted{}, err
		}
		// An invitation to edit raises an existing share; nothing lowers one.
		if d.preview.Level == shares.LevelEdit {
			if _, err := tx.ExecContext(ctx,
				`UPDATE shares SET level = 'edit' WHERE `+kind.Column()+` = ? AND user_id = ?`,
				id, account.ID); err != nil {
				return Accepted{}, err
			}
		}
	} else {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO user_group_members (group_id, user_id, role, joined_at)
			 VALUES (?, ?, ?, ?) ON CONFLICT DO NOTHING`,
			d.groupID.String, account.ID, d.preview.Role, db.FormatTime(now)); err != nil {
			return Accepted{}, err
		}
		result = Accepted{Type: TypeGroup, GroupID: d.groupID.String}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM invitations WHERE id = ?`, d.id); err != nil {
		return Accepted{}, err
	}
	return result, tx.Commit()
}

// RunMailJob is the handler of the invitation_mail job. A failed delivery is
// retried later, until MailAttempts attempts were made.
func (s *Store) RunMailJob(ctx context.Context, job jobs.Job) error {
	var p jobs.InvitationMailPayload
	if err := json.Unmarshal(job.Payload, &p); err != nil {
		return err
	}
	err := s.Deliver(ctx, p.InvitationID)
	if err != nil && job.Attempts < MailAttempts {
		return jobs.Retry(err, mailRetryDelays[min(job.Attempts, len(mailRetryDelays))-1])
	}
	return err
}

// Deliver sends the mail of an invitation: the link when the address has an
// account, otherwise a notice, at most one per address per NoticeInterval. An
// invitation that is gone by now sends nothing. One to a dashboard whose
// owner was scheduled for deletion since it was created is deleted, so it
// can't reappear unmailed when the deletion is cancelled; so is one to a
// folder. The token is only
// created here, so it is never in the job's payload, and a job that runs
// again creates a new one.
func (s *Store) Deliver(ctx context.Context, invitationID string) error {
	now := s.Now()
	d, err := scanDetails(s.DB.QueryRowContext(ctx, openQuery+`AND i.id = ?`, db.FormatTime(now), invitationID))
	if errors.Is(err, ErrInvitationNotFound) {
		_, err := s.DB.ExecContext(ctx,
			`DELETE FROM invitations WHERE id = ? AND (dashboard_id IN (
			   SELECT d.id FROM dashboards d JOIN users o ON o.id = d.user_id WHERE o.delete_after IS NOT NULL)
			 OR favourite_folder_id IN (
			   SELECT f.id FROM favourite_nodes f JOIN users o ON o.id = f.user_id WHERE o.delete_after IS NOT NULL)
			 OR note_id IN (
			   SELECT n.id FROM notes n JOIN users o ON o.id = n.user_id WHERE o.delete_after IS NOT NULL)
			 OR note_category_id IN (
			   SELECT c.id FROM note_categories c JOIN users o ON o.id = c.user_id WHERE o.delete_after IS NOT NULL)
			 OR todo_project_id IN (
			   SELECT p.id FROM todo_projects p JOIN users o ON o.id = p.user_id WHERE o.delete_after IS NOT NULL))`,
			invitationID)
		return err
	}
	if err != nil {
		return err
	}
	var one int
	err = s.DB.QueryRowContext(ctx, `SELECT 1 FROM users WHERE email = ?`, d.email).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return s.sendNotice(ctx, d, now)
	}
	if err != nil {
		return err
	}
	return s.sendInvitation(ctx, d)
}

func (s *Store) sendInvitation(ctx context.Context, d details) error {
	token, err := newToken()
	if err != nil {
		return err
	}
	// The hash is stored first, so a mailed link always works, and cleared
	// again when nothing was sent.
	hash := hashToken(token)
	if _, err := s.DB.ExecContext(ctx, `UPDATE invitations SET token_hash = ? WHERE id = ?`, hash, d.id); err != nil {
		return err
	}
	if err := s.mailInvitation(ctx, d, token); err != nil {
		if _, clearErr := s.DB.ExecContext(ctx,
			`UPDATE invitations SET token_hash = NULL WHERE id = ? AND token_hash = ?`, d.id, hash); clearErr != nil {
			slog.ErrorContext(ctx, "clearing an unsent invitation token failed", "error", clearErr)
		}
		return err
	}
	return nil
}

func (s *Store) mailInvitation(ctx context.Context, d details, token string) error {
	link := s.BaseURL.JoinPath("invitation")
	link.RawQuery = url.Values{"token": {token}}.Encode()
	m, err := mail.RenderInvitation(d.locale, d.email, mail.InvitationData{
		AppName: s.AppTitle, InviterName: d.preview.InviterName, Title: d.preview.Title,
		IsGroup: d.preview.Type == TypeGroup, IsFolder: d.preview.Type == TypeFolder, IsNote: d.preview.Type == TypeNote, IsCategory: d.preview.Type == TypeCategory, IsProject: d.preview.Type == TypeProject, CanEdit: d.preview.Level == shares.LevelEdit, Link: link.String(), ValidDays: ValidDays,
	})
	if err != nil {
		return err
	}
	return s.Mailer.Send(ctx, m)
}

// sendNotice records the notice before sending it, in one statement, so two
// invitations can't both send one.
func (s *Store) sendNotice(ctx context.Context, d details, now time.Time) error {
	sentAt := db.FormatTime(now)
	res, err := s.DB.ExecContext(ctx,
		`INSERT INTO invitation_notices (email, sent_at) VALUES (?, ?)
		 ON CONFLICT (email) DO UPDATE SET sent_at = excluded.sent_at WHERE sent_at <= ?`,
		d.email, sentAt, db.FormatTime(now.Add(-NoticeInterval)))
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return nil
	}
	m, err := mail.RenderInvitationNotice(d.locale, d.email, mail.InvitationNoticeData{
		AppName: s.AppTitle, RegistrationOpen: !s.RegistrationClosed, ValidDays: ValidDays,
	})
	if err == nil {
		err = s.Mailer.Send(ctx, m)
	}
	if err != nil {
		// Nothing was sent, so a later invitation may try again.
		if _, delErr := s.DB.ExecContext(ctx,
			`DELETE FROM invitation_notices WHERE email = ? AND sent_at = ?`, d.email, sentAt); delErr != nil {
			slog.ErrorContext(ctx, "releasing an invitation notice failed", "error", delErr)
		}
	}
	return err
}

// Sweep deletes expired invitations and the records of notices that no longer
// limit anything.
func (s *Store) Sweep(ctx context.Context) error {
	now := s.Now()
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM invitations WHERE expires_at <= ?`, db.FormatTime(now)); err != nil {
		return err
	}
	_, err := s.DB.ExecContext(ctx, `DELETE FROM invitation_notices WHERE sent_at <= ?`, db.FormatTime(now.Add(-NoticeInterval)))
	return err
}

// RunSweep sweeps now and then every interval until ctx is done.
func (s *Store) RunSweep(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if err := s.Sweep(ctx); err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "invitation sweep failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// DeleteForAddress removes the invitations and the notice record of an
// address, in the caller's transaction, when its account is deleted.
func DeleteForAddress(ctx context.Context, tx db.Querier, email string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM invitations WHERE email = ?`, email); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM invitation_notices WHERE email = ?`, email)
	return err
}
