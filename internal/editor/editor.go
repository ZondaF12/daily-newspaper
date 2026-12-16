package editor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/invopop/jsonschema"
	"github.com/zondaf12/daily-newspaper/internal/env"
	"github.com/zondaf12/daily-newspaper/internal/sources"
	"github.com/zondaf12/daily-newspaper/internal/store"
)

const (
	// Some downloads always fail, so the editor ranks more stories than fit in the paper.
	PickCount           = 15
	maxStoriesForEditor = 120
	defaultModel        = "claude-sonnet-5-5"
	maxAnswerTokens     = 16000
)

// Pick is a story the editor chose, with the section and reason it gave.
type Pick struct {
	Story   sources.Story
	Section string
	Why     string
}

type Editorial struct {
	EditorNote string
	Picks      []Pick
}

// The model fills this shape. Numbers point into the numbered story list, which is far
// more reliable than asking it to copy URLs back.
type editorAnswer struct {
	EditorNote string       `json:"editor_note" jsonschema_description:"Two or three sentences to the reader about today's paper and how it connects to their interests. Warm, plain, no hype."`
	Picks      []editorPick `json:"picks" jsonschema_description:"Stories ranked best first."`
}

type editorPick struct {
	Story   int    `json:"story" jsonschema_description:"The story number."`
	Section string `json:"section" jsonschema_description:"A one or two word newspaper section, such as Software, AI, Science, Ideas or Business."`
	Why     string `json:"why" jsonschema_description:"One sentence telling the reader why this story is for them, tied to their interests where it honestly fits."`
}

const systemPrompt = `You are the editor of a personal morning newspaper for one reader.
You know them through the interests they wrote down.
From today's stories, gathered from Hacker News, daily.dev and websites they follow, pick the %d stories this reader will most want to read with a coffee, ranked best first.
A story listed by several sources is probably big news; weigh that, but prefer substance that matches their interests over raw popularity.
Skip job posts, pure product launches and listicles unless they clearly matter to this reader. Avoid picking several stories about the same event.
Speak to the reader directly as "you". Never invent facts about a story beyond its title, site and summary.`

// PickStories asks the model to choose and rank stories. Without ANTHROPIC_API_KEY the paper
// still goes out, ranked by how many sources had each story and their scores.
func PickStories(ctx context.Context, stories []sources.Story, interests store.Interests) (Editorial, error) {
	if len(stories) == 0 {
		return Editorial{}, errors.New("no stories to pick from")
	}
	candidates := sources.ByPopularity(stories)[:min(maxStoriesForEditor, len(stories))]
	if env.String("ANTHROPIC_API_KEY", "") == "" {
		slog.Warn("ANTHROPIC_API_KEY is not set, ranking by popularity")
		return PopularityOrder(candidates), nil
	}

	answerText, err := ask(ctx, "editor", fmt.Sprintf(systemPrompt, min(PickCount, len(candidates))), buildPrompt(candidates, interests), editorAnswer{}, anthropic.BetaOutputConfigEffortMedium)
	if err != nil {
		return Editorial{}, err
	}
	return parseAnswer(answerText, candidates)
}

// ask sends one request whose answer must match answerShape's JSON schema, and returns that JSON.
func ask(ctx context.Context, role, system, prompt string, answerShape any, effort anthropic.BetaOutputConfigEffort) (string, error) {
	schemaReflector := jsonschema.Reflector{AllowAdditionalProperties: false, DoNotReference: true}
	answerSchema := schemaReflector.Reflect(answerShape)
	answerSchema.Version = ""
	answerSchemaJSON, err := json.Marshal(answerSchema)
	if err != nil {
		return "", err
	}

	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	client := anthropic.NewClient()
	response, err := client.Beta.Messages.New(ctx, anthropic.BetaMessageNewParams{
		Model:     anthropic.Model(env.String("ANTHROPIC_MODEL", defaultModel)),
		MaxTokens: maxAnswerTokens,
		System:    []anthropic.BetaTextBlockParam{{Text: system}},
		Messages: []anthropic.BetaMessageParam{
			anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(prompt)),
		},
		OutputConfig: anthropic.BetaOutputConfigParam{
			Effort: effort,
			Format: anthropic.BetaJSONOutputFormatParam{Schema: json.RawMessage(answerSchemaJSON)},
		},
		// A safety-classifier refusal is re-served by a fallback model in the same call.
		Fallbacks: anthropic.BetaFallbacksParamOfDefault(),
		Betas:     []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01},
	})
	if err != nil {
		return "", fmt.Errorf("ask the %s: %w", role, err)
	}
	switch response.StopReason {
	case anthropic.BetaStopReasonRefusal:
		return "", fmt.Errorf("the %s refused: %s", role, response.StopDetails.Explanation)
	case anthropic.BetaStopReasonMaxTokens:
		return "", fmt.Errorf("the %s ran out of tokens before finishing its answer", role)
	}

	var answerText strings.Builder
	for _, block := range response.Content {
		if text, isText := block.AsAny().(anthropic.BetaTextBlock); isText {
			answerText.WriteString(text.Text)
		}
	}
	slog.Info(role+" answered", "model", response.Model, "input_tokens", response.Usage.InputTokens, "output_tokens", response.Usage.OutputTokens)
	return answerText.String(), nil
}

func buildPrompt(stories []sources.Story, interests store.Interests) string {
	var prompt strings.Builder
	prompt.WriteString("About the reader:\n")
	if interests.IsEmpty() {
		prompt.WriteString("They have not said yet; pick what a curious software developer would enjoy.\n")
	}
	if len(interests.Topics) > 0 {
		fmt.Fprintf(&prompt, "Topics they care about: %s\n", strings.Join(interests.Topics, ", "))
	}
	if interests.About != "" {
		fmt.Fprintf(&prompt, "In their words: %s\n", interests.About)
	}

	prompt.WriteString("\nToday's stories:\n")
	for number, story := range stories {
		fmt.Fprintf(&prompt, "%d. %s (%s) — found on %s", number+1, story.Title, story.Site, strings.Join(story.Sources, ", "))
		if story.Score > 0 {
			fmt.Fprintf(&prompt, ", score %d", story.Score)
		}
		prompt.WriteString("\n")
		if story.Summary != "" {
			fmt.Fprintf(&prompt, "   %s\n", story.Summary)
		}
	}
	return prompt.String()
}

// parseAnswer trusts the schema for the shape, not the values: numbers can be out of range or repeated.
func parseAnswer(content string, stories []sources.Story) (Editorial, error) {
	var answer editorAnswer
	if err := json.Unmarshal([]byte(content), &answer); err != nil {
		return Editorial{}, fmt.Errorf("decode the editor's answer: %w", err)
	}
	editorial := Editorial{EditorNote: answer.EditorNote}
	isPicked := map[int]bool{}
	for _, answerPick := range answer.Picks {
		if answerPick.Story < 1 || answerPick.Story > len(stories) || isPicked[answerPick.Story] {
			slog.Warn("dropped an invalid pick", "story", answerPick.Story)
			continue
		}
		isPicked[answerPick.Story] = true
		editorial.Picks = append(editorial.Picks, Pick{
			Story:   stories[answerPick.Story-1],
			Section: answerPick.Section,
			Why:     answerPick.Why,
		})
	}
	if len(editorial.Picks) == 0 {
		return Editorial{}, errors.New("the editor picked no valid stories")
	}
	return editorial, nil
}

// PopularityOrder is the paper without an editor: most-agreed-on stories first.
func PopularityOrder(stories []sources.Story) Editorial {
	editorial := Editorial{
		EditorNote: "No editor today, so these are the stories most of your sources agreed on, highest scored first.",
	}
	ranked := sources.ByPopularity(stories)
	for _, story := range ranked[:min(PickCount, len(ranked))] {
		editorial.Picks = append(editorial.Picks, Pick{Story: story, Section: story.Sources[0], Why: story.Summary})
	}
	return editorial
}
