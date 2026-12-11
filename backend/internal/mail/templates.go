package mail

import (
	"bytes"
	"embed"
	htmltemplate "html/template"
	"io/fs"
	"strings"
	texttemplate "text/template"
)

//go:embed templates
var templateFiles embed.FS

// DefaultLocale is used when a message is requested in a locale without templates.
const DefaultLocale = "en"

// DefaultAppName names the product when MagicLinkData.AppName is empty.
const DefaultAppName = "Boardly"

// MagicLinkData fills the magic-link templates.
type MagicLinkData struct {
	// AppName is the product name the email shows, DefaultAppName if empty.
	AppName string
	Link    string
	// Code is the one-time code as shown to the reader, such as "K7Q-4MZ".
	Code         string
	ValidMinutes int
}

// RenderMagicLink renders the sign-in email for the locale, falling back to English.
func RenderMagicLink(locale, to string, data MagicLinkData) (Message, error) {
	if data.AppName == "" {
		data.AppName = DefaultAppName
	}
	return render("magic_link", locale, to, data)
}

// RegistrationClosedData fills the registration-closed templates.
type RegistrationClosedData struct {
	// AppName is the product name the email shows, DefaultAppName if empty.
	AppName string
}

// RenderRegistrationClosed renders the email that tells an address without an
// account that registration is closed, for the locale, falling back to English.
func RenderRegistrationClosed(locale, to string, data RegistrationClosedData) (Message, error) {
	if data.AppName == "" {
		data.AppName = DefaultAppName
	}
	return render("registration_closed", locale, to, data)
}

// render renders the templates called name for the locale, falling back to English.
// The txt template defines "subject" and "body"; the html template is the HTML part.
func render(name, locale, to string, data any) (Message, error) {
	if _, err := fs.Stat(templateFiles, "templates/"+locale+"/"+name+".txt"); err != nil || strings.ContainsAny(locale, "./") {
		locale = DefaultLocale
	}
	dir := "templates/" + locale + "/"

	txt, err := texttemplate.ParseFS(templateFiles, dir+name+".txt")
	if err != nil {
		return Message{}, err
	}
	html, err := htmltemplate.ParseFS(templateFiles, dir+name+".html")
	if err != nil {
		return Message{}, err
	}

	var subject, text, body bytes.Buffer
	if err := txt.ExecuteTemplate(&subject, "subject", data); err != nil {
		return Message{}, err
	}
	if err := txt.ExecuteTemplate(&text, "body", data); err != nil {
		return Message{}, err
	}
	if err := html.Execute(&body, data); err != nil {
		return Message{}, err
	}
	return Message{
		To:      to,
		Subject: strings.TrimSpace(subject.String()),
		Text:    strings.TrimSpace(text.String()) + "\n",
		HTML:    body.String(),
	}, nil
}

// AccountDeletionData fills the account deletion reminder templates.
type AccountDeletionData struct {
	// AppName is the product name the email shows, DefaultAppName if empty.
	AppName string
	// Date is the deletion time, already formatted for the locale.
	Date string
	// Link opens the web app, where the deletion can be cancelled.
	Link string
}

// RenderAccountDeletion renders the reminder that an account is about to be
// deleted, for the locale, falling back to English.
func RenderAccountDeletion(locale, to string, data AccountDeletionData) (Message, error) {
	if data.AppName == "" {
		data.AppName = DefaultAppName
	}
	return render("account_deletion", locale, to, data)
}

// singleLine collapses runs of whitespace, so that text a user typed can't
// add lines to a subject or spread over several lines of a message.
func singleLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// InvitationData fills the templates of the invitation to a registered user.
type InvitationData struct {
	// AppName is the product name the email shows, DefaultAppName if empty.
	AppName string
	// InviterName is the inviter's name, or their slug when they have none.
	InviterName string
	// Title is the dashboard's title, the folder's name, the note's display
	// title or the group's name.
	Title string
	// IsGroup says that the invitation is to a group.
	IsGroup bool
	// IsFolder says that the invitation is to a favourite folder.
	IsFolder bool
	// IsNote says that the invitation is to a note.
	IsNote bool
	// IsCategory says that the invitation is to a note category.
	IsCategory bool
	// IsProject says that the invitation is to a todo project.
	IsProject bool
	// CanEdit says that the invitation to a dashboard, folder or note is to
	// edit it.
	CanEdit bool
	// Link accepts the invitation.
	Link      string
	ValidDays int
}

// RenderInvitation renders the invitation to an address that has an account,
// for the locale, falling back to English.
func RenderInvitation(locale, to string, data InvitationData) (Message, error) {
	if data.AppName == "" {
		data.AppName = DefaultAppName
	}
	data.InviterName = singleLine(data.InviterName)
	data.Title = singleLine(data.Title)
	return render("invitation", locale, to, data)
}

// InvitationNoticeData fills the notice to an address without an account. It
// has no field for anything the inviter typed, so the notice can't carry it.
type InvitationNoticeData struct {
	// AppName is the product name the email shows, DefaultAppName if empty.
	AppName string
	// RegistrationOpen says that the recipient can sign up.
	RegistrationOpen bool
	ValidDays        int
}

// RenderInvitationNotice renders the notice that somebody tried to share
// something with an address without an account, for the locale, falling back
// to English.
func RenderInvitationNotice(locale, to string, data InvitationNoticeData) (Message, error) {
	if data.AppName == "" {
		data.AppName = DefaultAppName
	}
	return render("invitation_notice", locale, to, data)
}
