package editor

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/zondaf12/daily-newspaper/internal/env"
	"github.com/zondaf12/daily-newspaper/internal/paper"
	"github.com/zondaf12/daily-newspaper/internal/store"
	"golang.org/x/net/html"
)

// The opening of an article carries its point; the cap keeps one long essay from dominating the bill.
const maxWordsPerArticle = 1200

// Briefing is the "In brief" box at the top of the paper.
type Briefing struct {
	Overview string
	// Gists holds a one or two sentence takeaway for each article, keyed by position.
	Gists map[int]string
}

type briefingAnswer struct {
	Overview string        `json:"overview" jsonschema_description:"Three or four sentences on the day's main news across the whole paper, leading with what matters most to this reader."`
	Gists    []articleGist `json:"gists" jsonschema_description:"One entry per article, in article order."`
}

type articleGist struct {
	Article int    `json:"article" jsonschema_description:"The article number."`
	Gist    string `json:"gist" jsonschema_description:"One or two sentences with the article's actual takeaway: the finding, decision, number or argument. Not a teaser."`
}

const briefingSystemPrompt = `You write the "In brief" box at the top of a personal morning newspaper for one reader.
They read it first to decide which articles, if any, are worth their time today, so it has to carry the real news, not tease it.
You are given the text of every article in today's paper, sometimes cut short.
State only what the articles say. Plain, specific and calm: names, numbers and outcomes over adjectives. Speak to the reader as "you".`

// Brief summarises the downloaded articles. Without ANTHROPIC_API_KEY the paper goes out without one.
func Brief(ctx context.Context, articles []paper.Article, interests store.Interests) (Briefing, error) {
	if env.String("ANTHROPIC_API_KEY", "") == "" {
		slog.Warn("ANTHROPIC_API_KEY is not set, the paper has no briefing")
		return Briefing{}, nil
	}
	answerText, err := ask(ctx, "briefing", briefingSystemPrompt, buildBriefingPrompt(articles, interests), briefingAnswer{}, anthropic.BetaOutputConfigEffortLow)
	if err != nil {
		return Briefing{}, err
	}
	return parseBriefing(answerText, len(articles))
}

func buildBriefingPrompt(articles []paper.Article, interests store.Interests) string {
	var prompt strings.Builder
	if len(interests.Topics) > 0 {
		fmt.Fprintf(&prompt, "Topics the reader cares about: %s\n", strings.Join(interests.Topics, ", "))
	}
	if interests.About != "" {
		fmt.Fprintf(&prompt, "In their words: %s\n", interests.About)
	}
	for _, article := range articles {
		fmt.Fprintf(&prompt, "\n--- Article %d: %s (%s) ---\n%s\n", article.Position, article.Title, article.Site, firstWords(plainText(article.Body), maxWordsPerArticle))
	}
	return prompt.String()
}

// parseBriefing keeps only gists for articles that exist; a briefing with no overview is still useful.
func parseBriefing(content string, articleCount int) (Briefing, error) {
	var answer briefingAnswer
	if err := json.Unmarshal([]byte(content), &answer); err != nil {
		return Briefing{}, fmt.Errorf("decode the briefing: %w", err)
	}
	briefing := Briefing{Overview: strings.TrimSpace(answer.Overview), Gists: map[int]string{}}
	for _, gist := range answer.Gists {
		if gist.Article < 1 || gist.Article > articleCount || strings.TrimSpace(gist.Gist) == "" {
			slog.Warn("dropped an invalid gist", "article", gist.Article)
			continue
		}
		briefing.Gists[gist.Article] = strings.TrimSpace(gist.Gist)
	}
	return briefing, nil
}

func plainText(articleHTML string) string {
	tokenizer := html.NewTokenizer(strings.NewReader(articleHTML))
	var text strings.Builder
	for {
		switch tokenizer.Next() {
		case html.ErrorToken:
			return text.String()
		case html.TextToken:
			text.Write(tokenizer.Text())
			text.WriteByte(' ')
		}
	}
}

func firstWords(text string, limit int) string {
	words := strings.Fields(text)
	if len(words) <= limit {
		return strings.Join(words, " ")
	}
	return strings.Join(words[:limit], " ") + " […]"
}
