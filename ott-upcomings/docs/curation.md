# Curated releases (`ours`)

The `ours` source fills gaps in TMDB and Watchmode with real, announced India OTT releases. Its release dates take precedence over both. It has two layers:

| Layer              | File                                                                 | Changed by                   |
| ------------------ | -------------------------------------------------------------------- | ---------------------------- |
| 1. Shipped dataset | `internal/sources/ours/dataset.json`, compiled into the app          | Pull request, checked in CI  |
| 2. Local overrides | `OVERRIDES_PATH` (default `data/overrides.json`), read at every sync | Editing the file; no rebuild |

An override entry with the same title and platform replaces the shipped one; other override entries are added. A missing overrides file means no overrides. An unreadable or invalid overrides file is reported in the run record; only the shipped dataset is applied, and nothing from the overrides is marked stale. Each layer is capped at 1 MB.

## Entry schema

```json
{
  "name": "Panchayat",
  "type": "series",
  "season": 5,
  "tmdb_id": 101352,
  "tmdb_type": "tv",
  "platform": "prime-video",
  "release_date": "2026-12-03",
  "languages": ["hi"],
  "genres": ["comedy", "drama"],
  "reference_url": "https://variety.com/2026/tv/news/panchayat-season-5-december-date-prime-video-1236950181/",
  "synopsis": "One neutral sentence.",
  "note": "Source: exact supporting quote from the reference page.",
  "curated_at": "2026-12-09"
}
```

| Field                  | Rules                                                                                                                                                              |
| ---------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `name`                 | Required, at most 200 characters.                                                                                                                                  |
| `type`                 | `movie` or `series`.                                                                                                                                               |
| `season`               | Series only, 1 or more. Required when `tmdb_type` is `tv`.                                                                                                         |
| `tmdb_id`, `tmdb_type` | Optional. They link the entry to TMDB's title (`tmdb:movie:<id>` or `tmdb:tv:<id>:s<season>`), so the title gets TMDB metadata and merges with TMDB's own records. |
| `title_key`            | Optional. Without a TMDB id the key is `ours:<slug-of-name>`, plus `-s<season>` for seasons. A name with no Latin-script letters needs an explicit `ours:<slug>`.  |
| `platform`             | A catalog slug: `netflix`, `prime-video`, `jiohotstar`, `sonyliv`, `zee5`, `aha`, `sunnxt`, `apple-tv`, `mx-player`, `hoichoi` or `others`.                        |
| `release_date`         | `YYYY-MM-DD` (day precision), `YYYY-MM` (month precision) or `null` (TBA). Dates are calendar days in IST.                                                         |
| `languages`, `genres`  | Values from the catalog allow-lists (ISO 639-1 codes; genre slugs such as `thriller`, `sci-fi`).                                                                   |
| `reference_url`        | Required. `https` on a host in `internal/linkhosts/link-hosts.json`.                                                                                               |
| `synopsis`, `note`     | Optional plain text. The synopsis is at most 2,000 characters.                                                                                                     |
| `curated_at`           | `YYYY-MM-DD` when the entry was last checked. Required in the shipped dataset.                                                                                     |

Unknown fields, unknown platforms, languages or genres, a missing or non-allow-listed reference, and duplicate title-and-platform pairs are skipped and listed in the run record. The other entries still apply.

## Sourcing rules

- **Real announcements only.** Every entry needs a public page that states the title, the platform and the India release date or month. Never add a title from memory, a rumour or a guess.
- **Prefer the most official source:** the platform's own newsroom or press page (for example `about.netflix.com` or `press.amazonmgmstudios.com`) or its official YouTube trailer, then established outlets on the allow-list.
- **Copy the supporting sentence into `note`**, so a reviewer can check the entry without hunting through the page.
- **New releases only:** films and seasons premiering on the platform, not old catalogue additions.
- **Link TMDB only on an unambiguous match:** exact title plus a matching year for films, or a season whose `air_date` is near the announced date for series. When in doubt, leave the entry unlinked.
- **Adding a host:** add it to `link-hosts.json` in the same pull request, with a short reason. The web UI uses the same list for reference links.

## Fortnightly review

Every two weeks (or sooner after a big announcement week):

1. Look at the latest sync run record. `sources.ours.old_curated` counts entries last checked more than 60 days ago, and `sources.ours.skipped` lists rejected entries.
2. Re-check each entry due for review against its reference. Update `release_date` when it moved, remove entries the platform has cancelled, and refresh `curated_at`.
3. Add newly announced titles from the window "7 days ago to 90 days ahead". Keep at least 5 entries each for Netflix, Prime Video, JioHotstar, SonyLIV and ZEE5, and at least 40 in total.
4. Run `go test ./internal/sources/ours/` locally. CI runs the same validation, duplicate and minimum checks (`TestShippedDataset`).

Entries whose dates have passed can stay until the next review; the catalog shows them as `released` and the sync window stops importing them after 7 days.

## Initial dataset

The first 43 entries (2026-12-09) cover releases from 3 December 2026 to 3 March 2027:

| Platform    | Entries |
| ----------- | ------- |
| Netflix     | 12      |
| Prime Video | 12      |
| JioHotstar  | 8       |
| ZEE5        | 6       |
| SonyLIV     | 5       |

33 entries are linked to TMDB. Every reference was re-fetched, and its page was checked for the title, the platform and the date before the entry was added.
