// Package export builds the download of all data of a user (openspec change
// export-all-data): a JSON document in the Boardly export format, optionally
// packed into a ZIP archive together with the user's image and attachment
// files.
//
// The types in this file define version 1 of the format. They are separate
// from the API types on purpose, so that API changes don't silently change
// the export; a change of their shape needs a new version.
package export

import (
	"encoding/json"

	"boardly/internal/notes"
)

// Format and Version identify the export document.
const (
	Format  = "boardly"
	Version = 6
)

// Document is an export of all data of one user. Times are RFC 3339 in UTC.
type Document struct {
	Format         string        `json:"format"`
	Version        int           `json:"version"`
	ExportedAt     string        `json:"exportedAt"`
	WithFiles      bool          `json:"withFiles"`
	Profile        Profile       `json:"profile"`
	Favourites     *Node         `json:"favourites"`
	Tags           []Tag         `json:"tags"`
	Dashboards     []Dashboard   `json:"dashboards"`
	NoteCategories []Category    `json:"noteCategories"`
	Notes          []Note        `json:"notes"`
	TodoProjects   []TodoProject `json:"todoProjects"`
	TodoSections   []TodoSection `json:"todoSections"`
	Todos          []Todo        `json:"todos"`
	MediaSources   []MediaSource `json:"mediaSources"`
	Feeds          []Feed        `json:"feeds"`
	FeedItems      []FeedItem    `json:"feedItems"`
	Images         []Image       `json:"images"`
	Attachments    []Attachment  `json:"attachments"`
}

// Profile holds the account settings of the user.
type Profile struct {
	Email                 string  `json:"email"`
	Name                  *string `json:"name"`
	Slug                  *string `json:"slug"`
	CreatedAt             string  `json:"createdAt"`
	DefaultFolderID       *string `json:"defaultFolderId"`
	DefaultNoteCategoryID *string `json:"defaultNoteCategoryId"`
	// InboxProjectID is the user's inbox todo project. Exports before
	// version 6 have none.
	InboxProjectID *string `json:"inboxProjectId"`
}

// Node is a folder or a link of the favourites tree.
type Node struct {
	ID        string
	Kind      string // "folder" or "link"
	Title     *string
	CreatedAt string
	UpdatedAt string

	// Links only.
	URL            string
	Description    *string
	Tags           []string
	PreviewImageID *string
	// OfflineCopy is nil when the link has no offline copy with a part.
	OfflineCopy *OfflineCopy

	// Folders only, in their order.
	Children []*Node
}

// MarshalJSON writes a folder with its children and a link with its link fields.
func (n *Node) MarshalJSON() ([]byte, error) {
	if n.Kind == "folder" {
		children := n.Children
		if children == nil {
			children = []*Node{}
		}
		return json.Marshal(struct {
			ID        string  `json:"id"`
			Kind      string  `json:"kind"`
			Title     *string `json:"title"`
			CreatedAt string  `json:"createdAt"`
			UpdatedAt string  `json:"updatedAt"`
			Children  []*Node `json:"children"`
		}{n.ID, n.Kind, n.Title, n.CreatedAt, n.UpdatedAt, children})
	}
	tags := n.Tags
	if tags == nil {
		tags = []string{}
	}
	return json.Marshal(struct {
		ID             string       `json:"id"`
		Kind           string       `json:"kind"`
		URL            string       `json:"url"`
		Title          *string      `json:"title"`
		Description    *string      `json:"description"`
		Tags           []string     `json:"tags"`
		PreviewImageID *string      `json:"previewImageId"`
		OfflineCopy    *OfflineCopy `json:"offlineCopy"`
		CreatedAt      string       `json:"createdAt"`
		UpdatedAt      string       `json:"updatedAt"`
	}{n.ID, n.Kind, n.URL, n.Title, n.Description, tags, n.PreviewImageID, n.OfflineCopy, n.CreatedAt, n.UpdatedAt})
}

// UnmarshalJSON reads a folder or a link as MarshalJSON writes it.
func (n *Node) UnmarshalJSON(data []byte) error {
	var v struct {
		ID             string       `json:"id"`
		Kind           string       `json:"kind"`
		Title          *string      `json:"title"`
		CreatedAt      string       `json:"createdAt"`
		UpdatedAt      string       `json:"updatedAt"`
		URL            string       `json:"url"`
		Description    *string      `json:"description"`
		Tags           []string     `json:"tags"`
		PreviewImageID *string      `json:"previewImageId"`
		OfflineCopy    *OfflineCopy `json:"offlineCopy"`
		Children       []*Node      `json:"children"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	*n = Node{
		ID: v.ID, Kind: v.Kind, Title: v.Title, CreatedAt: v.CreatedAt, UpdatedAt: v.UpdatedAt,
		URL: v.URL, Description: v.Description, Tags: v.Tags, PreviewImageID: v.PreviewImageID,
		OfflineCopy: v.OfflineCopy, Children: v.Children,
	}
	return nil
}

// OfflineCopy is the offline copy of a link: when it was captured, the
// page title, and the paths of its article and screenshot in the archive,
// nil without files or when the copy doesn't have that part. Its state
// (pending, failed) isn't exported.
type OfflineCopy struct {
	CapturedAt string  `json:"capturedAt"`
	Title      *string `json:"title"`
	Article    *string `json:"article"`
	Screenshot *string `json:"screenshot"`

	// The stored files, for the archive.
	articleID, screenshotID string
}

// Tag is a tag of the user, used or not.
type Tag struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt string `json:"createdAt"`
}

// Dashboard is a dashboard with its widgets.
type Dashboard struct {
	ID               string    `json:"id"`
	Slug             string    `json:"slug"`
	Title            string    `json:"title"`
	IsDefault        bool      `json:"isDefault"`
	IsPublic         bool      `json:"isPublic"`
	DesktopColumns   int       `json:"desktopColumns"`
	MobileColumns    int       `json:"mobileColumns"`
	MobileBreakpoint int       `json:"mobileBreakpoint"`
	CreatedAt        string    `json:"createdAt"`
	UpdatedAt        string    `json:"updatedAt"`
	Widgets          []*Widget `json:"widgets"`
}

// Widget is a section or a content widget with its configuration as stored.
type Widget struct {
	ID       string          `json:"id"`
	Kind     string          `json:"kind"`
	Width    int             `json:"width"`
	Config   json.RawMessage `json:"config"`
	Children []*Widget       `json:"children,omitempty"`
}

// Category is a note category.
type Category struct {
	ID        string      `json:"id"`
	ParentID  *string     `json:"parentId"`
	Title     string      `json:"title"`
	Icon      *notes.Icon `json:"icon"`
	Color     *string     `json:"color"`
	CreatedAt string      `json:"createdAt"`
	UpdatedAt string      `json:"updatedAt"`
}

// Note is a note with its content document as stored.
type Note struct {
	ID            string          `json:"id"`
	CategoryID    *string         `json:"categoryId"`
	Title         *string         `json:"title"`
	Icon          *notes.Icon     `json:"icon"`
	Color         *string         `json:"color"`
	Content       json.RawMessage `json:"content"`
	Pinned        bool            `json:"pinned"`
	Archived      bool            `json:"archived"`
	AttachmentIDs []string        `json:"attachmentIds"`
	CreatedAt     string          `json:"createdAt"`
	UpdatedAt     string          `json:"updatedAt"`
	// JournalStart is the start of a journal from a CalDAV client, or nil.
	JournalStart *notes.JournalStart `json:"journalStart"`
	// Calendar is the note's CalDAV data, or nil when it has none beyond
	// the defaults (its ID as UID, "<id>.ics" as resource name).
	Calendar *TodoCalendar `json:"calendar"`
}

// TodoProject is a todo project. Exports before version 5 have none.
type TodoProject struct {
	ID        string  `json:"id"`
	ParentID  *string `json:"parentId"`
	Title     string  `json:"title"`
	Color     *string `json:"color"`
	Position  int     `json:"position"`
	CreatedAt string  `json:"createdAt"`
	UpdatedAt string  `json:"updatedAt"`
}

// TodoSection is a section of a todo project.
type TodoSection struct {
	ID        string `json:"id"`
	ProjectID string `json:"projectId"`
	Title     string `json:"title"`
	Position  int    `json:"position"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

// Todo is a todo with its description document as stored.
type Todo struct {
	ID          string          `json:"id"`
	ProjectID   string          `json:"projectId"`
	SectionID   *string         `json:"sectionId"`
	ParentID    *string         `json:"parentId"`
	Position    int             `json:"position"`
	Title       string          `json:"title"`
	Description json.RawMessage `json:"description"`
	Priority    string          `json:"priority"`
	Due         *TodoDue        `json:"due"`
	Done        bool            `json:"done"`
	CompletedAt *string         `json:"completedAt"`
	CreatedAt   string          `json:"createdAt"`
	UpdatedAt   string          `json:"updatedAt"`
	// Calendar is the todo's CalDAV data, or nil when it has none beyond
	// the defaults (its ID as UID, "<id>.ics" as resource name).
	Calendar *TodoCalendar `json:"calendar"`
}

// TodoCalendar is a todo's or note's CalDAV data: its UID, its resource
// name, and its calendar data stored as received from a client as iCalendar
// text, or nil.
type TodoCalendar struct {
	UID          string  `json:"uid"`
	ResourceName string  `json:"resourceName"`
	Data         *string `json:"data"`
}

// TodoDue is a todo's due date: a date, and an optional time and time zone.
type TodoDue struct {
	Date     string  `json:"date"`
	Time     *string `json:"time"`
	TimeZone *string `json:"timeZone"`
}

// MediaSource is a media source, such as a radio station.
type MediaSource struct {
	ID        string      `json:"id"`
	Kind      string      `json:"kind"`
	Title     string      `json:"title"`
	URL       string      `json:"url"`
	Icon      *notes.Icon `json:"icon"`
	Position  int         `json:"position"`
	CreatedAt string      `json:"createdAt"`
	UpdatedAt string      `json:"updatedAt"`
}

// Feed is a feed the user subscribes to or has flagged or listened items in. ID is the
// subscription's ID, or the feed's without a subscription.
type Feed struct {
	ID          string      `json:"id"`
	URL         string      `json:"url"`
	Title       string      `json:"title"`
	CustomTitle *string     `json:"customTitle"`
	Icon        *notes.Icon `json:"icon"`
	Position    *int        `json:"position"`
	Subscribed  bool        `json:"subscribed"`
	// Paused is false without a subscription. Exports before version 4 don't
	// have it, which imports as not paused.
	Paused bool `json:"paused"`
}

// FeedItem is an item the user flagged or has a listen record of. FeedID is the ID of its Feed, and
// GUID is the item's identity within it.
type FeedItem struct {
	FeedID      string          `json:"feedId"`
	GUID        string          `json:"guid"`
	Title       string          `json:"title"`
	Link        *string         `json:"link"`
	Summary     *string         `json:"summary"`
	PublishedAt string          `json:"publishedAt"`
	Audio       *FeedItemAudio  `json:"audio"`
	ReadLaterAt *string         `json:"readLaterAt"`
	LikedAt     *string         `json:"likedAt"`
	Listen      *FeedItemListen `json:"listen"`
}

// FeedItemListen is the user's listen record of an episode.
type FeedItemListen struct {
	PositionSeconds int     `json:"positionSeconds"`
	DurationSeconds *int    `json:"durationSeconds"`
	StartedAt       string  `json:"startedAt"`
	UpdatedAt       string  `json:"updatedAt"`
	FinishedAt      *string `json:"finishedAt"`
}

// FeedItemAudio is the file of a podcast episode.
type FeedItemAudio struct {
	URL             string  `json:"url"`
	Type            *string `json:"type"`
	DurationSeconds *int    `json:"durationSeconds"`
}

// Image is an image the user uploaded or a link preview fetched for them.
// File is its path in the export archive, or nil.
type Image struct {
	ID          string  `json:"id"`
	Source      string  `json:"source"`
	ContentType string  `json:"contentType"`
	Size        int64   `json:"size"`
	CreatedAt   string  `json:"createdAt"`
	File        *string `json:"file"`
}

// Attachment is a note attachment that isn't deleted. File is its path in the
// export archive, or nil.
type Attachment struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	ContentType string  `json:"contentType"`
	Size        int64   `json:"size"`
	CreatedAt   string  `json:"createdAt"`
	File        *string `json:"file"`
}
