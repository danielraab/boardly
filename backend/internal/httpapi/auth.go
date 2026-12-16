package httpapi

import (
	"boardly/internal/presence"
	"context"
	"encoding/json"
	"errors"
	"math"
	"mime"
	"net/http"
	"strconv"
	"time"

	"boardly/internal/accounts"
	"boardly/internal/apptokens"
	"boardly/internal/attachments"
	"boardly/internal/auth"
	"boardly/internal/dashboards"
	"boardly/internal/dataimport"
	"boardly/internal/export"
	"boardly/internal/favourites"
	"boardly/internal/feeds"
	"boardly/internal/groups"
	"boardly/internal/images"
	"boardly/internal/invitations"
	"boardly/internal/legal"
	"boardly/internal/media"
	"boardly/internal/notes"
	"boardly/internal/offline"
	"boardly/internal/ratelimit"
	"boardly/internal/shares"
	"boardly/internal/todos"
	"boardly/internal/users"
)

// SessionCookie is the name of the session cookie.
const SessionCookie = "boardly_session"

// LoginRequestCookie binds sign-in links to the browser that requested them.
// It is only sent to the magic-link endpoints.
const (
	LoginRequestCookie = "boardly_login_request"
	loginRequestPath   = "/api/auth/magic-link"
)

const maxBodyBytes = 64 << 10

type api struct {
	auth       *auth.Service
	users      *users.Store
	favourites *favourites.Store
	dashboards *dashboards.Store
	notes      *notes.Store
	todos      *todos.Store
	// presence records which editors have a note open.
	presence    *presence.Registry
	media       *media.Store
	feeds       *feeds.Store
	feedLimiter *ratelimit.Limiter
	// groups, shares and invitations let users give others access;
	// invitationLimiter limits the invitations per user.
	groups            *groups.Store
	shares            *shares.Store
	invitations       *invitations.Store
	invitationLimiter *ratelimit.Window
	// directory searches radio-browser.info; searchLimiter limits it per user.
	directory     *media.Directory
	searchLimiter *ratelimit.Limiter
	// logoKey signs the logo links of station searches.
	logoKey     []byte
	images      *images.Store
	attachments *attachments.Store
	favicons    *images.Favicons
	previews    *images.Previews
	offline     *offline.Store
	// offlineLimiter limits offline copy refreshes per user.
	offlineLimiter *ratelimit.Limiter
	// refreshLimiter limits favicon refreshes per user.
	refreshLimiter *ratelimit.Limiter
	appTokens      *apptokens.Store
	accounts       *accounts.Service
	export         *export.Service
	dataImport     *dataimport.Service
	// exportLimiter limits data exports per user.
	exportLimiter *ratelimit.Window
	origin        string
	secureCookies bool
	// trustedProxies is the number of trusted reverse proxies (see ratelimit.ClientIP).
	trustedProxies int
	// passkeyLoginLimiter limits passkey sign-in option requests per client IP.
	passkeyLoginLimiter *ratelimit.Limiter
	legal               *legal.Pages
}

func (a *api) requestLink(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Email  string `json:"email"`
		Locale string `json:"locale"`
	}
	if err := decodeJSON(r, &body); err != nil {
		return err
	}
	email, err := auth.NormalizeEmail(body.Email)
	if err != nil {
		return NewError(http.StatusBadRequest, "invalid_email", "Enter a valid email address")
	}

	browserSecret, err := a.auth.RequestLink(r.Context(), email, body.Locale, ratelimit.ClientIP(r, a.trustedProxies), cookieValue(r, LoginRequestCookie))
	var limited *auth.RateLimitedError
	if errors.As(err, &limited) {
		w.Header().Set("Retry-After", strconv.Itoa(retryAfterSeconds(limited.RetryAfter)))
		return NewError(http.StatusTooManyRequests, "rate_limited", "Too many sign-in requests, try again later")
	}
	if err != nil {
		return err
	}
	http.SetCookie(w, a.loginRequestCookie(browserSecret, int(auth.LinkTTL.Seconds())))
	WriteJSON(w, http.StatusAccepted, map[string]string{"status": "accepted"})
	return nil
}

func (a *api) verifyLink(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Token   string `json:"token"`
		Confirm bool   `json:"confirm"`
	}
	if err := decodeJSON(r, &body); err != nil {
		return err
	}
	user, sess, err := a.auth.Redeem(r.Context(), body.Token, r.UserAgent(), cookieValue(r, LoginRequestCookie), body.Confirm)
	if errors.Is(err, auth.ErrInvalidToken) {
		return NewError(http.StatusBadRequest, "invalid_token", "The sign-in link is invalid or has expired")
	}
	if errors.Is(err, auth.ErrConfirmationRequired) {
		return NewError(http.StatusForbidden, "confirmation_required", "Confirm the sign-in in this browser")
	}
	if err != nil {
		return err
	}
	a.setSessionCookie(w, sess)
	http.SetCookie(w, a.loginRequestCookie("", -1))
	WriteJSON(w, http.StatusOK, me{User: user, PasskeyEnrollmentUntil: sess.EnrollmentUntil})
	return nil
}

func (a *api) redeemCode(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Email string `json:"email"`
		Code  string `json:"code"`
	}
	if err := decodeJSON(r, &body); err != nil {
		return err
	}
	invalid := NewError(http.StatusBadRequest, "invalid_code", "The code is wrong or has expired")
	email, err := auth.NormalizeEmail(body.Email)
	if err != nil {
		return invalid
	}
	user, sess, err := a.auth.RedeemCode(r.Context(), email, body.Code, r.UserAgent(), cookieValue(r, LoginRequestCookie))
	if errors.Is(err, auth.ErrInvalidCode) {
		return invalid
	}
	if err != nil {
		return err
	}
	a.setSessionCookie(w, sess)
	http.SetCookie(w, a.loginRequestCookie("", -1))
	WriteJSON(w, http.StatusOK, me{User: user, PasskeyEnrollmentUntil: sess.EnrollmentUntil})
	return nil
}

func (a *api) logout(w http.ResponseWriter, r *http.Request) error {
	if c, err := r.Cookie(SessionCookie); err == nil {
		if err := a.auth.DeleteSession(r.Context(), c.Value); err != nil {
			return err
		}
	}
	http.SetCookie(w, a.cookie("", -1))
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// me is the response of GET /api/me: the user plus the session's passkey
// enrollment and account deletion windows (nil when not open).
type me struct {
	users.User
	PasskeyEnrollmentUntil *time.Time `json:"passkeyEnrollmentUntil"`
	DeletionWindowUntil    *time.Time `json:"deletionWindowUntil"`
	// AccountDeletionDays is the grace period of a scheduled deletion.
	AccountDeletionDays int `json:"accountDeletionDays"`
}

func (a *api) getMe(w http.ResponseWriter, r *http.Request) error {
	user, _ := CurrentUser(r.Context())
	a.writeMe(w, r, user)
	return nil
}

func (a *api) writeMe(w http.ResponseWriter, r *http.Request, user users.User) {
	sess, _ := CurrentSession(r.Context())
	body := me{User: user}
	if a.accounts != nil {
		body.AccountDeletionDays = a.accounts.Days
	}
	now := a.auth.Now()
	if sess.EnrollmentOpen(now) {
		body.PasskeyEnrollmentUntil = sess.EnrollmentUntil
	}
	if sess.DeletionOpen(now) {
		body.DeletionWindowUntil = sess.DeletionUntil()
	}
	WriteJSON(w, http.StatusOK, body)
}

func (a *api) patchMe(w http.ResponseWriter, r *http.Request) error {
	var body map[string]json.RawMessage
	if err := decodeJSON(r, &body); err != nil {
		return err
	}
	var patch users.Patch
	if raw, ok := body["name"]; ok {
		var name *string
		if err := json.Unmarshal(raw, &name); err != nil {
			return NewError(http.StatusBadRequest, "invalid_name", "The name must be a string or null")
		}
		patch.Name = &name
	}
	if raw, ok := body["slug"]; ok {
		var slug string
		if err := json.Unmarshal(raw, &slug); err != nil {
			return errInvalidSlug
		}
		patch.Slug = &slug
	}
	if raw, ok := body["shareFolderId"]; ok {
		var folder *string
		if err := json.Unmarshal(raw, &folder); err != nil {
			return errInvalidFolder
		}
		patch.ShareFolderID = &folder
	}
	if raw, ok := body["noteCategoryId"]; ok {
		var category *string
		if err := json.Unmarshal(raw, &category); err != nil {
			return errInvalidNoteCategory
		}
		patch.NoteCategoryID = &category
	}
	if raw, ok := body["inboxProjectId"]; ok {
		var project *string
		if err := json.Unmarshal(raw, &project); err != nil {
			return errInvalidInbox
		}
		patch.InboxProjectID = &project
	}
	if raw, ok := body["todoPrefs"]; ok {
		prefs, err := decodeTodoPrefs(raw)
		if err != nil {
			return err
		}
		patch.TodoPrefs = prefs
	}
	if patch.Name == nil && patch.Slug == nil && patch.ShareFolderID == nil && patch.NoteCategoryID == nil &&
		patch.InboxProjectID == nil && patch.TodoPrefs == nil {
		return NewError(http.StatusBadRequest, "invalid_request", "Nothing to update")
	}

	current, _ := CurrentUser(r.Context())
	user, err := a.users.Update(r.Context(), current.ID, patch)
	switch {
	case errors.Is(err, users.ErrInvalidName):
		return NewError(http.StatusBadRequest, "invalid_name", "The name can be at most 100 characters long")
	case errors.Is(err, users.ErrInvalidSlug):
		return errInvalidSlug
	case errors.Is(err, users.ErrSlugReserved):
		return NewError(http.StatusBadRequest, "slug_reserved", "This address is reserved")
	case errors.Is(err, users.ErrSlugTaken):
		return errSlugTaken
	case errors.Is(err, users.ErrInvalidFolder):
		return errInvalidFolder
	case errors.Is(err, users.ErrInvalidCategory):
		return errInvalidNoteCategory
	case errors.Is(err, users.ErrInvalidProject):
		return errInvalidInbox
	case errors.Is(err, users.ErrNotFound):
		return errUnauthenticated
	case err != nil:
		return err
	}
	a.writeMe(w, r, user)
	return nil
}

// decodeTodoPrefs reads the todoPrefs of PATCH /api/me: an object with at
// least one of the known switches, each a boolean. Unknown fields are ignored.
func decodeTodoPrefs(raw json.RawMessage) (*users.TodoPrefsPatch, error) {
	invalid := NewError(http.StatusBadRequest, "invalid_request",
		"todoPrefs must be an object with includeShared, showSubtasks or showCompleted as booleans")
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return nil, invalid
	}
	var patch users.TodoPrefsPatch
	found := false
	for name, dest := range map[string]**bool{
		"includeShared": &patch.IncludeShared,
		"showSubtasks":  &patch.ShowSubtasks,
		"showCompleted": &patch.ShowCompleted,
	} {
		value, ok := fields[name]
		if !ok {
			continue
		}
		var b bool
		if string(value) == "null" || json.Unmarshal(value, &b) != nil {
			return nil, invalid
		}
		*dest = &b
		found = true
	}
	if !found {
		return nil, invalid
	}
	return &patch, nil
}

var (
	errInvalidSlug   = NewError(http.StatusBadRequest, "invalid_slug", "A slug has 1 to 32 characters from a-z, 0-9 and \"-\"")
	errSlugTaken     = NewError(http.StatusConflict, "slug_taken", "This slug is already in use")
	errInvalidFolder = NewError(http.StatusBadRequest, "invalid_folder", "The default folder must be one of your folders or null")

	errInvalidNoteCategory = NewError(http.StatusBadRequest, "invalid_category", "The default category must be one of your categories or null")
	errInvalidInbox        = NewError(http.StatusBadRequest, "invalid_project", "The inbox must be one of your own todo projects or null")
)

var errUnauthenticated = NewError(http.StatusUnauthorized, "unauthenticated", "Sign in to continue")

type userKey struct{}

type sessionKey struct{}

// CurrentUser returns the signed-in user that requireUser put into the context.
func CurrentUser(ctx context.Context) (users.User, bool) {
	u, ok := ctx.Value(userKey{}).(users.User)
	return u, ok
}

// CurrentSession returns the session that requireUser put into the context.
func CurrentSession(ctx context.Context) (auth.Session, bool) {
	s, ok := ctx.Value(sessionKey{}).(auth.Session)
	return s, ok
}

// requireUser loads the session and its user, renews the cookie when the session
// was extended, and responds 401 when there is no valid session.
func (a *api) requireUser(next HandlerFunc) HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		ctx, err := a.withSession(w, r)
		if err != nil {
			return err
		}
		return next(w, r.WithContext(ctx))
	}
}

// optionalUser works like requireUser but continues without a user instead of
// responding 401, so CurrentUser reports false for signed-out requests.
func (a *api) optionalUser(next HandlerFunc) HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		ctx, err := a.withSession(w, r)
		if errors.Is(err, errUnauthenticated) {
			return next(w, r)
		}
		if err != nil {
			return err
		}
		return next(w, r.WithContext(ctx))
	}
}

// withSession returns the request context with the session and its user, and
// renews the cookie when the session was extended. Without a valid session it
// returns errUnauthenticated.
func (a *api) withSession(w http.ResponseWriter, r *http.Request) (context.Context, error) {
	c, err := r.Cookie(SessionCookie)
	if err != nil {
		return nil, errUnauthenticated
	}
	sess, err := a.auth.LookupSession(r.Context(), c.Value)
	if errors.Is(err, auth.ErrNoSession) {
		return nil, errUnauthenticated
	}
	if err != nil {
		return nil, err
	}
	user, err := a.users.Get(r.Context(), sess.UserID)
	if errors.Is(err, users.ErrNotFound) {
		return nil, errUnauthenticated
	}
	if err != nil {
		return nil, err
	}
	if sess.Renewed {
		a.setSessionCookie(w, sess)
	}
	ctx := context.WithValue(r.Context(), userKey{}, user)
	return context.WithValue(ctx, sessionKey{}, sess), nil
}

func (a *api) setSessionCookie(w http.ResponseWriter, sess auth.Session) {
	http.SetCookie(w, a.cookie(sess.Secret, int(sess.ExpiresAt.Sub(a.auth.Now()).Seconds())))
}

func (a *api) loginRequestCookie(value string, maxAge int) *http.Cookie {
	c := a.cookie(value, maxAge)
	c.Name = LoginRequestCookie
	c.Path = loginRequestPath
	return c
}

// cookieValue returns the named cookie's value, or "" if the request has none.
func cookieValue(r *http.Request, name string) string {
	if c, err := r.Cookie(name); err == nil {
		return c.Value
	}
	return ""
}

func (a *api) cookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     SessionCookie,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   a.secureCookies,
		SameSite: http.SameSiteLaxMode,
	}
}

// checkCSRF rejects state-changing requests that don't send a JSON content
// type or come from another origin.
func checkCSRF(r *http.Request, origin string) *Error {
	switch r.Method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
	default:
		return nil
	}
	forbidden := NewError(http.StatusForbidden, "forbidden_origin", "Cross-site request rejected")
	// Neither type can be sent cross-site without a CORS preflight, unlike
	// form types. Image uploads send the raw file as octet-stream.
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || (mediaType != "application/json" && mediaType != "application/octet-stream") {
		return forbidden
	}
	if o := r.Header.Get("Origin"); o != "" && o != origin {
		return forbidden
	}
	return nil
}

func decodeJSON(r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, maxBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return NewError(http.StatusBadRequest, "invalid_request", "The request body is not valid JSON")
	}
	return nil
}

func retryAfterSeconds(d time.Duration) int {
	return max(1, int(math.Ceil(d.Seconds())))
}
