package web

import (
	"context"
	"embed"
	"errors"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/zondaf12/daily-newspaper/internal/paper"
	"github.com/zondaf12/daily-newspaper/internal/storage"
	"github.com/zondaf12/daily-newspaper/internal/store"
)

//go:embed templates/*.html
var templateFiles embed.FS

//go:embed static
var staticFiles embed.FS

const archiveSize = 90

type Server struct {
	Papers        *store.Papers
	Sources       *store.Sources
	Interests     *store.InterestsStore
	Bucket        *storage.Bucket
	AdminPassword string
	pages         map[string]*template.Template
}

func (server *Server) Routes() (http.Handler, error) {
	pages, err := parsePages()
	if err != nil {
		return nil, err
	}
	server.pages = pages

	staticRoot, err := fs.Sub(staticFiles, "static")
	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /up", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(staticRoot)))

	mux.HandleFunc("GET /{$}", server.showLatestPaper)
	mux.HandleFunc("GET /archive", server.showArchive)
	mux.HandleFunc("GET /papers/{day}", server.showPaper)
	mux.HandleFunc("GET /papers/{day}/articles/{position}", server.showArticle)
	mux.HandleFunc("GET /papers/{day}/epub", server.downloadEPUB)

	mux.Handle("GET /admin", server.requireAdmin(http.RedirectHandler("/admin/sources", http.StatusSeeOther)))
	mux.Handle("GET /admin/sources", server.requireAdmin(http.HandlerFunc(server.showSources)))
	mux.Handle("POST /admin/sources", server.requireAdmin(http.HandlerFunc(server.addSource)))
	mux.Handle("POST /admin/sources/{id}/toggle", server.requireAdmin(http.HandlerFunc(server.toggleSource)))
	mux.Handle("POST /admin/sources/{id}/delete", server.requireAdmin(http.HandlerFunc(server.deleteSource)))
	mux.Handle("GET /admin/interests", server.requireAdmin(http.HandlerFunc(server.showInterests)))
	mux.Handle("POST /admin/interests", server.requireAdmin(http.HandlerFunc(server.saveInterests)))

	return http.NewCrossOriginProtection().Handler(logRequests(mux)), nil
}

// Serve runs until ctx is cancelled, then gives open requests time to finish.
func Serve(ctx context.Context, address string, handler http.Handler) error {
	httpServer := &http.Server{
		Addr:              address,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       time.Minute,
	}
	serveErrors := make(chan error, 1)
	go func() {
		slog.Info("serving", "address", address)
		serveErrors <- httpServer.ListenAndServe()
	}()

	select {
	case err := <-serveErrors:
		return err
	case <-ctx.Done():
		slog.Info("shutting down")
		shutdownContext, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(shutdownContext); err != nil {
			return err
		}
		if err := <-serveErrors; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}

func parsePages() (map[string]*template.Template, error) {
	functions := template.FuncMap{
		"trusted":   func(body string) template.HTML { return template.HTML(body) },
		"join":      strings.Join,
		"paperName": paper.Name,
		"longDate":  func(day time.Time) string { return day.Format("Monday, January 2, 2006") },
		"dayPath":   func(day time.Time) string { return "/papers/" + day.Format(time.DateOnly) },
		"feedLabel": func(feedURL string) string {
			withoutScheme := strings.TrimPrefix(strings.TrimPrefix(feedURL, "https://"), "http://")
			return strings.TrimPrefix(withoutScheme, "www.")
		},
		"kindLabel": func(kind string) string {
			return map[string]string{"rss": "RSS", "hackernews": "Hacker News", "dailydev": "daily.dev"}[kind]
		},
	}
	pageNames := []string{"paper", "article", "archive", "empty", "sources", "interests", "error"}
	pages := map[string]*template.Template{}
	for _, name := range pageNames {
		page, err := template.New("base.html").Funcs(functions).ParseFS(templateFiles, "templates/base.html", "templates/"+name+".html")
		if err != nil {
			return nil, err
		}
		pages[name] = page
	}
	return pages, nil
}

func (server *Server) render(w http.ResponseWriter, status int, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := server.pages[name].Execute(w, data); err != nil {
		slog.Error("render page", "page", name, "err", err)
	}
}

func (server *Server) renderError(w http.ResponseWriter, status int, message string) {
	server.render(w, status, "error", map[string]any{"Title": http.StatusText(status), "Message": message})
}

func (server *Server) serverError(w http.ResponseWriter, r *http.Request, err error) {
	slog.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	server.renderError(w, http.StatusInternalServerError, "Something went wrong reading the paper. It's in the logs.")
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (recorder *statusRecorder) WriteHeader(status int) {
	recorder.status = status
	recorder.ResponseWriter.WriteHeader(status)
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		startedAt := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r)
		if r.URL.Path != "/up" {
			slog.Info("request", "method", r.Method, "path", r.URL.Path, "status", recorder.status, "duration_ms", time.Since(startedAt).Milliseconds())
		}
	})
}
