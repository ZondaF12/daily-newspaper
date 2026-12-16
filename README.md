# Daily Newspaper

A personal morning paper on the web. Every morning at 6am UTC a job reads Hacker News, daily.dev and the websites you follow, asks Claude to pick the stories that match your interests, strips each one down to clean text and prints the day's paper. Each paper is a web page and an EPUB you can open in any reader app.

Inspired by [sikozonpc/daily-newspaper](https://github.com/sikozonpc/daily-newspaper), rebuilt for Railway, Cloudflare R2 and the web instead of a Kindle.

## How it works

```mermaid
flowchart LR
    subgraph railway["Railway"]
        cron["edition service<br/>./app edition<br/>0 6 * * *"]
        web["web service<br/>./app serve"]
        db[("MySQL")]
    end
    r2[("Cloudflare R2")]
    hn["Hacker News"]
    rss["RSS / Atom sites"]
    dd["daily.dev"]
    claude["Claude"]
    sites["Article websites"]

    hn & rss & dd -- "1. gather" --> cron
    cron -- "2. pick and rank" --> claude
    sites -- "3. download and clean" --> cron
    cron -- "4. articles + EPUB" --> r2
    cron -- "4. the paper" --> db
    db --> web
    r2 --> web
```

1. **Gather.** Every enabled source is read at once. A source that fails is logged and skipped. Links to the same article from different sources are merged, keeping every source that had it, so a story on Hacker News *and* daily.dev reads as big news. Anything printed in the last 14 days is dropped.
2. **Curate.** Claude gets your interests and up to 120 numbered stories, and answers in strict JSON: 15 picks ranked best first, each with a section and a line on why, plus an editor's note. If there is no `ANTHROPIC_API_KEY`, or the call fails, the paper is ranked by popularity instead and still goes out.
3. **Download.** Picks are fetched in rank order until the paper holds 10 articles. Paywalls, PDFs and anything under 300 words are skipped with the reason logged. Fewer than 3 articles fails the run.
4. **Summarise.** Claude reads the downloaded articles (the first 1,200 words of each) and writes a short *In brief* summary for the top of each article page, so you can tell whether the whole piece is worth reading. If it fails, the articles go out without one.
5. **Store.** Article bodies and the EPUB go to R2 first, then the paper row to MySQL, so the site never links to a file that isn't there yet.

One binary does everything:

| Command | What it does |
| --- | --- |
| `./app serve` | The website on `PORT`, with `/up` for health checks |
| `./app migrate up` / `./app migrate down N` | Runs the embedded SQL migrations |
| `./app setup` | Migrates, then seeds. Runs before every deploy |
| `./app edition` | Builds today's paper, replacing it if it exists |
| `./app seed` | Adds starter sources and interests, only into empty tables |

## The website

| Page | What |
| --- | --- |
| `/` | Today's paper |
| `/papers/2026-12-16` | A past paper; `/articles/N` for each article, `/epub` for the download |
| `/archive` | Every paper |
| `/admin/sources` | Add, turn off or remove sources. Any site with an RSS or Atom feed works |
| `/admin/interests` | Topics and a few lines about you, which the editor reads every morning |

Admin pages ask for `ADMIN_PASSWORD` (any username) and are off while it is empty.

## Running it locally

You need Docker and Go 1.26. `make help` lists every command.

```bash
cp .env.example .env
```

```bash
make up
```

```bash
make edition-docker
```

Open <http://localhost:8080>. `make up` starts MySQL, MinIO (standing in for R2, console on <http://localhost:9101>) and the app, which migrates and seeds the starter sources on start. If port 8080 is taken, run `make up APP_PORT=8282`.

To work on the code with hot reload instead, run `make dev`: MySQL and MinIO stay in Docker and the app runs on your machine through [Air](https://github.com/air-verse/air). `make edition`, `make migrate-up`, `make seed` and `make test` all run against the same Docker database.

New migration: `make migration name=add_something`, which needs the [migrate CLI](https://github.com/golang-migrate/migrate).

## Configuration

| Variable | Needed | What |
| --- | --- | --- |
| `DATABASE_URL` | Yes | `mysql://user:password@host:3306/database`. Railway's `MYSQL_URL` works too |
| `R2_ACCOUNT_ID`, `R2_ACCESS_KEY_ID`, `R2_SECRET_ACCESS_KEY`, `R2_BUCKET` | Yes | The R2 bucket. Locally `R2_ENDPOINT` points at MinIO instead of an account |
| `ANTHROPIC_API_KEY` | No | The Claude editor. Without it, popularity order |
| `ANTHROPIC_MODEL` | No | Defaults to `claude-sonnet-5-5` |
| `DAILYDEV_TOKEN` | No | A personal access token from <https://daily.dev/settings/api>. Without it the daily.dev source is skipped |
| `ADMIN_PASSWORD` | Yes, in production | Protects `/admin` |
| `PAPER_NAME`, `PAPER_SIZE`, `PORT` | No | "The Morning Paper", 10 and 8080 |

## Deploying to Railway

1. **R2.** In Cloudflare, create a bucket and an R2 API token with read and write access to it. Note the account ID, access key ID and secret.
2. **Project.** Create a Railway project from this repo and add a **MySQL** database to it.
3. **Web service.** Railway builds the Dockerfile. In the service's settings set the start command to `./app serve`, the pre-deploy command to `./app setup` (migrate, then seed empty tables), the health check path to `/up` and the restart policy to on failure. Give it a public domain.
4. **Edition service.** Add a second service from the same repo. Set its start command to `./app edition`, its cron schedule to `0 6 * * *` and its restart policy to never. It runs once a day and exits.
5. **Variables.** On both services set `DATABASE_URL` to `${{MySQL.MYSQL_URL}}`, plus the R2 variables, `ANTHROPIC_API_KEY` and, if you use it, `DAILYDEV_TOKEN`. The web service also needs `ADMIN_PASSWORD`. Shared variables save typing them twice.
6. **First paper.** After the first deploy, edit `/admin/interests`, then trigger the edition service from the dashboard rather than waiting for 6am.

Railway cron runs in UTC, so the paper moves an hour against UK time when the clocks change. The edition stops itself after 25 minutes so a stuck run fails loudly instead of overlapping the next one.

## Later

X.com was left out for now: its API bills about $0.005 per post read, and scrapers break and break its terms. Adding it is one file in `internal/sources/` implementing the `Source` interface.
