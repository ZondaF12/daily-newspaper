# Daily Newspaper: implementation plan

> Built. See the [README](../README.md) for how to run it and [features/daily-newspaper.md](features/daily-newspaper.md) for how it works.

A personal morning paper on the web. Every morning a job reads Hacker News, a list of
websites and feeds you choose and daily.dev, lets a Claude editor pick the stories that
match your interests, strips each one down to clean text and saves the day's paper. A
small website shows it, with an EPUB of each paper to download.

**Decisions so far:** Claude (Anthropic API) as the editor, switched from OpenAI during the build; X.com skipped for now (the source interface
leaves room for it); R2 holds article bodies and the daily EPUB; interests are edited on
a password-protected page of the site.

Based on [sikozonpc/daily-newspaper](https://github.com/sikozonpc/daily-newspaper), with
these changes:

| Reference repo | This project |
| --- | --- |
| Laravel Cloud | Railway |
| AWS-style bucket | Cloudflare R2 (S3-compatible, same SDK) |
| Kindle highlights drive the picks | An interests profile you edit on the site drives the picks |
| EPUB emailed to a Kindle | Web page, plus the EPUB as a download for any reader app |
| Hacker News only | Hacker News, RSS/Atom sites, daily.dev (X.com later) |
| Everything in `cmd/` | GopherSocial-style `cmd/` + `internal/` packages |
| `go run` commands | `Makefile` + Docker Compose (MySQL + MinIO for R2) |

## How it works

```mermaid
flowchart LR
    subgraph railway["Railway"]
        cron["Cron service<br/>./app edition<br/>0 6 * * *"]
        web["Web service<br/>./app serve"]
        db[("MySQL")]
    end
    r2[("Cloudflare R2")]
    hn["Hacker News"]
    rss["RSS / Atom sites"]
    dd["daily.dev API"]
    llm["Claude editor"]
    sites["Article websites"]

    hn & rss & dd -- "1. gather stories" --> cron
    cron -- "2. pick and rank" --> llm
    sites -- "3. download and clean" --> cron
    cron -- "4. articles + EPUB" --> r2
    cron -- "4. the paper" --> db
    db --> web
    r2 --> web
```

1. **Gather.** Every enabled source returns a list of stories (title, URL, site, source,
   score). Stories sent in the last 14 days are dropped, and duplicates across sources
   are merged (same canonical URL), keeping a note of every source that had it, since a
   story on HN *and* daily.dev *and* a blog feed is probably big news.
2. **Curate.** The Claude editor gets your interests profile and the numbered stories, and
   answers in strict JSON: ~15 picks ranked best first, each with a section and one line
   on why, plus an editor's note. Without an API key the paper falls back to source score
   order.
3. **Download.** Picks are fetched in rank order until the paper holds 10 articles, each
   cleaned with go-readability + bluemonday. Paywalls, PDFs and anything under 300 words
   are skipped with the reason logged. Fewer than 3 articles fails the run.
4. **Store.** Article bodies and the day's EPUB go to R2 first, then the paper (date,
   note, picks, metadata) to MySQL, so the site never links to a file that isn't there.
5. **Read.** The web service shows today's paper, an archive of past ones, and `/epub/{date}`.

## Sources

Each source implements one interface, so adding a website later is adding config, not code:

```go
type Source interface {
    Name() string
    Fetch(ctx context.Context) ([]Story, error)
}
```

| Source | How | Cost / limits | Notes |
| --- | --- | --- | --- |
| Hacker News | `hnrss.org/frontpage` RSS | Free | Same as the reference |
| Any website | RSS/Atom via `gofeed` | Free | Lobsters, blogs, The Verge, etc. Sites without a feed would need a custom scraper later |
| daily.dev | Public API `GET /feeds/popular` with a personal token | Beta; reported as Plus-only or ~200 req/month free | One call a day fits easily in any quota. Needs checking against your account |

### X.com (later)

Skipped for now. The official X API is pay-per-use (about $0.005 per post read), and
scrapers/Nitter mirrors break constantly and break X's terms. When you want it, it is one
new file in `internal/sources/` that reads an X List with `since_id` cursors and a per-run
cost cap; nothing else in the pipeline changes.

## Project layout

```
cmd/app/main.go            serve | migrate | edition | seed
internal/env/              typed env helpers
internal/config/           sources + interests (from DB, seeded from YAML)
internal/sources/          source.go, hackernews.go, rss.go, dailydev.go
internal/editor/           Claude prompt, JSON schema, fallback ordering
internal/articles/         download + clean
internal/epub/              bind the paper into an EPUB (go-epub)
internal/store/            MySQL: papers, sources, interests
internal/storage/          R2 client (aws-sdk-go-v2 S3 with custom endpoint)
internal/web/              handlers, templates (html/template), static CSS
migrations/                golang-migrate SQL files, embedded into the binary
Dockerfile                 multi-stage, small final image
docker-compose.yml         mysql, minio (+ bucket init), app
Makefile
railway.toml               build + pre-deploy migrate + health check
.air.toml                  hot reload for local web dev
```

## Database (MySQL)

| Table | What |
| --- | --- |
| `papers` | One row per day: date, editor note, picks/articles as JSON, R2 keys for bodies and EPUB |
| `sources` | Your sources: type (`hackernews`, `rss`, `dailydev`), URL, enabled |
| `interests` | Topics and keywords the editor uses, plus a free-text "what I care about", edited on `/interests` |

Migrations are SQL files run with golang-migrate, embedded in the binary so `./app migrate`
works on Railway with no extra tooling, and `make migration name=...` creates new ones.

## Local development

`docker compose up` gives you MySQL 8.4, MinIO (stands in for R2, same S3 API) with the
bucket created, and the web app. Everything is driven through the Makefile:

| Command | Does |
| --- | --- |
| `make up` / `make down` | Start / stop the local stack |
| `make logs` | Follow logs |
| `make dev` | Run the web app on your machine with Air hot reload against the Docker DB |
| `make edition` | Build today's paper locally |
| `make migrate-up` / `make migrate-down` | Run / roll back migrations |
| `make migration name=add_x` | New migration files |
| `make seed` | Load starter sources and interests (from `internal/seed`) into empty tables |
| `make test` / `make lint` | Tests / `go vet` + staticcheck |
| `make build` / `make docker-build` | Binary / image |
| `make db` | MySQL shell |

## Railway

One repo, one image, two services, plus Railway's MySQL:

| Service | Start command | Notes |
| --- | --- | --- |
| `web` | `./app serve` | Public domain, health check `/up`, pre-deploy `./app migrate` |
| `edition` | `./app edition` | Cron schedule `0 6 * * *` (UTC); the process must exit when done |
| MySQL | Railway template | `DATABASE_URL` referenced into both services |

R2 credentials and API keys are Railway variables shared by both services. The `edition`
service has a context timeout so a stuck run fails loudly instead of overlapping the next one.

## Configuration

| Variable | Needed | What |
| --- | --- | --- |
| `DATABASE_URL` | Yes | `mysql://user:pass@host:3306/db` (Railway provides it) |
| `R2_ACCOUNT_ID`, `R2_ACCESS_KEY_ID`, `R2_SECRET_ACCESS_KEY`, `R2_BUCKET` | Yes | Locally these point at MinIO via `R2_ENDPOINT` |
| `ANTHROPIC_API_KEY` | No | The editor. Without it, or if the call fails, popularity order |
| `DAILYDEV_TOKEN` | No | Turns on daily.dev |
| `ADMIN_PASSWORD` | Yes in prod | Protects the sources/interests pages |
| `PAPER_NAME`, `PAPER_SIZE`, `PORT` | No | Defaults: "The Morning Paper", 10, 8080 |

## Build order (one commit each, GopherSocial style)

1. `feat: project skeleton, env and structured logging`
2. `feat: docker compose with mysql and minio, Dockerfile, Makefile`
3. `feat: database connection and migrations`
4. `feat: R2 storage client`
5. `feat: source interface and hacker news source`
6. `feat: rss source and sources table`
7. `feat: article download and cleaning`
8. `feat: editor with interests profile` (OpenAI first, then Claude)
9. `feat: epub builder`
10. `feat: edition command`
11. `feat: web edition (today, archive, article pages, epub download)`
12. `feat: sources and interests admin pages`
13. `feat: daily.dev source`
14. `feat: railway config and deploy docs`
15. `feat: tests for sources, editor parsing and article cleaning`
16. `docs: README`

Each step leaves the app runnable; the paper works end to end after step 11, with the
extra sources layered on after.

## Laravel Go?

Laravel Go is a beta, full-stack Go framework (Inertia + React, auth, queues, ORM-style
models, Postgres by default) that needs Go 1.27+ and a Node build. It is a good fit for a
multi-user web app. For this project, a single binary with one cron job and a handful of
pages, it adds a frontend build, beta API churn and a lot of framework we would not use.
The reference repo runs on Laravel Cloud as plain Go, which shows you don't need Laravel Go
to use Laravel Cloud. Recommendation: plain Go (standard library router + `html/template`)
on Railway, as planned. Worth revisiting if this grows into something other people sign up for.

## Before starting

- Go is 1.25.3 locally; the reference uses 1.26. `brew upgrade go` first (the Docker image
  pins its own version regardless).
- The repo is not under git yet; step 1 runs `git init`.
