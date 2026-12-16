package web

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/zondaf12/daily-newspaper/internal/paper"
	"github.com/zondaf12/daily-newspaper/internal/storage"
	"github.com/zondaf12/daily-newspaper/internal/store"
)

type paperPage struct {
	Paper  paper.Paper
	Lead   paper.Article
	Others []paper.Article
}

func (server *Server) showLatestPaper(w http.ResponseWriter, r *http.Request) {
	latestPaper, err := server.Papers.Latest(r.Context())
	if errors.Is(err, store.ErrNotFound) {
		server.render(w, http.StatusOK, "empty", nil)
		return
	}
	if err != nil {
		server.serverError(w, r, err)
		return
	}
	server.renderPaper(w, latestPaper)
}

func (server *Server) showPaper(w http.ResponseWriter, r *http.Request) {
	requestedPaper, ok := server.paperFromPath(w, r)
	if !ok {
		return
	}
	server.renderPaper(w, requestedPaper)
}

func (server *Server) renderPaper(w http.ResponseWriter, shownPaper paper.Paper) {
	page := paperPage{Paper: shownPaper}
	if len(shownPaper.Articles) > 0 {
		page.Lead = shownPaper.Articles[0]
		page.Others = shownPaper.Articles[1:]
	}
	server.render(w, http.StatusOK, "paper", page)
}

type articlePage struct {
	Paper    paper.Paper
	Article  paper.Article
	Previous *paper.Article
	Next     *paper.Article
}

func (server *Server) showArticle(w http.ResponseWriter, r *http.Request) {
	requestedPaper, ok := server.paperFromPath(w, r)
	if !ok {
		return
	}
	position, err := strconv.Atoi(r.PathValue("position"))
	if err != nil || position < 1 || position > len(requestedPaper.Articles) {
		server.renderError(w, http.StatusNotFound, "That paper has no article with that number.")
		return
	}
	article := requestedPaper.Articles[position-1]
	body, err := server.Bucket.Get(r.Context(), article.BodyKey)
	if err != nil {
		server.serverError(w, r, err)
		return
	}
	article.Body = string(body)

	page := articlePage{Paper: requestedPaper, Article: article}
	if position > 1 {
		page.Previous = &requestedPaper.Articles[position-2]
	}
	if position < len(requestedPaper.Articles) {
		page.Next = &requestedPaper.Articles[position]
	}
	server.render(w, http.StatusOK, "article", page)
}

func (server *Server) downloadEPUB(w http.ResponseWriter, r *http.Request) {
	requestedPaper, ok := server.paperFromPath(w, r)
	if !ok {
		return
	}
	epubBytes, err := server.Bucket.Get(r.Context(), requestedPaper.EPUBKey)
	if errors.Is(err, storage.ErrNotFound) {
		server.renderError(w, http.StatusNotFound, "That paper's EPUB is missing from storage.")
		return
	}
	if err != nil {
		server.serverError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/epub+zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+paper.Title(requestedPaper.Day)+`.epub"`)
	w.Write(epubBytes)
}

func (server *Server) showArchive(w http.ResponseWriter, r *http.Request) {
	papers, err := server.Papers.Recent(r.Context(), archiveSize)
	if err != nil {
		server.serverError(w, r, err)
		return
	}
	server.render(w, http.StatusOK, "archive", map[string]any{"Papers": papers})
}

func (server *Server) paperFromPath(w http.ResponseWriter, r *http.Request) (paper.Paper, bool) {
	day, err := time.Parse(time.DateOnly, r.PathValue("day"))
	if err != nil {
		server.renderError(w, http.StatusNotFound, "Papers are addressed by date, like /papers/2026-12-16.")
		return paper.Paper{}, false
	}
	requestedPaper, err := server.Papers.ByDay(r.Context(), day)
	if errors.Is(err, store.ErrNotFound) {
		server.renderError(w, http.StatusNotFound, "There is no paper for "+day.Format("2 January 2006")+".")
		return paper.Paper{}, false
	}
	if err != nil {
		server.serverError(w, r, err)
		return paper.Paper{}, false
	}
	return requestedPaper, true
}
