# OTT Upcoming Releases Tracker

Tracks upcoming OTT releases in India (Netflix, Prime Video, JioHotstar, SonyLIV, Zee5 and more), with search, filters, a calendar, a watchlist and email reminders.

## Repository layout

| Path | Contents |
| --- | --- |
| [`ott-upcomings/`](ott-upcomings/) | The application: Next.js 16.5 (App Router) with Go route handlers and SQLite |
| [`openspec/`](openspec/) | Specifications and change plans (OpenSpec). Start with [`openspec/config.yaml`](openspec/config.yaml) and [`openspec/changes/`](openspec/changes/) |
| `.agents/`, `.claude/`, `.grok/`, `.kiro/` | OpenSpec skills for AI coding agents |

## Run locally

Requires Node 26+ (see `ott-upcomings/.nvmrc`) and Go 1.26+ on `PATH`.

```bash
cd ott-upcomings
cp .env.example .env   # fill in values; never commit .env
npm ci
npm run dev
```

Paths in OpenSpec artifacts are relative to `ott-upcomings/`. Repo-root paths are written with a leading `/`, for example `/.github/workflows/ci.yml`.
