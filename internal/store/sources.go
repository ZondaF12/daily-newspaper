package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

const (
	KindHackerNews = "hackernews"
	KindRSS        = "rss"
	KindDailyDev   = "dailydev"
)

var Kinds = []string{KindRSS, KindHackerNews, KindDailyDev}

type SourceConfig struct {
	ID        int64
	Kind      string
	Name      string
	URL       string
	IsEnabled bool
	CreatedAt time.Time
}

type Sources struct {
	db *sql.DB
}

func NewSources(db *sql.DB) *Sources {
	return &Sources{db: db}
}

func (s *Sources) All(ctx context.Context) ([]SourceConfig, error) {
	return s.query(ctx, `SELECT id, kind, name, url, enabled, created_at FROM sources ORDER BY kind, name`)
}

func (s *Sources) Enabled(ctx context.Context) ([]SourceConfig, error) {
	return s.query(ctx, `SELECT id, kind, name, url, enabled, created_at FROM sources WHERE enabled ORDER BY id`)
}

func (s *Sources) Add(ctx context.Context, kind, name, url string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO sources (kind, name, url) VALUES (?, ?, ?)`, kind, name, url)
	if err != nil {
		return fmt.Errorf("add source: %w", err)
	}
	return nil
}

func (s *Sources) SetEnabled(ctx context.Context, id int64, isEnabled bool) error {
	_, err := s.db.ExecContext(ctx, `UPDATE sources SET enabled = ? WHERE id = ?`, isEnabled, id)
	return err
}

func (s *Sources) Delete(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sources WHERE id = ?`, id)
	return err
}

func (s *Sources) Count(ctx context.Context) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sources`).Scan(&count)
	return count, err
}

func (s *Sources) query(ctx context.Context, query string, args ...any) ([]SourceConfig, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("read sources: %w", err)
	}
	defer rows.Close()

	var configs []SourceConfig
	for rows.Next() {
		var config SourceConfig
		if err := rows.Scan(&config.ID, &config.Kind, &config.Name, &config.URL, &config.IsEnabled, &config.CreatedAt); err != nil {
			return nil, err
		}
		configs = append(configs, config)
	}
	return configs, rows.Err()
}
