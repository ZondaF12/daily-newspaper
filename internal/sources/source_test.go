package sources

import (
	"strings"
	"testing"
)

func TestCanonicalURLMatchesTheSameArticle(t *testing.T) {
	sameArticle := []string{
		"https://www.example.com/posts/go-generics/",
		"http://example.com/posts/go-generics?utm_source=hn",
		"https://example.com/posts/go-generics#comments",
	}
	want := CanonicalURL(sameArticle[0])
	for _, link := range sameArticle[1:] {
		if got := CanonicalURL(link); got != want {
			t.Errorf("CanonicalURL(%q) = %q, want %q", link, got, want)
		}
	}
}

func TestCanonicalURLKeepsMeaningfulQuery(t *testing.T) {
	if CanonicalURL("https://example.com/item?id=1") == CanonicalURL("https://example.com/item?id=2") {
		t.Error("different ids should not merge")
	}
}

func TestMergeKeepsEverySourceAndTheHighestScore(t *testing.T) {
	merged := Merge([]Story{
		{Title: "Go 2", URL: "https://go.dev/blog/go2", Sources: []string{"Hacker News"}, Score: 300},
		{Title: "Go 2!", URL: "https://go.dev/blog/go2/?utm_source=dailydev", Sources: []string{"daily.dev"}, Score: 40, Summary: "A summary"},
		{Title: "Other", URL: "https://example.com/other", Sources: []string{"Lobsters"}},
	})
	if len(merged) != 2 {
		t.Fatalf("got %d stories, want 2", len(merged))
	}
	goStory := merged[0]
	if len(goStory.Sources) != 2 || goStory.Score != 300 || goStory.Summary != "A summary" {
		t.Errorf("merged story = %+v", goStory)
	}
}

func TestByPopularityPrefersStoriesSeveralSourcesFound(t *testing.T) {
	sorted := ByPopularity([]Story{
		{Title: "High score", Sources: []string{"Hacker News"}, Score: 900},
		{Title: "Everywhere", Sources: []string{"Hacker News", "daily.dev"}, Score: 10},
	})
	if sorted[0].Title != "Everywhere" {
		t.Errorf("first story = %q, want Everywhere", sorted[0].Title)
	}
}

func TestHackerNewsPoints(t *testing.T) {
	description := `<p>Article URL: <a href="https://x.dev">https://x.dev</a></p><p>Points: 412</p><p># Comments: 87</p>`
	if points := hackerNewsPoints(description); points != 412 {
		t.Errorf("points = %d, want 412", points)
	}
	if points := hackerNewsPoints("no points here"); points != 0 {
		t.Errorf("points = %d, want 0", points)
	}
}

func TestPlainSummaryStripsTagsAndShortens(t *testing.T) {
	summary := plainSummary("<p>Hello &amp; <b>welcome</b> to the paper, it is good to see you</p>")
	if summary != "Hello & welcome to the paper, it is good to see you" {
		t.Errorf("summary = %q", summary)
	}
	if bare := plainSummary(`<a href="https://lobste.rs/s/x">Comments</a>`); bare != "" {
		t.Errorf("bare link text kept as summary: %q", bare)
	}
	long := plainSummary(strings.Repeat("word ", 200))
	if len([]rune(long)) != maxSummaryLength+1 {
		t.Errorf("long summary has %d runes", len([]rune(long)))
	}
}
