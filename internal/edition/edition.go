package edition

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/zondaf12/daily-newspaper/internal/articles"
	"github.com/zondaf12/daily-newspaper/internal/editor"
	"github.com/zondaf12/daily-newspaper/internal/env"
	"github.com/zondaf12/daily-newspaper/internal/epub"
	"github.com/zondaf12/daily-newspaper/internal/paper"
	"github.com/zondaf12/daily-newspaper/internal/sources"
	"github.com/zondaf12/daily-newspaper/internal/storage"
	"github.com/zondaf12/daily-newspaper/internal/store"
)

const (
	defaultPaperSize = 10
	repeatWindowDays = 14
	// Stops well before the next morning's run could overlap this one.
	runTimeout = 25 * time.Minute
)

type Dependencies struct {
	Papers    *store.Papers
	Sources   *store.Sources
	Interests *store.InterestsStore
	Bucket    *storage.Bucket
}

// Make builds today's paper. Running it twice on one day rebuilds that day's paper.
func Make(parent context.Context, dependencies Dependencies) error {
	ctx, cancel := context.WithTimeout(parent, runTimeout)
	defer cancel()
	today := paper.Today()

	recentPapers, err := dependencies.Papers.Since(ctx, today.AddDate(0, 0, -repeatWindowDays))
	if err != nil {
		return err
	}
	// Leave out today's own paper, or a rerun would treat this morning's stories as already sent.
	var earlierPapers []paper.Paper
	for _, recentPaper := range recentPapers {
		if !recentPaper.Day.Equal(today) {
			earlierPapers = append(earlierPapers, recentPaper)
		}
	}
	sentURLs := store.SentURLs(earlierPapers)

	sourceConfigs, err := dependencies.Sources.Enabled(ctx)
	if err != nil {
		return err
	}
	if len(sourceConfigs) == 0 {
		return errors.New("no sources are enabled; run the seed command or add some on /admin/sources")
	}
	var enabledSources []sources.Source
	for _, config := range sourceConfigs {
		source, err := sources.FromConfig(config)
		if err != nil {
			slog.Warn("skipped source", "source", config.Name, "reason", err.Error())
			continue
		}
		enabledSources = append(enabledSources, source)
	}

	var freshStories []sources.Story
	for _, story := range sources.Gather(ctx, enabledSources) {
		if !sentURLs[story.URL] {
			freshStories = append(freshStories, story)
		}
	}
	slog.Info("gathered stories", "sources", len(enabledSources), "new_stories", len(freshStories))

	interests, err := dependencies.Interests.Get(ctx)
	if err != nil {
		return err
	}
	if len(freshStories) == 0 {
		return errors.New("no new stories from any source")
	}
	editorial, err := editor.PickStories(ctx, freshStories, interests)
	if err != nil {
		slog.Error("the editor failed, ranking by popularity instead", "err", err)
		editorial = editor.PopularityOrder(freshStories)
	}
	slog.Info("editor picked", "picks", len(editorial.Picks))

	downloadedArticles, err := articles.Download(ctx, editorial.Picks, env.Int("PAPER_SIZE", defaultPaperSize))
	if err != nil {
		return err
	}

	briefing, err := editor.Brief(ctx, downloadedArticles, interests)
	if err != nil {
		slog.Error("the briefing failed, the paper goes out without one", "err", err)
	}
	for index := range downloadedArticles {
		downloadedArticles[index].Gist = briefing.Gists[downloadedArticles[index].Position]
	}

	// Files go up before the row is saved, so the site never links to something not there yet.
	for index := range downloadedArticles {
		article := &downloadedArticles[index]
		article.BodyKey = paper.ArticleKey(today, article.Position)
		if err := dependencies.Bucket.Put(ctx, article.BodyKey, "text/html; charset=utf-8", []byte(article.Body)); err != nil {
			return err
		}
	}
	todaysPaper := paper.Paper{
		Day:        today,
		EditorNote: editorial.EditorNote,
		Briefing:   briefing.Overview,
		Articles:   downloadedArticles,
		EPUBKey:    paper.EPUBKey(today),
	}
	epubBytes, err := epub.Build(todaysPaper)
	if err != nil {
		return fmt.Errorf("build EPUB: %w", err)
	}
	if err := dependencies.Bucket.Put(ctx, todaysPaper.EPUBKey, "application/epub+zip", epubBytes); err != nil {
		return err
	}
	if err := dependencies.Papers.Save(ctx, todaysPaper); err != nil {
		return err
	}

	slog.Info("paper ready", "day", todaysPaper.DayString(), "articles", len(todaysPaper.Articles), "minutes", todaysPaper.Minutes(), "epub_bytes", len(epubBytes))
	return nil
}
