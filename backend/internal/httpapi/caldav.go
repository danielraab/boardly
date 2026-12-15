package httpapi

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"boardly/internal/apptokens"
	"boardly/internal/caldav"
	"boardly/internal/notes"
	"boardly/internal/todos"
)

// davChallenge is the WWW-Authenticate header of every rejected CalDAV
// request.
const davChallenge = `Basic realm="Boardly", charset="UTF-8"`

// caldavAPI serves /dav/ and /.well-known/caldav. Requests are authenticated
// by an active caldav app token, as the password of Basic credentials with
// any username or as a Bearer token. The session cookie doesn't count, and
// the web app's cross-site check doesn't apply. Every rejection is the same
// 401.
func (a *api) caldavAPI() http.Handler {
	h := &caldav.Handler{Todos: a.todos, Notes: a.notes, Origin: a.origin, Now: func() time.Time { return a.todos.Now() }}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		secret := ""
		if user, pass, ok := r.BasicAuth(); ok {
			_ = user // any username works
			secret = pass
		} else if scheme, value, ok := strings.Cut(r.Header.Get("Authorization"), " "); ok && strings.EqualFold(scheme, "Bearer") {
			secret = strings.TrimSpace(value)
		}
		token, err := a.appTokens.Authenticate(r.Context(), secret, apptokens.AppCalDAV)
		if err != nil {
			if !errors.Is(err, apptokens.ErrInvalidToken) {
				slog.ErrorContext(r.Context(), "authenticating a CalDAV request failed", "error", err)
				http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
				return
			}
			w.Header().Set("WWW-Authenticate", davChallenge)
			http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
			return
		}
		user, err := a.users.Get(r.Context(), token.UserID)
		if err != nil {
			slog.ErrorContext(r.Context(), "loading the user of a CalDAV token failed", "error", err)
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}
		p := caldav.Principal{
			UserID: user.ID, Email: user.Email, Name: user.Name, Slug: user.Slug,
			Scope: todos.DavScope{RootProjectID: token.RootProjectID, IncludeShared: token.IncludeShared},
			Notes: notes.Scope{UserID: user.ID, Mode: notes.ScopeNone, IncludeShared: token.IncludeShared},
		}
		switch token.NoteScope {
		case apptokens.NoteScopeAll:
			p.Notes.Mode = notes.ScopeAll
		case apptokens.NoteScopeCategory:
			if token.RootCategoryID != nil {
				p.Notes.Mode, p.Notes.CategoryID = notes.ScopeCategory, *token.RootCategoryID
			}
		}
		h.ServeHTTP(w, r.WithContext(caldav.WithPrincipal(r.Context(), p)))
	})
}
