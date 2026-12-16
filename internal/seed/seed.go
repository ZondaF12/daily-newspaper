package seed

import (
	"context"
	"log/slog"

	"github.com/zondaf12/daily-newspaper/internal/store"
)

type starterSource struct {
	kind string
	name string
	url  string
}

var starterSources = []starterSource{
	{kind: store.KindHackerNews, name: "Hacker News"},
	{kind: store.KindDailyDev, name: "daily.dev"},
	{kind: store.KindRSS, name: "Lobsters", url: "https://lobste.rs/rss"},
	{kind: store.KindRSS, name: "Simon Willison", url: "https://simonwillison.net/atom/everything/"},
	{kind: store.KindRSS, name: "Ars Technica", url: "https://feeds.arstechnica.com/arstechnica/index"},
	{kind: store.KindRSS, name: "The Verge", url: "https://www.theverge.com/rss/index.xml"},
}

var starterInterests = store.Interests{
	Topics: []string{"Go", "software engineering", "AI and LLMs", "web development", "startups", "developer tools"},
	About:  "A software developer who wants the few stories worth reading today, not every headline. Edit this on /admin/interests.",
}

// Run adds the starter sources and interests, but only into empty tables, so it never undoes your edits.
func Run(ctx context.Context, sources *store.Sources, interests *store.InterestsStore) error {
	sourceCount, err := sources.Count(ctx)
	if err != nil {
		return err
	}
	if sourceCount == 0 {
		for _, starter := range starterSources {
			if err := sources.Add(ctx, starter.kind, starter.name, starter.url); err != nil {
				return err
			}
		}
		slog.Info("added starter sources", "count", len(starterSources))
	} else {
		slog.Info("sources already set, left them alone", "count", sourceCount)
	}

	current, err := interests.Get(ctx)
	if err != nil {
		return err
	}
	if current.IsEmpty() {
		if err := interests.Save(ctx, starterInterests); err != nil {
			return err
		}
		slog.Info("added starter interests")
	} else {
		slog.Info("interests already set, left them alone")
	}
	return nil
}
