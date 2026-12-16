package sources

import (
	"context"
	"fmt"
	"regexp"
	"strconv"

	"github.com/mmcdole/gofeed"
)

const hackerNewsFeedURL = "https://hnrss.org/frontpage?count=30"

var hackerNewsPointsPattern = regexp.MustCompile(`Points:\s*(\d+)`)

type HackerNews struct{}

func (HackerNews) Name() string { return "Hacker News" }

func (source HackerNews) Fetch(ctx context.Context) ([]Story, error) {
	feed, err := parseFeed(ctx, hackerNewsFeedURL)
	if err != nil {
		return nil, fmt.Errorf("read Hacker News: %w", err)
	}
	var stories []Story
	for _, item := range feed.Items {
		// Ask HN and Show HN text posts link back to the comment thread, which is not an article.
		if !isWebLink(item.Link) || SiteOf(item.Link) == "news.ycombinator.com" {
			continue
		}
		stories = append(stories, Story{
			Title:   item.Title,
			URL:     item.Link,
			Site:    SiteOf(item.Link),
			Sources: []string{source.Name()},
			Score:   hackerNewsPoints(item.Description),
		})
	}
	return stories, nil
}

func hackerNewsPoints(description string) int {
	match := hackerNewsPointsPattern.FindStringSubmatch(description)
	if match == nil {
		return 0
	}
	points, _ := strconv.Atoi(match[1])
	return points
}

func parseFeed(ctx context.Context, feedURL string) (*gofeed.Feed, error) {
	parser := gofeed.NewParser()
	parser.UserAgent = UserAgent
	parser.Client = httpClient
	return parser.ParseURLWithContext(feedURL, ctx)
}
