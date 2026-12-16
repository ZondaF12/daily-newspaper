package paper

import (
	"fmt"
	"time"

	"github.com/zondaf12/daily-newspaper/internal/env"
)

const wordsPerMinute = 230

type Paper struct {
	Day        time.Time
	EditorNote string
	Briefing   string
	Articles   []Article
	EPUBKey    string
}

type Article struct {
	Position int      `json:"position"`
	URL      string   `json:"url"`
	Title    string   `json:"title"`
	Site     string   `json:"site"`
	Section  string   `json:"section"`
	Why      string   `json:"why"`
	Gist     string   `json:"gist,omitempty"`
	Sources  []string `json:"sources"`
	Words    int      `json:"words"`
	BodyKey  string   `json:"body_key"`
	Body     string   `json:"-"`
}

func (a Article) Minutes() int {
	return max(1, a.Words/wordsPerMinute)
}

func (p Paper) Minutes() int {
	total := 0
	for _, article := range p.Articles {
		total += article.Minutes()
	}
	return total
}

func (p Paper) HasBriefing() bool {
	if p.Briefing != "" {
		return true
	}
	for _, article := range p.Articles {
		if article.Gist != "" {
			return true
		}
	}
	return false
}

func (p Paper) DayString() string {
	return p.Day.Format(time.DateOnly)
}

func Name() string {
	return env.String("PAPER_NAME", "The Morning Paper")
}

func Title(day time.Time) string {
	return fmt.Sprintf("%s, %s", Name(), day.Format("Mon 2 Jan 2006"))
}

func Today() time.Time {
	now := time.Now().UTC()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
}

func EPUBKey(day time.Time) string {
	return "papers/" + day.Format(time.DateOnly) + "/paper.epub"
}

func ArticleKey(day time.Time, position int) string {
	return fmt.Sprintf("papers/%s/articles/%02d.html", day.Format(time.DateOnly), position)
}
