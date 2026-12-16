package sources

import (
	"context"
	"fmt"
	"html"
	"regexp"
	"strings"
	"time"
)

const (
	maxStoriesPerFeed = 20
	maxFeedItemAge    = 72 * time.Hour
	maxSummaryLength  = 300
)

var htmlTagPattern = regexp.MustCompile(`<[^>]*>`)

// RSS reads any RSS or Atom feed, which covers most blogs and news sites.
type RSS struct {
	FeedName string
	FeedURL  string
}

func (source RSS) Name() string { return source.FeedName }

func (source RSS) Fetch(ctx context.Context) ([]Story, error) {
	feed, err := parseFeed(ctx, source.FeedURL)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", source.FeedURL, err)
	}
	oldestAllowed := time.Now().Add(-maxFeedItemAge)
	var stories []Story
	for _, item := range feed.Items {
		if len(stories) == maxStoriesPerFeed {
			break
		}
		if !isWebLink(item.Link) {
			continue
		}
		publishedAt := item.PublishedParsed
		if publishedAt == nil {
			publishedAt = item.UpdatedParsed
		}
		if publishedAt != nil && publishedAt.Before(oldestAllowed) {
			continue
		}
		stories = append(stories, Story{
			Title:   strings.TrimSpace(item.Title),
			URL:     item.Link,
			Site:    SiteOf(item.Link),
			Sources: []string{source.FeedName},
			Summary: plainSummary(item.Description),
		})
	}
	return stories, nil
}

func plainSummary(description string) string {
	text := strings.Join(strings.Fields(html.UnescapeString(htmlTagPattern.ReplaceAllString(description, " "))), " ")
	runes := []rune(text)
	if len(runes) <= maxSummaryLength {
		return text
	}
	return string(runes[:maxSummaryLength]) + "…"
}
