package editor

import (
	"strings"
	"testing"

	"github.com/zondaf12/daily-newspaper/internal/sources"
	"github.com/zondaf12/daily-newspaper/internal/store"
)

var testStories = []sources.Story{
	{Title: "First", URL: "https://a.dev/1", Site: "a.dev", Sources: []string{"Hacker News"}},
	{Title: "Second", URL: "https://b.dev/2", Site: "b.dev", Sources: []string{"daily.dev", "Lobsters"}, Summary: "About B"},
}

func TestParseAnswerDropsOutOfRangeAndRepeatedPicks(t *testing.T) {
	editorial, err := parseAnswer(`{"editor_note":"Hi","picks":[
		{"story":2,"section":"Software","why":"B"},
		{"story":2,"section":"Software","why":"again"},
		{"story":9,"section":"Nope","why":"out of range"},
		{"story":1,"section":"Ideas","why":"A"}]}`, testStories)
	if err != nil {
		t.Fatal(err)
	}
	if len(editorial.Picks) != 2 || editorial.Picks[0].Story.Title != "Second" || editorial.Picks[1].Story.Title != "First" {
		t.Errorf("picks = %+v", editorial.Picks)
	}
}

func TestParseAnswerFailsWithNoValidPicks(t *testing.T) {
	if _, err := parseAnswer(`{"editor_note":"Hi","picks":[{"story":0,"section":"x","why":"y"}]}`, testStories); err == nil {
		t.Error("want an error when every pick is invalid")
	}
}

func TestBuildPromptIncludesInterestsSourcesAndSummaries(t *testing.T) {
	prompt := buildPrompt(testStories, store.Interests{Topics: []string{"Go", "AI"}, About: "I build apps."})
	for _, want := range []string{"Go, AI", "I build apps.", "2. Second (b.dev) — found on daily.dev, Lobsters", "About B"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt is missing %q:\n%s", want, prompt)
		}
	}
}

func TestPopularityOrderWithoutAnEditor(t *testing.T) {
	editorial := PopularityOrder(testStories)
	if len(editorial.Picks) != 2 || editorial.EditorNote == "" {
		t.Errorf("editorial = %+v", editorial)
	}
}
