package dashboards

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"boardly/internal/db"
	"boardly/internal/users"
)

// probeConfig is the config of the test-only kind "probe".
type probeConfig struct {
	Name    string `json:"name"`
	Private bool   `json:"private"`
}

// withProbe registers "probe": its data says whose data it was resolved
// with and whether the viewer owns it, and private probes are hidden from
// everyone but their owner.
func withProbe(f *fixture) {
	f.s.Kinds["probe"] = Kind{
		Normalize: func(_ context.Context, _ string, raw json.RawMessage) (json.RawMessage, error) {
			var c probeConfig
			if err := json.Unmarshal(raw, &c); err != nil || c.Name == "" {
				return nil, fmt.Errorf("%w: probe", ErrInvalidLayout)
			}
			return json.Marshal(c)
		},
		Resolve: func(_ context.Context, viewer Viewer, raw json.RawMessage) (any, bool, error) {
			var c probeConfig
			if err := json.Unmarshal(raw, &c); err != nil {
				return nil, false, err
			}
			if c.Private && !viewer.IsOwner {
				return nil, false, nil
			}
			return fmt.Sprintf("%s/%v", viewer.OwnerID, viewer.IsOwner), true, nil
		},
	}
}

func probe(id, name string, private bool) Widget {
	config, _ := json.Marshal(probeConfig{Name: name, Private: private})
	return Widget{ID: id, Kind: "probe", Width: 2, Config: config}
}

func (f *fixture) user(email, slug string) string {
	f.t.Helper()
	u := users.NewStore(f.s.DB)
	created, err := u.EnsureByEmail(f.ctx, f.s.DB, email)
	if err != nil {
		f.t.Fatal(err)
	}
	if _, err := u.SetSlug(f.ctx, created.ID, slug); err != nil {
		f.t.Fatal(err)
	}
	return created.ID
}

func (f *fixture) exec(query string, args ...any) {
	f.t.Helper()
	if _, err := f.s.DB.Exec(query, args...); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) share(id, dashboardID, userID, level string) {
	f.t.Helper()
	f.exec(`INSERT INTO shares (id, owner_id, dashboard_id, user_id, level, created_at)
		SELECT ?, user_id, id, ?, ?, ? FROM dashboards WHERE id = ?`, id, userID, level, db.FormatTime(f.s.Now()), dashboardID)
}

func (f *fixture) save(userID, dashboardID string, version int, override bool, sections ...Widget) Layout {
	f.t.Helper()
	l, err := f.s.SaveLayout(f.ctx, userID, dashboardID, version, override, sections)
	if err != nil {
		f.t.Fatalf("save as %s: %v", userID, err)
	}
	return l
}

// content returns the content widgets of a tree, in order, by their probe
// name, or by their ID when they have no config.
func content(list []Widget) map[string]Widget {
	out := map[string]Widget{}
	var walk func(list []Widget)
	walk = func(list []Widget) {
		for _, w := range list {
			if w.Kind == KindSection {
				walk(w.Children)
				continue
			}
			var c probeConfig
			_ = json.Unmarshal(w.Config, &c)
			key := c.Name
			if key == "" {
				key = w.ID
			}
			out[key] = w
		}
	}
	walk(list)
	return out
}

func (f *fixture) ownerOf(widgetID string) string {
	f.t.Helper()
	var owner string
	if err := f.s.DB.QueryRow(`SELECT owner_id FROM dashboard_widgets WHERE id = ?`, widgetID).Scan(&owner); err != nil {
		f.t.Fatal(err)
	}
	return owner
}

func TestAccessInLookup(t *testing.T) {
	f := newFixture(t)
	carol := f.user("carol@example.org", "carol")
	work := f.create(f.ann, Fields{Title: "Work", Slug: "work", IsPublic: true})

	check := func(name, viewer, access string, withID bool) {
		t.Helper()
		v := f.lookup("ann", "work", viewer)
		if v.Access != access || (v.ID != "") != withID {
			t.Errorf("%s: access %q, id %q; want %q, id %v", name, v.Access, v.ID, access, withID)
		}
	}
	check("owner", f.ann, AccessOwner, true)
	check("signed out", "", AccessPublic, false)
	check("signed in without share", f.bob, AccessPublic, false)
	f.share("s1", work.ID, f.bob, "read")
	check("read share", f.bob, AccessRead, false)
	f.exec(`UPDATE shares SET level = 'edit' WHERE id = 's1'`)
	check("edit share", f.bob, AccessEdit, true)

	f.exec(`INSERT INTO user_groups (id, name, created_at, updated_at) VALUES ('g', 'Family', '', '')`)
	f.exec(`INSERT INTO user_group_members (group_id, user_id, role, joined_at) VALUES ('g', ?, 'member', '')`, carol)
	f.exec(`INSERT INTO shares (id, owner_id, dashboard_id, group_id, level, created_at) VALUES ('s2', ?, ?, 'g', 'read', '')`, f.ann, work.ID)
	f.share("s3", work.ID, carol, "edit")
	check("read through group, edit directly", carol, AccessEdit, true)

	// An editor of an account scheduled for deletion can't save.
	f.exec(`UPDATE users SET delete_after = '2099-01-01T00:00:00.000Z' WHERE id = ?`, f.ann)
	if _, err := f.s.SaveLayout(f.ctx, f.bob, work.ID, 0, false, []Widget{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("editor of a deleting owner: %v, want ErrNotFound", err)
	}
}

func TestEditorSavesLayout(t *testing.T) {
	f := newFixture(t)
	withProbe(f)
	work := f.create(f.ann, Fields{Title: "Work", Slug: "work"})
	l := f.save(f.ann, work.ID, 0, false, sec(6, "S", probe("", "a1", false), probe("", "a2", true)))
	if _, err := f.s.SaveLayout(f.ctx, f.bob, work.ID, l.Version, false, l.Sections); !errors.Is(err, ErrNotFound) {
		t.Fatalf("save without share: %v, want ErrNotFound", err)
	}
	f.share("s1", work.ID, f.bob, "read")
	if _, err := f.s.SaveLayout(f.ctx, f.bob, work.ID, l.Version, false, l.Sections); !errors.Is(err, ErrNotFound) {
		t.Fatalf("save with read share: %v, want ErrNotFound", err)
	}
	f.exec(`UPDATE shares SET level = 'edit' WHERE id = 's1'`)

	v := f.lookup("ann", "work", f.bob)
	a1 := v.Sections[0].Children[0]
	a2 := v.Sections[0].Children[1]
	if a1.State != StateOK || a1.Mine || a1.Data != f.ann+"/false" || a1.Owner == nil || a1.Owner.Slug != "ann" {
		t.Fatalf("Ann's widget for Bob = %+v", a1)
	}
	if a2.State != StateHidden || a2.Config != nil || a2.Data != nil || a2.Owner == nil {
		t.Fatalf("Ann's private widget for Bob = %+v", a2)
	}

	// Bob adds a widget, resizes Ann's and tries to change its settings.
	tree := v.Sections
	tree[0].Children[0].Config = json.RawMessage(`{"name":"a1","private":true}`)
	tree[0].Children[0].Width = 3
	tree[0].Children = append(tree[0].Children, probe("", "b1", false))
	l = f.save(f.bob, work.ID, v.LayoutVersion, false, tree...)
	got := content(l.Sections)
	if got["b1"].Data != f.bob+"/true" || !got["b1"].Mine || f.ownerOf(got["b1"].ID) != f.bob {
		t.Fatalf("Bob's widget = %+v", got["b1"])
	}
	if got["a1"].Width != 3 || string(got["a1"].Config) != `{"name":"a1","private":false}` || f.ownerOf(got["a1"].ID) != f.ann {
		t.Fatalf("Ann's widget after Bob's save = %+v", got["a1"])
	}
	if f.ownerOf(l.Sections[0].ID) != f.ann {
		t.Fatal("the section doesn't belong to Ann any more")
	}

	// Bob can't delete Ann's widget or change its kind, but his own.
	withoutA1 := []Widget{l.Sections[0]}
	withoutA1[0].Children = l.Sections[0].Children[1:]
	if _, err := f.s.SaveLayout(f.ctx, f.bob, work.ID, l.Version, false, withoutA1); !errors.Is(err, ErrLayoutForbidden) {
		t.Fatalf("Bob deletes Ann's widget: %v, want ErrLayoutForbidden", err)
	}
	if _, err := f.s.SaveLayout(f.ctx, f.bob, work.ID, l.Version, false, nil); !errors.Is(err, ErrLayoutForbidden) {
		t.Fatalf("Bob deletes the section with Ann's widgets: %v, want ErrLayoutForbidden", err)
	}
	changed := []Widget{l.Sections[0]}
	changed[0].Children = append([]Widget{}, l.Sections[0].Children...)
	changed[0].Children[0].Kind = "note"
	if _, err := f.s.SaveLayout(f.ctx, f.bob, work.ID, l.Version, false, changed); !errors.Is(err, ErrInvalidLayout) {
		t.Fatalf("Bob changes the kind of Ann's widget: %v, want ErrInvalidLayout", err)
	}
	withoutB1 := []Widget{l.Sections[0]}
	withoutB1[0].Children = l.Sections[0].Children[:2]
	l = f.save(f.bob, work.ID, l.Version, false, withoutB1...)
	if _, ok := content(l.Sections)["b1"]; ok {
		t.Fatal("Bob's widget is still there")
	}

	// Ann deletes Bob's widget.
	l = f.save(f.bob, work.ID, l.Version, false, sec(6, "S", append(l.Sections[0].Children, probe("", "b2", false))...))
	l = f.save(f.ann, work.ID, l.Version, false, sec(6, "S", probe(content(l.Sections)["a1"].ID, "a1", false)))
	if len(l.Sections[0].Children) != 1 {
		t.Fatalf("after Ann's save = %+v", l.Sections[0].Children)
	}
}

func TestOthersWidgetsAreNeverPublic(t *testing.T) {
	f := newFixture(t)
	withProbe(f)
	carol := f.user("carol@example.org", "carol")
	dave := f.user("dave@example.org", "dave")
	if _, err := users.NewStore(f.s.DB).SetSlug(f.ctx, f.bob, "bob"); err != nil {
		t.Fatal(err)
	}
	work := f.create(f.ann, Fields{Title: "Work", Slug: "work", IsPublic: true})
	f.share("s1", work.ID, f.bob, "edit")
	f.share("s2", work.ID, dave, "read")
	l := f.save(f.ann, work.ID, 0, false, sec(6, "S", probe("", "a1", false)))
	l = f.save(f.bob, work.ID, l.Version, false, sec(6, "S", append(l.Sections[0].Children, probe("", "b1", false), probe("", "b2", true))...))

	for name, viewer := range map[string]string{"signed out": "", "without share": carol} {
		got := content(f.lookup("ann", "work", viewer).Sections)
		if len(got) != 1 || got["a1"].ID == "" {
			t.Errorf("%s sees %v, want only Ann's widget", name, got)
		}
	}
	reader := content(f.lookup("ann", "work", dave).Sections)
	if len(reader) != 2 || reader["b1"].Data != f.bob+"/false" || reader["b1"].Owner != nil {
		t.Errorf("reader sees %+v, want Ann's and Bob's shown widget without owner", reader)
	}
	owner := f.lookup("ann", "work", f.ann).Sections[0].Children
	if owner[1].Data != f.bob+"/false" || owner[1].Owner == nil || owner[1].Owner.Slug != "bob" {
		t.Errorf("Ann sees Bob's widget as %+v", owner[1])
	}
	if owner[2].State != StateHidden || owner[2].Config != nil {
		t.Errorf("Ann sees Bob's private widget as %+v", owner[2])
	}
	data, _ := json.Marshal(owner[2])
	if strings.Contains(string(data), "config") || strings.Contains(string(data), "b2") {
		t.Errorf("placeholder JSON = %s", data)
	}

	// Bob loses edit access: his widgets are unavailable, and still never public.
	f.exec(`UPDATE shares SET level = 'read' WHERE id = 's1'`)
	owner = f.lookup("ann", "work", f.ann).Sections[0].Children
	if owner[1].State != StateUnavailable || owner[1].Config != nil || owner[1].Data != nil || owner[1].Owner.Slug != "bob" {
		t.Errorf("Ann sees Bob's widget without access as %+v", owner[1])
	}
	reader = content(f.lookup("ann", "work", dave).Sections)
	if len(reader) != 3 {
		t.Errorf("reader sees %d widgets, want Ann's and Bob's two unavailable ones", len(reader))
	}
	for _, w := range reader {
		if w.ID != reader["a1"].ID && (w.State != StateUnavailable || w.Owner != nil) {
			t.Errorf("reader sees Bob's widget as %+v", w)
		}
	}
	if got := content(f.lookup("ann", "work", "").Sections); len(got) != 1 {
		t.Errorf("signed out sees %d widgets, want 1", len(got))
	}

	// Access back, also while Bob's account is scheduled for deletion.
	f.exec(`UPDATE shares SET level = 'edit' WHERE id = 's1'`)
	f.exec(`UPDATE users SET delete_after = '2099-01-01T00:00:00.000Z' WHERE id = ?`, f.bob)
	if got := content(f.lookup("ann", "work", dave).Sections)["b1"]; got.State != StateOK || got.Data != f.bob+"/false" {
		t.Errorf("Bob's widget with access back = %+v", got)
	}
}

func TestOverrideKeepsWhatTheSaverHasNotSeen(t *testing.T) {
	f := newFixture(t)
	withProbe(f)
	work := f.create(f.ann, Fields{Title: "Work", Slug: "work"})
	f.share("s1", work.ID, f.bob, "edit")
	base := f.save(f.ann, work.ID, 0, false, sec(6, "Top", probe("", "a1", false)), sec(6, "Tools"))

	// Bob adds a widget to "Tools" while Ann deletes "Tools" in her draft.
	tools := base.Sections[1]
	tools.Children = []Widget{probe("", "b1", false)}
	f.save(f.bob, work.ID, base.Version, false, base.Sections[0], tools)

	draft := []Widget{base.Sections[0]}
	if _, err := f.s.SaveLayout(f.ctx, f.ann, work.ID, base.Version, false, draft); !errors.Is(err, ErrLayoutConflict) {
		t.Fatalf("save on an old version: %v, want ErrLayoutConflict", err)
	}
	l := f.save(f.ann, work.ID, base.Version, true, draft...)
	if titles(l.Sections) != "Top(-,-)" || content(l.Sections)["b1"].Data != f.bob+"/false" {
		t.Fatalf("after override = %s %+v", titles(l.Sections), content(l.Sections))
	}

	// Ann deletes her widget; Bob's override with an older draft doesn't
	// bring it back, and an unknown section ID becomes a new section.
	old := l
	l = f.save(f.ann, work.ID, l.Version, false, sec(6, "Top", content(l.Sections)["b1"]))
	stale := append([]Widget{}, old.Sections...)
	stale = append(stale, Widget{ID: "no-such-section", Kind: KindSection, Width: 6, Title: ptr("New")})
	l = f.save(f.bob, work.ID, old.Version, true, stale...)
	if _, ok := content(l.Sections)["a1"]; ok || titles(l.Sections) != "Top(-),New" {
		t.Fatalf("after Bob's override = %s", titles(l.Sections))
	}
	if l.Sections[1].ID == "no-such-section" {
		t.Fatal("the unknown section ID was kept")
	}

	// An unseen widget whose section is gone and with no section left ends up
	// in a new top-level section.
	before := l
	l = f.save(f.bob, work.ID, l.Version, false, append(l.Sections, sec(6, "More", probe("", "b2", false)))...)
	l = f.save(f.ann, work.ID, before.Version, true)
	if len(l.Sections) != 1 || l.Sections[0].Title != nil || content(l.Sections)["b2"].ID == "" {
		t.Fatalf("after deleting everything = %s %+v", titles(l.Sections), content(l.Sections))
	}
}

func TestImportedWidgetsBelongToTheImporter(t *testing.T) {
	f := newFixture(t)
	withProbe(f)
	d, _, err := f.s.ImportTx(f.ctx, f.s.DB, f.bob, "Imported", "imported", DefaultColumns,
		[]Widget{sec(6, "S", probe("w-from-file", "x", false))})
	if err != nil {
		t.Fatal(err)
	}
	var n int
	if err := f.s.DB.QueryRow(`SELECT COUNT(*) FROM dashboard_widgets WHERE dashboard_id = ? AND owner_id = ? AND id <> 'w-from-file'`,
		d.ID, f.bob).Scan(&n); err != nil || n != 2 {
		t.Fatalf("widgets owned by the importer = %d, %v; want 2", n, err)
	}
}
