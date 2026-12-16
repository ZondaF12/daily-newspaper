# Article summaries

## What it does

Every article opens with an **In brief** box under its byline. It's two to four sentences saying
what the article actually says (the finding, the decision, the numbers) and what it means for you,
so you can decide whether to read the whole piece. The EPUB's article chapters carry the same box.
The front page is unchanged.

## How it works

The edition run gains one step, after the articles are downloaded and before anything is saved:

1. Gather, curate and download, as before.
2. **Summarise.** `editor.Summarize` sends Claude your interests and the text of every downloaded
   article, each cut to its first 1,200 words, in one request. Claude answers in strict JSON: a
   `summary` per article number.
3. Each summary is stored on its article, inside the paper's `articles` JSON column as `summary`.
   That needs no migration. Older papers simply have no `summary` key.
4. The article page and the EPUB chapter show the box when the article has a summary.

If the call fails, or there is no `ANTHROPIC_API_KEY`, the error is logged and the articles go out
without summaries, the same way a failed editor falls back to popularity order.

The editor's "why" line can't do this job. The editor chooses from titles and feed summaries
before anything is downloaded, so its line says why a story suits you, not what it says. Only after
the download is there real text to summarise.

## The pieces

- **`internal/editor/summaries.go`**: `Summarize`, its prompt, the answer schema, and
  `parseSummaries`, which drops summaries for article numbers that don't exist. `plainText` turns
  an article's stored XHTML back into words. `firstWords` applies the 1,200-word cap.
- **`internal/editor/editor.go`**: the Claude request moved into `ask`, shared by the editor and the
  summariser: schema from a Go type, structured output, refusal fallback, stop-reason checks, and the
  `<role> answered` log line with token counts.
- **`internal/edition/edition.go`**: calls `Summarize` after the download and copies each summary
  onto its article.
- **`paper.Article.Summary`**: tagged `json:"summary,omitempty"`, so it lives in the JSON column
  alongside the article's title, site and reason.
- **`templates/article.html`, `style.css`, `epub.go`**: the box. On the web it's an `<aside>` with
  an accent rule down the left.

## Unfamiliar APIs and techniques

- **`html.NewTokenizer`** ([golang.org/x/net/html](https://pkg.go.dev/golang.org/x/net/html#Tokenizer)):
  walks HTML one token at a time (start tag, end tag, text) without building a tree. `plainText`
  keeps only the `TextToken`s, which is all Claude needs and cheaper than sending markup.
- **Structured outputs** (`OutputConfig.Format` with a JSON schema): Claude's answer must match the
  schema, so it always parses. The values still need checking, which is why `parseSummaries`
  ignores numbers that don't match an article.
- **`Effort: low`**: summarising text in front of it needs little reasoning, so this call runs at
  low effort. The editor, which weighs 120 stories against your interests, stays at medium.
- **One request for all ten**: one call shares the prompt overhead and takes about 20 seconds.
  Ten separate calls would repeat the instructions and interests ten times.

## Worth knowing

- **Cost.** A local run used 20,493 input and 2,208 output tokens on Sonnet 5.5. That's about
  $0.06 a paper, or $1.90 a month, roughly as much as the editor again. Every run logs
  `summariser answered` with the token counts.
- **The cap trades depth for cost.** A 13,000-word essay is summarised from its first 1,200 words,
  and the prompt marks the cut with `[…]`. Raise `maxWordsPerArticle` if long reads get thin
  summaries. Cost grows with it.
- **Reruns redo it.** Running the edition again on the same day rebuilds the summaries along with
  everything else.
