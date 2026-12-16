package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// The reader's profile lives in a single row.
const interestsRowID = 1

type Interests struct {
	Topics []string
	About  string
}

func (i Interests) IsEmpty() bool {
	return len(i.Topics) == 0 && strings.TrimSpace(i.About) == ""
}

type InterestsStore struct {
	db *sql.DB
}

func NewInterests(db *sql.DB) *InterestsStore {
	return &InterestsStore{db: db}
}

func (s *InterestsStore) Get(ctx context.Context) (Interests, error) {
	var topicsText, about string
	err := s.db.QueryRowContext(ctx, `SELECT topics, about FROM interests WHERE id = ?`, interestsRowID).Scan(&topicsText, &about)
	if errors.Is(err, sql.ErrNoRows) {
		return Interests{}, nil
	}
	if err != nil {
		return Interests{}, fmt.Errorf("read interests: %w", err)
	}
	return Interests{Topics: SplitTopics(topicsText), About: about}, nil
}

func (s *InterestsStore) Save(ctx context.Context, interests Interests) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO interests (id, topics, about) VALUES (?, ?, ?)
		ON DUPLICATE KEY UPDATE topics = VALUES(topics), about = VALUES(about)`,
		interestsRowID, strings.Join(interests.Topics, ", "), strings.TrimSpace(interests.About))
	if err != nil {
		return fmt.Errorf("save interests: %w", err)
	}
	return nil
}

// SplitTopics accepts topics separated by commas or new lines.
func SplitTopics(text string) []string {
	fields := strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == '\n' })
	var topics []string
	seen := map[string]bool{}
	for _, field := range fields {
		topic := strings.TrimSpace(field)
		if topic == "" || seen[strings.ToLower(topic)] {
			continue
		}
		seen[strings.ToLower(topic)] = true
		topics = append(topics, topic)
	}
	return topics
}
