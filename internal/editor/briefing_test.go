package editor

import (
	"strings"
	"testing"

	"github.com/zondaf12/daily-newspaper/internal/paper"
	"github.com/zondaf12/daily-newspaper/internal/store"
)

func TestParseBriefingDropsGistsForMissingArticles(t *testing.T) {
	briefing, err := parseBriefing(`{"overview":" Big day. ","gists":[
		{"article":1,"gist":"One happened."},
		{"article":0,"gist":"no such article"},
		{"article":3,"gist":"out of range"},
		{"article":2,"gist":"  "}]}`, 2)
	if err != nil {
		t.Fatal(err)
	}
	if briefing.Overview != "Big day." || len(briefing.Gists) != 1 || briefing.Gists[1] != "One happened." {
		t.Errorf("briefing = %+v", briefing)
	}
}

func TestBuildBriefingPromptUsesPlainCappedArticleText(t *testing.T) {
	longBody := "<p>" + strings.Repeat("word ", maxWordsPerArticle+50) + "</p>"
	prompt := buildBriefingPrompt([]paper.Article{
		{Position: 1, Title: "Go 1.27", Site: "go.dev", Body: "<h2>Release</h2><p>Faster <em>builds</em>.</p>"},
		{Position: 2, Title: "Long read", Site: "b.dev", Body: longBody},
	}, store.Interests{Topics: []string{"Go"}})

	for _, want := range []string{"Topics the reader cares about: Go", "--- Article 1: Go 1.27 (go.dev) ---", "Release Faster builds .", "[…]"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt is missing %q", want)
		}
	}
	if strings.Contains(prompt, "<p>") {
		t.Error("prompt still has HTML tags")
	}
	if wordCount := strings.Count(prompt, "word"); wordCount != maxWordsPerArticle {
		t.Errorf("long article sent %d words, want %d", wordCount, maxWordsPerArticle)
	}
}
