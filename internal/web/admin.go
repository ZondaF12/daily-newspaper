package web

import (
	"cmp"
	"context"
	"crypto/subtle"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/zondaf12/daily-newspaper/internal/sources"
	"github.com/zondaf12/daily-newspaper/internal/store"
)

const feedCheckTimeout = 15 * time.Second

// requireAdmin asks for ADMIN_PASSWORD through the browser's sign-in prompt; any username works.
func (server *Server) requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if server.AdminPassword == "" {
			server.renderError(w, http.StatusNotFound, "Admin pages are off. Set ADMIN_PASSWORD to turn them on.")
			return
		}
		_, password, hasCredentials := r.BasicAuth()
		if !hasCredentials || subtle.ConstantTimeCompare([]byte(password), []byte(server.AdminPassword)) != 1 {
			w.Header().Set("WWW-Authenticate", `Basic realm="paper admin", charset="UTF-8"`)
			server.renderError(w, http.StatusUnauthorized, "Sign in with the admin password.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

type sourcesPage struct {
	Sources []store.SourceConfig
	Kinds   []string
	Error   string
	Form    map[string]string
}

func (server *Server) showSources(w http.ResponseWriter, r *http.Request) {
	server.renderSources(w, r, http.StatusOK, "", nil)
}

func (server *Server) renderSources(w http.ResponseWriter, r *http.Request, status int, problem string, form map[string]string) {
	configs, err := server.Sources.All(r.Context())
	if err != nil {
		server.serverError(w, r, err)
		return
	}
	server.render(w, status, "sources", sourcesPage{Sources: configs, Kinds: store.Kinds, Error: problem, Form: form})
}

func (server *Server) addSource(w http.ResponseWriter, r *http.Request) {
	kind := r.FormValue("kind")
	name := strings.TrimSpace(r.FormValue("name"))
	feedURL := strings.TrimSpace(r.FormValue("url"))
	form := map[string]string{"kind": kind, "name": name, "url": feedURL}

	if !slices.Contains(store.Kinds, kind) {
		server.renderSources(w, r, http.StatusUnprocessableEntity, "Pick a kind of source.", form)
		return
	}
	existingSources, err := server.Sources.All(r.Context())
	if err != nil {
		server.serverError(w, r, err)
		return
	}
	for _, existing := range existingSources {
		isSameFeed := kind == store.KindRSS && sources.CanonicalURL(existing.URL) == sources.CanonicalURL(feedURL)
		if existing.Kind == kind && (kind != store.KindRSS || isSameFeed) {
			server.renderSources(w, r, http.StatusConflict, existing.Name+" is already one of your sources.", form)
			return
		}
	}
	switch kind {
	case store.KindRSS:
		ctx, cancel := context.WithTimeout(r.Context(), feedCheckTimeout)
		defer cancel()
		feedTitle, err := sources.FeedTitle(ctx, feedURL)
		if err != nil {
			server.renderSources(w, r, http.StatusUnprocessableEntity, err.Error(), form)
			return
		}
		if name == "" {
			name = cmp.Or(feedTitle, sources.SiteOf(feedURL))
		}
	case store.KindHackerNews:
		name, feedURL = cmp.Or(name, "Hacker News"), ""
	case store.KindDailyDev:
		name, feedURL = cmp.Or(name, "daily.dev"), ""
	}

	if err := server.Sources.Add(r.Context(), kind, name, feedURL); err != nil {
		server.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/admin/sources", http.StatusSeeOther)
}

func (server *Server) toggleSource(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		server.renderError(w, http.StatusNotFound, "No such source.")
		return
	}
	if err := server.Sources.SetEnabled(r.Context(), id, r.FormValue("enabled") == "true"); err != nil {
		server.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/admin/sources", http.StatusSeeOther)
}

func (server *Server) deleteSource(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		server.renderError(w, http.StatusNotFound, "No such source.")
		return
	}
	if err := server.Sources.Delete(r.Context(), id); err != nil {
		server.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/admin/sources", http.StatusSeeOther)
}

func (server *Server) showInterests(w http.ResponseWriter, r *http.Request) {
	interests, err := server.Interests.Get(r.Context())
	if err != nil {
		server.serverError(w, r, err)
		return
	}
	server.render(w, http.StatusOK, "interests", map[string]any{
		"Topics": strings.Join(interests.Topics, ", "),
		"About":  interests.About,
		"Saved":  r.URL.Query().Has("saved"),
	})
}

func (server *Server) saveInterests(w http.ResponseWriter, r *http.Request) {
	interests := store.Interests{
		Topics: store.SplitTopics(r.FormValue("topics")),
		About:  r.FormValue("about"),
	}
	if err := server.Interests.Save(r.Context(), interests); err != nil {
		server.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/admin/interests?saved", http.StatusSeeOther)
}
