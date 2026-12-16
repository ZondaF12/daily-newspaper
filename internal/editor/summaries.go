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

type summariesAnswer struct {
	Summaries []articleSummary `json:"summaries" jsonschema_description:"One entry per article, in article order."`
}

type articleSummary struct {
	Article int    `json:"article" jsonschema_description:"The article number."`
	Summary string `json:"summary" jsonschema_description:"Two to four sentences with what the article actually says: the finding, decision, numbers or argument, and what it means for this reader if anything. Not a teaser."`
}

const summariesSystemPrompt = `You write the short summary printed at the top of each article in a personal morning newspaper for one reader.
They read it first to decide whether the whole article is worth their time, so it has to carry the real substance, not tease it.
You are given the text of every article in today's paper, sometimes cut short.
State only what each article says. Plain, specific and calm: names, numbers and outcomes over adjectives. Speak to the reader as "you".`

// Summarize returns a summary for each article, keyed by position. Without ANTHROPIC_API_KEY there are none.
func Summarize(ctx context.Context, articles []paper.Article, interests store.Interests) (map[int]string, error) {
	if env.String("ANTHROPIC_API_KEY", "") == "" {
		slog.Warn("ANTHROPIC_API_KEY is not set, the articles have no summaries")
		return nil, nil
	}
	answerText, err := ask(ctx, "summariser", summariesSystemPrompt, buildSummariesPrompt(articles, interests), summariesAnswer{}, anthropic.BetaOutputConfigEffortLow)
	if err != nil {
		return nil, err
	}
	return parseSummaries(answerText, len(articles))
}

func buildSummariesPrompt(articles []paper.Article, interests store.Interests) string {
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

// parseSummaries keeps only summaries for articles that exist.
func parseSummaries(content string, articleCount int) (map[int]string, error) {
	var answer summariesAnswer
	if err := json.Unmarshal([]byte(content), &answer); err != nil {
		return nil, fmt.Errorf("decode the summaries: %w", err)
	}
	summaries := map[int]string{}
	for _, answered := range answer.Summaries {
		summary := strings.TrimSpace(answered.Summary)
		if answered.Article < 1 || answered.Article > articleCount || summary == "" {
			slog.Warn("dropped an invalid summary", "article", answered.Article)
			continue
		}
		summaries[answered.Article] = summary
	}
	return summaries, nil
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
