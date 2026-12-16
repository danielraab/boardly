package export

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"boardly/internal/blobs"
	"boardly/internal/db"
	"boardly/internal/notes"
)

// ErrNoUser is returned for a user that doesn't exist.
var ErrNoUser = errors.New("user not found")

// Service builds exports. ImageFiles, AttachmentFiles and OfflineFiles are
// where the files of images, attachments and offline copies are kept.
type Service struct {
	DB              *sql.DB
	ImageFiles      blobs.Dir
	AttachmentFiles blobs.Dir
	OfflineFiles    blobs.Dir
	Now             func() time.Time
}

// Document reads all data of the user in one read-only transaction, so the
// document is a consistent snapshot. The File of every image and attachment
// is nil; WriteArchive fills them in.
func (s *Service) Document(ctx context.Context, userID string) (*Document, error) {
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	doc := &Document{
		Format:     Format,
		Version:    Version,
		ExportedAt: db.FormatTime(s.Now()),
	}
	r := reader{ctx: ctx, q: tx, userID: userID}
	for _, step := range []struct {
		name string
		read func(*Document) error
	}{
		{"profile", r.profile},
		{"favourites", r.favourites},
		{"tags", r.tags},
		{"dashboards", r.dashboards},
		{"note categories", r.categories},
		{"notes", r.notes},
		{"todo projects", r.todoProjects},
		{"todo sections", r.todoSections},
		{"todos", r.todos},
		{"media sources", r.mediaSources},
		{"feeds", r.feeds},
		{"feed items", r.feedItems},
		{"images", r.images},
		{"attachments", r.attachments},
	} {
		if err := step.read(doc); err != nil {
			if errors.Is(err, ErrNoUser) {
				return nil, err
			}
			return nil, fmt.Errorf("reading %s: %w", step.name, err)
		}
	}
	return doc, nil
}

type reader struct {
	ctx    context.Context
	q      db.Querier
	userID string
}

// each runs query for the user and calls scan for every row.
func (r reader) each(query string, scan func(*sql.Rows) error) error {
	rows, err := r.q.QueryContext(r.ctx, query, r.userID)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (r reader) profile(doc *Document) error {
	p := &doc.Profile
	err := r.q.QueryRowContext(r.ctx,
		`SELECT email, name, slug, created_at, share_folder_id, note_category_id, inbox_project_id FROM users WHERE id = ?`, r.userID,
	).Scan(&p.Email, &p.Name, &p.Slug, &p.CreatedAt, &p.DefaultFolderID, &p.DefaultNoteCategoryID, &p.InboxProjectID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNoUser
	}
	return err
}

func (r reader) favourites(doc *Document) error {
	tags := map[string][]string{}
	err := r.each(
		`SELECT nt.node_id, t.name FROM favourite_node_tags nt
		 JOIN tags t ON t.id = nt.tag_id
		 WHERE t.user_id = ? ORDER BY t.name_key, t.id`,
		func(rows *sql.Rows) error {
			var nodeID, name string
			if err := rows.Scan(&nodeID, &name); err != nil {
				return err
			}
			tags[nodeID] = append(tags[nodeID], name)
			return nil
		})
	if err != nil {
		return err
	}

	byID := map[string]*Node{}
	var order []*Node
	parents := map[*Node]string{}
	err = r.each(
		`SELECT n.id, n.parent_id, n.kind, n.title, n.url, n.description, n.preview_image_id, n.created_at, n.updated_at,
		   o.captured_at, o.title, o.article_id, o.screenshot_id
		 FROM favourite_nodes n
		 LEFT JOIN offline_copies o ON o.node_id = n.id AND o.captured_at IS NOT NULL
		   AND (o.article_id IS NOT NULL OR o.screenshot_id IS NOT NULL)
		 WHERE n.user_id = ? ORDER BY n.position, n.id`,
		func(rows *sql.Rows) error {
			n := &Node{}
			var parentID, url, captured, article, shot sql.NullString
			var offlineTitle *string
			if err := rows.Scan(&n.ID, &parentID, &n.Kind, &n.Title, &url, &n.Description, &n.PreviewImageID, &n.CreatedAt, &n.UpdatedAt,
				&captured, &offlineTitle, &article, &shot); err != nil {
				return err
			}
			n.URL = url.String
			if captured.Valid {
				n.OfflineCopy = &OfflineCopy{CapturedAt: captured.String, Title: offlineTitle,
					articleID: article.String, screenshotID: shot.String}
			}
			n.Tags = tags[n.ID]
			byID[n.ID] = n
			order = append(order, n)
			if parentID.Valid {
				parents[n] = parentID.String
			}
			return nil
		})
	if err != nil {
		return err
	}
	// Rows come ordered by position, so appending keeps each folder's order.
	for _, n := range order {
		parentID, ok := parents[n]
		if !ok {
			doc.Favourites = n
			continue
		}
		if parent := byID[parentID]; parent != nil {
			parent.Children = append(parent.Children, n)
		}
	}
	return nil
}

func (r reader) tags(doc *Document) error {
	doc.Tags = []Tag{}
	return r.each(
		`SELECT id, name, created_at FROM tags WHERE user_id = ? ORDER BY name_key, id`,
		func(rows *sql.Rows) error {
			var t Tag
			if err := rows.Scan(&t.ID, &t.Name, &t.CreatedAt); err != nil {
				return err
			}
			doc.Tags = append(doc.Tags, t)
			return nil
		})
}

func (r reader) dashboards(doc *Document) error {
	doc.Dashboards = []Dashboard{}
	index := map[string]int{}
	err := r.each(
		`SELECT id, slug, title, is_default, is_public, desktop_columns, mobile_columns, mobile_breakpoint, created_at, updated_at
		 FROM dashboards WHERE user_id = ? ORDER BY created_at, id`,
		func(rows *sql.Rows) error {
			d := Dashboard{Widgets: []*Widget{}}
			if err := rows.Scan(&d.ID, &d.Slug, &d.Title, &d.IsDefault, &d.IsPublic,
				&d.DesktopColumns, &d.MobileColumns, &d.MobileBreakpoint, &d.CreatedAt, &d.UpdatedAt); err != nil {
				return err
			}
			index[d.ID] = len(doc.Dashboards)
			doc.Dashboards = append(doc.Dashboards, d)
			return nil
		})
	if err != nil {
		return err
	}

	type widgetRow struct {
		w           *Widget
		dashboardID string
		parentID    sql.NullString
	}
	var widgets []widgetRow
	byID := map[string]*Widget{}
	err = r.each(
		`SELECT w.id, w.dashboard_id, w.parent_id, w.kind, w.width, w.config
		 FROM dashboard_widgets w JOIN dashboards d ON d.id = w.dashboard_id
		 WHERE d.user_id = ? AND w.owner_id = d.user_id ORDER BY w.position, w.id`,
		func(rows *sql.Rows) error {
			row := widgetRow{w: &Widget{}}
			var config string
			if err := rows.Scan(&row.w.ID, &row.dashboardID, &row.parentID, &row.w.Kind, &row.w.Width, &config); err != nil {
				return err
			}
			row.w.Config = json.RawMessage(config)
			byID[row.w.ID] = row.w
			widgets = append(widgets, row)
			return nil
		})
	if err != nil {
		return err
	}
	for _, row := range widgets {
		if row.parentID.Valid {
			if parent := byID[row.parentID.String]; parent != nil {
				parent.Children = append(parent.Children, row.w)
			}
			continue
		}
		if i, ok := index[row.dashboardID]; ok {
			doc.Dashboards[i].Widgets = append(doc.Dashboards[i].Widgets, row.w)
		}
	}
	return nil
}

func (r reader) categories(doc *Document) error {
	doc.NoteCategories = []Category{}
	return r.each(
		`SELECT id, parent_id, title, icon_symbol, icon_image_id, color, created_at, updated_at
		 FROM note_categories WHERE user_id = ? ORDER BY created_at, id`,
		func(rows *sql.Rows) error {
			var c Category
			var symbol, imageID *string
			if err := rows.Scan(&c.ID, &c.ParentID, &c.Title, &symbol, &imageID, &c.Color, &c.CreatedAt, &c.UpdatedAt); err != nil {
				return err
			}
			c.Icon = notes.IconOf(symbol, imageID)
			doc.NoteCategories = append(doc.NoteCategories, c)
			return nil
		})
}

func (r reader) notes(doc *Document) error {
	attachmentIDs := map[string][]string{}
	err := r.each(
		`SELECT na.note_id, na.attachment_id FROM note_attachments na
		 JOIN notes n ON n.id = na.note_id
		 WHERE n.user_id = ? ORDER BY na.position, na.attachment_id`,
		func(rows *sql.Rows) error {
			var noteID, attachmentID string
			if err := rows.Scan(&noteID, &attachmentID); err != nil {
				return err
			}
			attachmentIDs[noteID] = append(attachmentIDs[noteID], attachmentID)
			return nil
		})
	if err != nil {
		return err
	}

	doc.Notes = []Note{}
	return r.each(
		`SELECT id, category_id, title, icon_symbol, icon_image_id, color, content, pinned, archived, created_at, updated_at,
			uid, dav_name, ical_extra, journal_date, journal_time, journal_tz
		 FROM notes WHERE user_id = ? ORDER BY created_at, id`,
		func(rows *sql.Rows) error {
			var n Note
			var symbol, imageID, date, clock, zone *string
			var content string
			var cal TodoCalendar
			if err := rows.Scan(&n.ID, &n.CategoryID, &n.Title, &symbol, &imageID, &n.Color, &content,
				&n.Pinned, &n.Archived, &n.CreatedAt, &n.UpdatedAt,
				&cal.UID, &cal.ResourceName, &cal.Data, &date, &clock, &zone); err != nil {
				return err
			}
			if cal.Data != nil || cal.UID != n.ID || cal.ResourceName != n.ID+".ics" {
				n.Calendar = &cal
			}
			if date != nil {
				n.JournalStart = &notes.JournalStart{Date: *date, Time: clock, TimeZone: zone}
			}
			n.Icon = notes.IconOf(symbol, imageID)
			n.Content = json.RawMessage(content)
			n.AttachmentIDs = attachmentIDs[n.ID]
			if n.AttachmentIDs == nil {
				n.AttachmentIDs = []string{}
			}
			doc.Notes = append(doc.Notes, n)
			return nil
		})
}

func (r reader) todoProjects(doc *Document) error {
	doc.TodoProjects = []TodoProject{}
	return r.each(
		`SELECT id, parent_id, title, color, position, created_at, updated_at
		 FROM todo_projects WHERE user_id = ? ORDER BY parent_id IS NOT NULL, parent_id, position, id`,
		func(rows *sql.Rows) error {
			var p TodoProject
			if err := rows.Scan(&p.ID, &p.ParentID, &p.Title, &p.Color, &p.Position, &p.CreatedAt, &p.UpdatedAt); err != nil {
				return err
			}
			doc.TodoProjects = append(doc.TodoProjects, p)
			return nil
		})
}

func (r reader) todoSections(doc *Document) error {
	doc.TodoSections = []TodoSection{}
	return r.each(
		`SELECT s.id, s.project_id, s.title, s.position, s.created_at, s.updated_at
		 FROM todo_sections s JOIN todo_projects p ON p.id = s.project_id
		 WHERE p.user_id = ? ORDER BY s.project_id, s.position, s.id`,
		func(rows *sql.Rows) error {
			var sec TodoSection
			if err := rows.Scan(&sec.ID, &sec.ProjectID, &sec.Title, &sec.Position, &sec.CreatedAt, &sec.UpdatedAt); err != nil {
				return err
			}
			doc.TodoSections = append(doc.TodoSections, sec)
			return nil
		})
}

func (r reader) todos(doc *Document) error {
	doc.Todos = []Todo{}
	return r.each(
		`SELECT t.id, t.project_id, t.section_id, t.parent_id, t.position, t.title, t.description, t.priority,
			t.due_date, t.due_time, t.due_tz, t.done, t.completed_at, t.created_at, t.updated_at,
			t.uid, t.dav_name, t.ical_extra
		 FROM todos t JOIN todo_projects p ON p.id = t.project_id
		 WHERE p.user_id = ?
		 ORDER BY t.project_id, t.section_id IS NOT NULL, t.section_id, t.parent_id IS NOT NULL, t.parent_id, t.position, t.id`,
		func(rows *sql.Rows) error {
			var t Todo
			var description, dueDate, dueTime, dueTZ *string
			var cal TodoCalendar
			if err := rows.Scan(&t.ID, &t.ProjectID, &t.SectionID, &t.ParentID, &t.Position, &t.Title, &description,
				&t.Priority, &dueDate, &dueTime, &dueTZ, &t.Done, &t.CompletedAt, &t.CreatedAt, &t.UpdatedAt,
				&cal.UID, &cal.ResourceName, &cal.Data); err != nil {
				return err
			}
			if cal.Data != nil || cal.UID != t.ID || cal.ResourceName != t.ID+".ics" {
				t.Calendar = &cal
			}
			t.Description = json.RawMessage("null")
			if description != nil {
				t.Description = json.RawMessage(*description)
			}
			if dueDate != nil {
				t.Due = &TodoDue{Date: *dueDate, Time: dueTime, TimeZone: dueTZ}
			}
			doc.Todos = append(doc.Todos, t)
			return nil
		})
}

func (r reader) mediaSources(doc *Document) error {
	doc.MediaSources = []MediaSource{}
	return r.each(
		`SELECT id, kind, title, url, icon_symbol, icon_image_id, position, created_at, updated_at
		 FROM media_sources WHERE user_id = ? ORDER BY position, id`,
		func(rows *sql.Rows) error {
			var m MediaSource
			var symbol, imageID *string
			if err := rows.Scan(&m.ID, &m.Kind, &m.Title, &m.URL, &symbol, &imageID, &m.Position, &m.CreatedAt, &m.UpdatedAt); err != nil {
				return err
			}
			m.Icon = notes.IconOf(symbol, imageID)
			doc.MediaSources = append(doc.MediaSources, m)
			return nil
		})
}

func (r reader) feeds(doc *Document) error {
	doc.Feeds = []Feed{}
	return r.each(
		`WITH me (id) AS (SELECT ?)
		 SELECT COALESCE(s.id, f.id), f.url, f.title, s.custom_title, s.icon_symbol, s.icon_image_id, s.position, s.id IS NOT NULL, s.paused_at IS NOT NULL
		 FROM feeds f, me LEFT JOIN feed_subscriptions s ON s.feed_id = f.id AND s.user_id = me.id
		 WHERE s.id IS NOT NULL OR EXISTS (
		   SELECT 1 FROM feed_item_flags fl JOIN feed_items i ON i.id = fl.item_id
		   WHERE fl.user_id = me.id AND i.feed_id = f.id) OR EXISTS (
		   SELECT 1 FROM feed_item_listens ls JOIN feed_items i ON i.id = ls.item_id
		   WHERE ls.user_id = me.id AND i.feed_id = f.id)
		 ORDER BY s.position IS NULL, s.position, f.id`,
		func(rows *sql.Rows) error {
			var f Feed
			var symbol, imageID *string
			if err := rows.Scan(&f.ID, &f.URL, &f.Title, &f.CustomTitle, &symbol, &imageID, &f.Position, &f.Subscribed, &f.Paused); err != nil {
				return err
			}
			f.Icon = notes.IconOf(symbol, imageID)
			doc.Feeds = append(doc.Feeds, f)
			return nil
		})
}

func (r reader) feedItems(doc *Document) error {
	doc.FeedItems = []FeedItem{}
	return r.each(
		`WITH me (id) AS (SELECT ?),
		 mine (item_id) AS (
		   SELECT item_id FROM feed_item_flags WHERE user_id = (SELECT id FROM me)
		   UNION SELECT item_id FROM feed_item_listens WHERE user_id = (SELECT id FROM me))
		 SELECT COALESCE(s.id, i.feed_id), i.identity, i.title, i.link, i.summary, i.item_time,
		   i.audio_url, i.audio_type, i.audio_seconds, fl.read_later_at, fl.liked_at,
		   ls.position_seconds, ls.duration_seconds, ls.started_at, ls.updated_at, ls.finished_at
		 FROM mine JOIN me
		 JOIN feed_items i ON i.id = mine.item_id
		 LEFT JOIN feed_item_flags fl ON fl.item_id = i.id AND fl.user_id = me.id
		 LEFT JOIN feed_item_listens ls ON ls.item_id = i.id AND ls.user_id = me.id
		 LEFT JOIN feed_subscriptions s ON s.feed_id = i.feed_id AND s.user_id = me.id
		 ORDER BY i.item_time, i.id`,
		func(rows *sql.Rows) error {
			var it FeedItem
			var audioURL, audioType *string
			var seconds, position *int
			var listen FeedItemListen
			var started, updated *string
			if err := rows.Scan(&it.FeedID, &it.GUID, &it.Title, &it.Link, &it.Summary, &it.PublishedAt,
				&audioURL, &audioType, &seconds, &it.ReadLaterAt, &it.LikedAt,
				&position, &listen.DurationSeconds, &started, &updated, &listen.FinishedAt); err != nil {
				return err
			}
			if position != nil && started != nil && updated != nil {
				listen.PositionSeconds, listen.StartedAt, listen.UpdatedAt = *position, *started, *updated
				it.Listen = &listen
			}
			if audioURL != nil {
				it.Audio = &FeedItemAudio{URL: *audioURL, Type: audioType, DurationSeconds: seconds}
			}
			doc.FeedItems = append(doc.FeedItems, it)
			return nil
		})
}

func (r reader) images(doc *Document) error {
	doc.Images = []Image{}
	return r.each(
		`SELECT id, source, content_type, size, created_at FROM images
		 WHERE user_id = ? AND source IN ('upload', 'preview') ORDER BY created_at, id`,
		func(rows *sql.Rows) error {
			var img Image
			if err := rows.Scan(&img.ID, &img.Source, &img.ContentType, &img.Size, &img.CreatedAt); err != nil {
				return err
			}
			doc.Images = append(doc.Images, img)
			return nil
		})
}

func (r reader) attachments(doc *Document) error {
	doc.Attachments = []Attachment{}
	return r.each(
		`SELECT id, name, content_type, size, created_at FROM attachments
		 WHERE user_id = ? AND deleted_at IS NULL ORDER BY created_at, id`,
		func(rows *sql.Rows) error {
			var a Attachment
			if err := rows.Scan(&a.ID, &a.Name, &a.ContentType, &a.Size, &a.CreatedAt); err != nil {
				return err
			}
			doc.Attachments = append(doc.Attachments, a)
			return nil
		})
}
