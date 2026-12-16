# Daily newspaper

## What it does

Every morning a paper of about ten articles appears at `/`. They're picked from Hacker News, daily.dev and any RSS feeds you add, ranked against the interests you write on `/admin/interests`, and stripped down to clean text you read on the site or download as an EPUB. Past papers stay in `/archive`.

## How it works

The daily run, `./app edition`, in order:

1. `edition.Make` loads the last 14 days of papers so their URLs can be skipped.
2. It reads the enabled rows from the `sources` table and turns each into a `sources.Source` with `sources.FromConfig`.
3. `sources.Gather` fetches every source at the same time, then `sources.Merge` folds links to the same article together using `CanonicalURL`.
4. `editor.PickStories` sends the interests and the numbered stories to Claude and gets back JSON in a fixed schema. `parseAnswer` maps story numbers back to stories and drops any out-of-range or repeated numbers. If the call fails, `PopularityOrder` ranks by how many sources had each story, then by score.
5. `articles.Download` fetches the picks in rank order and runs each through `Clean`: readability finds the article, bluemonday strips it to reading tags, and `toXHTML` re-renders it with every tag closed.
6. Each body is uploaded to R2, `epub.Build` binds the EPUB and uploads it, and `store.Papers.Save` writes the row last.

The website (`./app serve`) reads the row from MySQL and article bodies or the EPUB from R2 on demand.

## The pieces

- **`cmd/app/main.go`**: the single binary's commands: `serve`, `migrate`, `setup`, `edition`, `seed`.
- **`internal/paper`**: the `Paper` and `Article` types plus naming rules: R2 keys, titles, today's UTC date.
- **`internal/store`**: MySQL. `db.go` parses the `mysql://` URL Railway hands over. `migrate.go` runs the SQL files embedded from `migrations/`. `papers.go` stores each paper as one row with its articles as JSON. `sources.go` and `interests.go` back the admin pages.
- **`internal/storage`**: the R2 client. R2 speaks the S3 API, so this is the AWS S3 SDK pointed at Cloudflare's endpoint, or at MinIO locally.
- **`internal/sources`**: one file per kind of source behind the `Source` interface, plus merging, canonical URLs and popularity ordering.
- **`internal/editor`**: the Claude call, its prompt and schema, and the fallback.
- **`internal/articles`**: download and cleaning.
- **`internal/epub`**: the front page and one chapter per article.
- **`internal/edition`**: wires the steps above together for one run.
- **`internal/web`**: handlers, templates and CSS, all embedded in the binary. `admin.go` holds the password-protected pages.
- **`internal/seed`**: starter sources and interests, written only into empty tables.

## Unfamiliar APIs and techniques

- **`//go:embed`** ([embed](https://pkg.go.dev/embed)): a compiler directive that copies files into the binary at build time. `migrations.Files`, the templates and `static/style.css` all live inside `./app`, which is why the Docker image only needs the one file.
- **`iofs.New(migrations.Files, ".")` + `migrate.NewWithInstance`** (golang-migrate): `iofs` reads migration files from any `fs.FS`, here the embedded one, so migrations run on Railway without the `migrate` CLI. `MultiStatements` is switched on only for that connection, because a migration file may hold several statements.
- **`ON DUPLICATE KEY UPDATE`** (MySQL): an insert that turns into an update when the unique `day` already exists. It's how rerunning the edition replaces the day's paper instead of failing.
- **`sync.WaitGroup.Go`** ([sync](https://pkg.go.dev/sync#WaitGroup.Go), Go 1.25): starts a goroutine and counts it in one call. `Gather` launches one per source, collects results under a mutex, then `Wait`s for all of them.
- **`http.NewServeMux` patterns like `"GET /papers/{day}"`** ([net/http](https://pkg.go.dev/net/http#hdr-Patterns-ServeMux), Go 1.22): the standard router matches method and path wildcards; `r.PathValue("day")` reads the wildcard. `"GET /{$}"` matches only `/` itself, not every path.
- **`http.NewCrossOriginProtection().Handler(...)`** ([net/http](https://pkg.go.dev/net/http#CrossOriginProtection), Go 1.25): rejects state-changing requests (POST and friends) sent from another site, using the browser's `Sec-Fetch-Site` and `Origin` headers. It stands in for CSRF tokens on the admin forms.
- **`subtle.ConstantTimeCompare`** ([crypto/subtle](https://pkg.go.dev/crypto/subtle)): compares the admin password without leaking through response timing how many leading characters matched.
- **`signal.NotifyContext`** ([os/signal](https://pkg.go.dev/os/signal#NotifyContext)): a context that is cancelled when SIGTERM arrives. Railway sends SIGTERM on redeploy, and `web.Serve` uses it to stop taking requests and let open ones finish.
- **`client.Beta.Messages.New` with `OutputConfig.Format`** (Anthropic Go SDK): structured outputs. The JSON schema reflected from `editorAnswer` constrains Claude's reply to exactly that shape. The beta endpoint is used for `Fallbacks: anthropic.BetaFallbacksParamOfDefault()`, which lets the API re-serve a safety-classifier refusal from a fallback model inside the same call. `Effort: medium` sets how hard the model thinks.
- **`jsonschema.Reflector{AllowAdditionalProperties: false, DoNotReference: true}`** (invopop/jsonschema): builds the schema from the Go struct and its `jsonschema_description` tags, with every field required and no `$ref`s.
- **`readability.FromReader` → `bluemonday` → `html.ParseFragment`/`html.Render`**: the cleaning chain. Readability (the algorithm behind Firefox Reader View) finds the article, bluemonday's allow-list drops everything but reading tags, and re-rendering through `golang.org/x/net/html` turns sloppy HTML into closed, EPUB-safe XHTML.
- **`light-dark()` and `color-scheme: light dark`** (CSS): one colour token that resolves differently in light and dark mode, plus a `prefers-color-scheme` media query as the fallback for older browsers.

## Worth knowing

- **Editor failures don't stop the paper.** An Anthropic error, such as no credits, is logged at error level and the paper falls back to popularity order. Watch the edition logs for `the editor failed`.
- **The daily.dev API is in beta** and needs a personal access token. Without one that source is skipped each run with a warning.
- **Seeding only touches empty tables**, so `./app setup` running before every deploy never undoes your edits.
- **Local ports:** MinIO uses 9100/9101 and the Docker app `APP_PORT` (default 8080), because this Mac already had other services on 9000 and 8080.
- **First thing to change if needs move:** adding X.com is a new `Source` in `internal/sources/` plus a `kind` in `store.Kinds`; nothing else in the pipeline changes.
