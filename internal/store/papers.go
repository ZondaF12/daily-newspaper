package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/zondaf12/daily-newspaper/internal/paper"
)

var ErrNotFound = errors.New("not found")

type Papers struct {
	db *sql.DB
}

func NewPapers(db *sql.DB) *Papers {
	return &Papers{db: db}
}

// Save replaces the day's paper if one exists, so a rerun overwrites the morning's paper.
func (s *Papers) Save(ctx context.Context, todaysPaper paper.Paper) error {
	articlesJSON, err := json.Marshal(todaysPaper.Articles)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO papers (day, editor_note, briefing, articles, epub_key) VALUES (?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE editor_note = VALUES(editor_note), briefing = VALUES(briefing), articles = VALUES(articles), epub_key = VALUES(epub_key)`,
		todaysPaper.Day, todaysPaper.EditorNote, todaysPaper.Briefing, articlesJSON, todaysPaper.EPUBKey)
	if err != nil {
		return fmt.Errorf("save paper: %w", err)
	}
	return nil
}

func (s *Papers) Latest(ctx context.Context) (paper.Paper, error) {
	return s.one(ctx, `SELECT day, editor_note, COALESCE(briefing, ''), articles, epub_key FROM papers ORDER BY day DESC LIMIT 1`)
}

func (s *Papers) ByDay(ctx context.Context, day time.Time) (paper.Paper, error) {
	return s.one(ctx, `SELECT day, editor_note, COALESCE(briefing, ''), articles, epub_key FROM papers WHERE day = ?`, day)
}

func (s *Papers) Since(ctx context.Context, day time.Time) ([]paper.Paper, error) {
	return s.many(ctx, `SELECT day, editor_note, COALESCE(briefing, ''), articles, epub_key FROM papers WHERE day >= ? ORDER BY day DESC`, day)
}

func (s *Papers) Recent(ctx context.Context, limit int) ([]paper.Paper, error) {
	return s.many(ctx, `SELECT day, editor_note, COALESCE(briefing, ''), articles, epub_key FROM papers ORDER BY day DESC LIMIT ?`, limit)
}

func (s *Papers) one(ctx context.Context, query string, args ...any) (paper.Paper, error) {
	papers, err := s.many(ctx, query, args...)
	if err != nil {
		return paper.Paper{}, err
	}
	if len(papers) == 0 {
		return paper.Paper{}, ErrNotFound
	}
	return papers[0], nil
}

func (s *Papers) many(ctx context.Context, query string, args ...any) ([]paper.Paper, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("read papers: %w", err)
	}
	defer rows.Close()

	var papers []paper.Paper
	for rows.Next() {
		var found paper.Paper
		var articlesJSON []byte
		if err := rows.Scan(&found.Day, &found.EditorNote, &found.Briefing, &articlesJSON, &found.EPUBKey); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(articlesJSON, &found.Articles); err != nil {
			return nil, fmt.Errorf("decode the %s paper: %w", found.Day.Format(time.DateOnly), err)
		}
		papers = append(papers, found)
	}
	return papers, rows.Err()
}

// SentURLs lists article URLs printed since the given day, so a story is never printed twice.
func SentURLs(papers []paper.Paper) map[string]bool {
	sent := map[string]bool{}
	for _, earlierPaper := range papers {
		for _, article := range earlierPaper.Articles {
			sent[article.URL] = true
		}
	}
	return sent
}
