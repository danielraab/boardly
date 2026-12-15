package invitations

import (
	"strings"
	"testing"

	"boardly/internal/shares"
)

// projects adds Ann's todo project "Home".
func (f *fixture) projects() {
	f.t.Helper()
	f.exec(`INSERT INTO todo_projects (id, user_id, title, position, created_at, updated_at) VALUES ('home', 'ann', 'Home', 0, ?, ?)`, stamp, stamp)
}

func TestProjectInvitationErrors(t *testing.T) {
	f := setup(t)
	f.projects()
	_, err := f.s.Invite(ctx, shares.KindProject, bob, "home", "eve@example.org", "read", "en")
	wantErr(t, err, ErrNotFound)
	_, err = f.s.Invite(ctx, shares.KindProject, ann, "doesnotexist", "bob@example.org", "read", "en")
	wantErr(t, err, ErrNotFound)
	f.exec(`UPDATE users SET delete_after = ? WHERE id = 'ann'`, stamp)
	_, err = f.s.Invite(ctx, shares.KindProject, ann, "home", "bob@example.org", "read", "en")
	wantErr(t, err, ErrDeletionScheduled)
}

func TestProjectInvitationFlow(t *testing.T) {
	f := setup(t)
	f.projects()
	f.exec(`INSERT INTO shares (id, owner_id, todo_project_id, user_id, level, created_at) VALUES ('s1', 'ann', 'home', 'bob', 'read', ?)`, stamp)
	inv, err := f.s.Invite(ctx, shares.KindProject, ann, "home", "bob@example.org", "edit", "en")
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.s.Invite(ctx, shares.KindProject, ann, "home", "bob@example.org", "read", "en")
	wantErr(t, err, ErrAlreadyInvited)
	if list, err := f.s.ListFor(ctx, shares.KindProject, "home"); err != nil || len(list) != 1 || list[0].Level != "edit" {
		t.Errorf("list for the project = %+v, %v", list, err)
	}

	f.deliver(inv.ID)
	if text := f.mails.sent[0].Text; !strings.Contains(text, `edit the todos in the project "Home"`) {
		t.Errorf("mail = %q", text)
	}
	open, err := f.s.ListOpen(ctx, "bob@example.org")
	if err != nil || len(open) != 1 || open[0].Type != TypeProject || open[0].Title != "Home" {
		t.Errorf("open = %+v, %v", open, err)
	}
	token := f.lastToken()
	p, err := f.s.Preview(ctx, bob, token)
	if err != nil || p.Type != TypeProject || p.Title != "Home" || p.Level != "edit" {
		t.Errorf("preview = %+v, %v", p, err)
	}
	got, err := f.s.Accept(ctx, bob, token, "")
	if err != nil || got.Type != TypeProject || got.ProjectID != "home" {
		t.Fatalf("accept = %+v, %v", got, err)
	}
	if n := f.count(`SELECT COUNT(*) FROM shares WHERE todo_project_id = 'home' AND user_id = 'bob' AND level = 'edit'`); n != 1 {
		t.Errorf("raised edit shares = %d, want 1", n)
	}
}

func TestProjectInvitationRevokedDeletedAndOwnerScheduled(t *testing.T) {
	f := setup(t)
	f.projects()
	inv, err := f.s.Invite(ctx, shares.KindProject, ann, "home", "bob@example.org", "read", "de")
	if err != nil {
		t.Fatal(err)
	}
	wantErr(t, f.s.Revoke(ctx, shares.KindProject, "bob", "home", inv.ID), ErrNotFound)

	f.exec(`UPDATE users SET delete_after = ? WHERE id = 'ann'`, stamp)
	if open, err := f.s.ListOpen(ctx, "bob@example.org"); err != nil || len(open) != 0 {
		t.Errorf("open while the owner is scheduled for deletion = %+v, %v", open, err)
	}
	_, err = f.s.Accept(ctx, bob, "", inv.ID)
	wantErr(t, err, ErrInvitationNotFound)
	f.exec(`UPDATE users SET delete_after = NULL WHERE id = 'ann'`)

	if err := f.s.Revoke(ctx, shares.KindProject, "ann", "home", inv.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Invite(ctx, shares.KindProject, ann, "home", "bob@example.org", "read", "de"); err != nil {
		t.Fatal(err)
	}
	f.exec(`DELETE FROM todo_projects WHERE id = 'home'`)
	if n := f.count(`SELECT COUNT(*) FROM invitations`); n != 0 {
		t.Errorf("invitations after deleting the project = %d", n)
	}
}
