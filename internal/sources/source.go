package sources

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/zondaf12/daily-newspaper/internal/store"
)

const UserAgent = "DailyNewspaper/1.0 (personal morning digest)"

var httpClient = &http.Client{Timeout: 30 * time.Second}

// Story is one link a source offered today.
type Story struct {
	Title   string
	URL     string
	Site    string
	Sources []string
	Score   int
	Summary string
}

type Source interface {
	Name() string
	Fetch(ctx context.Context) ([]Story, error)
}

func FromConfig(config store.SourceConfig) (Source, error) {
	switch config.Kind {
	case store.KindHackerNews:
		return HackerNews{}, nil
	case store.KindRSS:
		return RSS{FeedName: config.Name, FeedURL: config.URL}, nil
	case store.KindDailyDev:
		return NewDailyDev(), nil
	default:
		return nil, fmt.Errorf("unknown source kind %q", config.Kind)
	}
}

// Gather reads every source at once. A source that fails is logged and left out, so one
// broken feed never stops the paper.
func Gather(ctx context.Context, configuredSources []Source) []Story {
	var mutex sync.Mutex
	var waitGroup sync.WaitGroup
	var allStories []Story
	for _, source := range configuredSources {
		waitGroup.Go(func() {
			stories, err := source.Fetch(ctx)
			if err != nil {
				slog.Warn("skipped source", "source", source.Name(), "reason", err.Error())
				return
			}
			slog.Info("read source", "source", source.Name(), "stories", len(stories))
			mutex.Lock()
			allStories = append(allStories, stories...)
			mutex.Unlock()
		})
	}
	waitGroup.Wait()
	return Merge(allStories)
}

// Merge folds stories that point at the same article into one, keeping every source that had it.
func Merge(stories []Story) []Story {
	var merged []Story
	indexByURL := map[string]int{}
	for _, story := range stories {
		key := CanonicalURL(story.URL)
		existingIndex, isDuplicate := indexByURL[key]
		if !isDuplicate {
			indexByURL[key] = len(merged)
			merged = append(merged, story)
			continue
		}
		existing := &merged[existingIndex]
		for _, sourceName := range story.Sources {
			if !slices.Contains(existing.Sources, sourceName) {
				existing.Sources = append(existing.Sources, sourceName)
			}
		}
		existing.Score = max(existing.Score, story.Score)
		if existing.Summary == "" {
			existing.Summary = story.Summary
		}
	}
	return merged
}

// ByPopularity puts stories found by several sources first, then the highest scored.
func ByPopularity(stories []Story) []Story {
	sorted := slices.Clone(stories)
	slices.SortStableFunc(sorted, func(a, b Story) int {
		if bySourceCount := cmp.Compare(len(b.Sources), len(a.Sources)); bySourceCount != 0 {
			return bySourceCount
		}
		return cmp.Compare(b.Score, a.Score)
	})
	return sorted
}

var trackingParameters = []string{"utm_source", "utm_medium", "utm_campaign", "utm_term", "utm_content", "ref", "ref_src", "fbclid", "gclid"}

// CanonicalURL is the form two links to one article share: no scheme, www, tracking
// parameters, fragment or trailing slash.
func CanonicalURL(rawURL string) string {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsed.Host == "" {
		return strings.TrimSpace(rawURL)
	}
	query := parsed.Query()
	for _, parameter := range trackingParameters {
		query.Del(parameter)
	}
	canonical := strings.TrimPrefix(strings.ToLower(parsed.Host), "www.") + strings.TrimSuffix(parsed.EscapedPath(), "/")
	if encoded := query.Encode(); encoded != "" {
		canonical += "?" + encoded
	}
	return canonical
}

func SiteOf(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(parsed.Host), "www.")
}

func isWebLink(rawURL string) bool {
	parsed, err := url.Parse(rawURL)
	return err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != ""
}
