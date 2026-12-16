# Paper briefing

## What it does

Every paper opens with an **In brief** box, above the front page. It has a few sentences on the
day's main news, then one or two sentences per article saying what the article actually
says: the finding, the decision, the number. You can read it in a minute and decide whether to
read any of the articles. The EPUB's front page carries the same box. Article pages don't.

## How it works

The edition run gains one step, after the articles are downloaded and before anything is saved:

1. Gather, curate and download, as before.
2. **Brief.** `editor.Brief` sends Claude your interests and the text of every downloaded article,
   each cut to its first 1,200 words. Claude answers in strict JSON: an `overview` and a `gist`
   per article number.
3. The overview is saved on the paper (`papers.briefing`), and each gist on its article (inside
   the `articles` JSON column, as `gist`).
4. The paper page and the EPUB show the box when the paper has a briefing.

If the call fails, or there is no `ANTHROPIC_API_KEY`, the error is logged and the paper goes out
without a briefing, the same way a failed editor falls back to popularity order.

The editor's picks can't do this job. The editor chooses from titles and feed summaries before
anything is downloaded, so its "why" lines say why a story suits you, not what it says. Only
after the download is there real text to summarise.

## The pieces

- **`internal/editor/briefing.go`**: `Brief`, its prompt, the answer schema, and `parseBriefing`,
  which drops gists for article numbers that don't exist. `plainText` turns an article's stored
  XHTML back into words. `firstWords` applies the 1,200-word cap.
- **`internal/editor/editor.go`**: the Claude request moved into `ask`, shared by the editor and
  the briefing: schema from a Go type, structured output, refusal fallback, stop-reason checks,
  and the `<role> answered` log line with token counts.
- **`internal/edition/edition.go`**: calls `Brief` after the download and copies the results onto
  the paper and its articles.
- **`migrations/000004_add_briefing_to_papers`**: a nullable `briefing` column. Reads use
  `COALESCE(briefing, '')`, so papers made before this feature load with no briefing.
- **`paper.Paper.HasBriefing`**: true when there's an overview or any gist. The templates show the
  box only then, so older papers look exactly as they did.
- **`templates/paper.html`, `style.css`, `epub.go`**: the box. On wide screens the gists sit in
  two columns.

## Unfamiliar APIs and techniques

- **`html.NewTokenizer`** ([golang.org/x/net/html](https://pkg.go.dev/golang.org/x/net/html#Tokenizer)):
  walks HTML one token at a time (start tag, end tag, text) without building a tree. `plainText`
  keeps only the `TextToken`s, which is all Claude needs and cheaper than sending markup.
- **Structured outputs** (`OutputConfig.Format` with a JSON schema): Claude's answer must match the
  schema, so it always parses. The values still need checking, which is why `parseBriefing`
  ignores gists for articles that don't exist.
- **`Effort: low`**: summarising text in front of it needs little reasoning, so the briefing runs
  at low effort. The editor, which weighs 120 stories against your interests, stays at medium.
- **`COALESCE(briefing, '')`**: SQL. Returns the first value that isn't NULL, so old rows scan into
  a Go `string` without needing `sql.NullString`.

## Worth knowing

- **Cost.** The first local run used 20,573 input and 1,582 output tokens on Sonnet 5.5. That's about
  $0.06 a paper, or $1.70 a month, roughly as much as the editor again. Every run logs
  `briefing answered` with the token counts.
- **The cap trades depth for cost.** A 13,000-word essay is summarised from its first 1,200 words.
  Raise `maxWordsPerArticle` if long reads get thin gists. Cost grows with it.
- **Reruns redo it.** Running the edition again on the same day rebuilds the briefing along with
  everything else.
