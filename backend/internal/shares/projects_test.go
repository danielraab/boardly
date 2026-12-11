package shares

import (
	"database/sql"
	"testing"
)

// projectRows adds Ann's "Home" with "Garden" below it and "Beds" below
// "Garden", her "work", and Bob's "Mine".
func projectRows(t *testing.T, database *sql.DB) {
	t.Helper()
	for i, p := range [][5]any{
		{"home", "ann", nil, "Home", "green"},
		{"garden", "ann", "home", "Garden", nil},
		{"beds", "ann", "garden", "Beds", nil},
		{"work", "ann", nil, "work", nil},
		{"mine", "bob", nil, "Mine", nil},
	} {
		if _, err := database.Exec(
			`INSERT INTO todo_projects (id, user_id, parent_id, title, color, position, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			p[0], p[1], p[2], p[3], p[4], i, now, now); err != nil {
			t.Fatal(err)
		}
	}
}

func projectShare(t *testing.T, database *sql.DB, id, project, user, group, level string) {
	t.Helper()
	var u, g any
	if user != "" {
		u = user
	}
	if group != "" {
		g = group
	}
	if _, err := database.Exec(
		`INSERT INTO shares (id, owner_id, todo_project_id, user_id, group_id, level, created_at) VALUES (?, 'ann', ?, ?, ?, ?, ?)`,
		id, project, u, g, level, now); err != nil {
		t.Fatal(err)
	}
}

func TestProjectShares(t *testing.T) {
	s, database := setup(t)
	projectRows(t, database)

	if k, ok := ParseKind("project"); !ok || k != KindProject || k.Column() != "todo_project_id" {
		t.Fatalf("ParseKind(project) = %q %v", k, ok)
	}
	_, err := s.ShareWithGroup(ctx, KindProject, "ann", "mine", "family", LevelRead)
	wantErr(t, err, ErrNotFound)
	sh, err := s.ShareWithGroup(ctx, KindProject, "ann", "home", "family", LevelEdit)
	if err != nil || sh.Level != LevelEdit || sh.Group == nil || sh.Group.Name != "Family" {
		t.Fatalf("share = %+v, %v", sh, err)
	}
	_, err = s.ShareWithGroup(ctx, KindProject, "ann", "home", "family", LevelRead)
	wantErr(t, err, ErrAlreadyShared)

	// An editor can't manage the project's shares.
	_, err = s.List(ctx, KindProject, "bob", "home")
	wantErr(t, err, ErrNotFound)
	_, err = s.ShareWithGroup(ctx, KindProject, "bob", "home", "family", LevelRead)
	wantErr(t, err, ErrNotFound)
	if list, err := s.List(ctx, KindProject, "ann", "home"); err != nil || len(list) != 1 || list[0].Group.Name != "Family" {
		t.Errorf("list = %+v, %v", list, err)
	}
	_, err = s.SetLevel(ctx, KindProject, "bob", "home", sh.ID, LevelRead)
	wantErr(t, err, ErrNotFound)
	if got, err := s.SetLevel(ctx, KindProject, "ann", "home", sh.ID, LevelRead); err != nil || got.Level != LevelRead {
		t.Errorf("set level = %+v, %v", got, err)
	}
	wantErr(t, s.Remove(ctx, KindProject, "bob", "home", sh.ID), ErrNotFound)
	if err := s.Remove(ctx, KindProject, "ann", "home", sh.ID); err != nil {
		t.Error(err)
	}
}

func TestSharedProjects(t *testing.T) {
	s, database := setup(t)
	projectRows(t, database)
	projectShare(t, database, "s1", "home", "bob", "", "read")
	projectShare(t, database, "s2", "garden", "", "family", "read")
	projectShare(t, database, "s3", "work", "bob", "", "edit")

	got, err := s.SharedProjects(ctx, "bob")
	if err != nil {
		t.Fatal(err)
	}
	// "Garden" is below "Home" at the same level, so only "Home" is listed.
	if len(got) != 2 || got[0].ID != "home" || got[1].ID != "work" {
		t.Fatalf("shared projects = %+v", got)
	}
	if got[0].Level != "read" || got[0].OwnerSlug != "ann" || got[0].OwnerName != "ann" || got[0].Color == nil || *got[0].Color != "green" {
		t.Errorf("Home = %+v", got[0])
	}
	if got[1].Level != "edit" {
		t.Errorf("work = %+v", got[1])
	}

	// A higher level further down is listed.
	if _, err := database.Exec(`UPDATE shares SET level = 'edit' WHERE id = 's2'`); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.SharedProjects(ctx, "bob"); len(got) != 3 || got[0].ID != "garden" || got[0].Level != "edit" {
		t.Errorf("with a higher level further down = %+v", got)
	}
	if got, _ := s.SharedProjects(ctx, "ann"); len(got) != 0 {
		t.Errorf("Ann's list = %+v", got)
	}

	// Deleting the project removes the share.
	if _, err := database.Exec(`DELETE FROM todo_projects WHERE id = 'work'`); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.SharedProjects(ctx, "bob"); len(got) != 2 {
		t.Errorf("after deleting work = %+v", got)
	}

	if _, err := database.Exec(`UPDATE users SET delete_after = ? WHERE id = 'ann'`, now); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.SharedProjects(ctx, "bob"); len(got) != 0 {
		t.Errorf("owner scheduled for deletion: %+v", got)
	}
}
