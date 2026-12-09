# TMDB source coverage for Indian OTT releases

A Day 1 check for `add-releases-catalog-api` (task 8.1). It measures how well TMDB alone covers upcoming releases on the five main Indian platforms, and so which platforms need Watchmode resolution or entries in our curated dataset (`ours`).

- **Run on:** 2026-12-09, with the user's TMDB credentials from the git-ignored `.env`.
- **Window:** 90 days, 2026-12-09 to 2027-03-09.
- **Region:** India (`region=IN` for release dates, `watch_region=IN` for platform availability).

This product uses the TMDB API but is not endorsed or certified by TMDB.

## Method

Platform IDs come from `GET /3/watch/providers/{movie,tv}?watch_region=IN`: Netflix `8`, Amazon Prime Video `119`, JioHotstar `2336`, Sony Liv `237` and Zee5 `232`. The counts are TMDB's `total_results` for these `discover` queries:

| Measure                                       | Query                                                                                                                          |
| --------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------ |
| Digital film releases on the platform         | `discover/movie?region=IN&with_release_type=4&release_date.gte=…&release_date.lte=…&watch_region=IN&with_watch_providers=<id>` |
| Film premieres on the platform                | `discover/movie?primary_release_date.gte=…&primary_release_date.lte=…&watch_region=IN&with_watch_providers=<id>`               |
| New series on the platform                    | `discover/tv?first_air_date.gte=…&first_air_date.lte=…&watch_region=IN&with_watch_providers=<id>`                              |
| Indian series airing episodes on the platform | `discover/tv?air_date.gte=…&air_date.lte=…&with_origin_country=IN&watch_region=IN&with_watch_providers=<id>`                   |

TMDB's platform data ("watch providers", supplied by JustWatch) describes where a title can be watched **now**. A title gets it once it's streamable, not when its premiere is announced.

## Results

### Per platform

| Platform           | Digital film releases | Film premieres | New series | Indian series airing episodes | All series airing episodes |
| ------------------ | --------------------: | -------------: | ---------: | ----------------------------: | -------------------------: |
| Netflix            |                     0 |              0 |          0 |                             1 |                         58 |
| Amazon Prime Video |                     2 |              0 |          0 |                             3 |                         36 |
| JioHotstar         |                     0 |              0 |          0 |                            17 |                         79 |
| SonyLIV            |                     1 |              0 |          0 |                             4 |                         15 |
| Zee5               |                     1 |              1 |          0 |                             2 |                          6 |

"All series airing episodes" is mostly long-running shows already on the platform, many of them non-Indian (for example _Law & Order: Special Victims Unit_ and _NCIS_). These are new episodes of existing titles, not premieres.

### What TMDB knows without platform data

| Measure                                                           | Count |
| ----------------------------------------------------------------- | ----: |
| Films with a digital (type 4) release date in India in the window |    20 |
| ... of which already linked to one of the five platforms          |     4 |
| Indian-origin films with a primary release date in the window     |   123 |
| ... of which linked to one of the five platforms                  |     1 |
| Indian-origin new series premiering in the window                 |     7 |
| ... of which linked to one of the five platforms                  |     0 |
| Indian-origin series with episodes airing in the window           |    46 |

## Findings

- **TMDB is good for discovery and metadata, but not for saying which platform a title premieres on.** It knows 123 Indian films and 7 new Indian series due in the window, with dates, posters and synopses. Only 1 of those 130 is linked to one of the five platforms before release.
- **Digital release dates exist but are sparse.** 20 films have an Indian digital release date, and only 4 are linked to a platform.
- **No platform gets new-series premieres from TMDB:** 0 on all five.
- **The episode counts don't help a premiere tracker.** They're ongoing shows already on the platform, such as JioHotstar's daily serials.

## Which platforms need Watchmode or curated data

| Platform           | Watchmode resolution needed | Curated entries (`ours`) needed | Why                                                                              |
| ------------------ | --------------------------- | ------------------------------- | -------------------------------------------------------------------------------- |
| Netflix            | Yes                         | Yes                             | No upcoming film or series is linked to Netflix in TMDB.                         |
| Amazon Prime Video | Yes                         | Yes                             | 2 digital film releases are linked; no premieres or new series.                  |
| JioHotstar         | Yes                         | Yes                             | No upcoming film or series is linked; the 17 Indian series are existing serials. |
| SonyLIV            | Yes                         | Yes                             | 1 digital film release is linked; no premieres or new series.                    |
| Zee5               | Yes                         | Yes                             | 1 film premiere and 1 digital release are linked; no new series.                 |

**Every platform needs both.**

- **TMDB:** finds titles and dates, and supplies metadata.
- **Watchmode** (free plan, within its daily credit budget): confirms a title's platform once it's listed.
- **The curated dataset (`ours`):** carries announced originals with their platform and date before any source links them. This matters most for Netflix, Prime Video and JioHotstar, the platforms with the largest slates of originals.

This matches the date and metadata precedence already decided for `add-daily-release-sync` (`ours` > `tmdb` > `watchmode` for dates). It also confirms that the sync can't use TMDB watch providers alone to assign platforms to upcoming titles.

## Re-running the check

The numbers change daily. To refresh them, run the queries in [Method](#method) with a TMDB read access token (`Authorization: Bearer $TMDB_READ_TOKEN`) or API key from `.env`, using a new 90-day window, and update the tables and the run date.

## TMDB release-date notes (sync, 2026-12-09)

The provider-only counts above understate TMDB. The sync reads each film's India release dates, and their `note` often names the platform ("Netflix", "Zee5", "SonyLIV", "Sun NXT", "Apple TV") before any watch-provider link exists. Series come from the platforms' TMDB networks. In the first real sync, TMDB placed 115 releases on platforms; 23 titles stayed unplaced.

## Watchmode free plan (task 2.7, 2026-12-09)

Checked with the user's free key (`X-API-Key` header, `regions=IN`):

| Call                                                                                                             | Result                                                                                                   |
| ---------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------- |
| `GET /v1/sources/?regions=IN`                                                                                    | 30 India sources, 27 of them `sub` or `free`                                                             |
| `GET /v1/list-titles/?source_ids=203&regions=IN&release_date_start=20261202&release_date_end=20270309` (Netflix) | 10 titles in the window, each with a TMDB id (for example _O Saathi Re_). Results carry no release date. |
| `GET /v1/title/movie-1440539/sources/?regions=IN` (_Itllu Arjuna_, streaming on JioHotstar from 11 Dec)          | `[]`: Watchmode lists a title's sources only once it is available                                        |
| `GET /v1/title/movie-<id>/sources/` for TMDB ids Watchmode doesn't know                                          | `404`: treated as "unknown title", not as a failed request                                               |

How India sources map to platforms:

| Platform    | Watchmode sources                                 |
| ----------- | ------------------------------------------------- |
| Netflix     | Netflix (203)                                     |
| Prime Video | Prime Video (26), Prime Video Free with Ads (365) |
| JioHotstar  | JioHotstar (447)                                  |
| SonyLIV     | Sony LIV (459)                                    |
| ZEE5        | Zee5 (450)                                        |
| Apple TV    | AppleTV+ (371)                                    |
| Sun NXT     | Sun Nxt (433)                                     |
| MX Player   | Amazon MX Player (461)                            |

Channels resold through another service, such as "Discovery+ (Via Amazon Prime)" or "AMC+ Amazon Channel", are not mapped, so they are never counted as Prime Video premieres.

**Decision:** discovery stays enabled. List-titles returns titles on each platform with release dates in the window, and the sync dates them from TMDB (no credit) or one details lookup. Platform resolution stays as well, but it mainly helps titles at or after release, because Watchmode has no sources for unreleased titles.

## First real sync (task 5.3, 2026-12-09)

`npm run sync` with the real TMDB and Watchmode keys on an empty database finished as `success` in 35 s.

| Source      | Status | Titles |                 Releases |                   Requests |
| ----------- | ------ | -----: | -----------------------: | -------------------------: |
| `tmdb`      | ok     |    139 | 115 (23 titles unplaced) |                        223 |
| `watchmode` | ok     |      8 |                       14 | 41 credits (budget 80/day) |
| `ours`      | ok     |     43 |                       43 |                       none |

Catalog releases by platform after the merge:

| Platform    | Releases | Date taken from               |
| ----------- | -------: | ----------------------------- |
| Netflix     |       70 | tmdb 52, ours 12, watchmode 6 |
| Prime Video |       39 | tmdb 26, ours 12, watchmode 1 |
| JioHotstar  |       11 | ours 8, tmdb 3                |
| Apple TV    |        9 | tmdb 9                        |
| SonyLIV     |        7 | ours 5, tmdb 2                |
| ZEE5        |        7 | ours 6, tmdb 1                |
| hoichoi     |        1 | tmdb                          |
| Sun NXT     |        1 | tmdb                          |

All five named platforms have releases. 164 titles in all; 141 have a TMDB poster. A second run the same day stopped Watchmode cleanly at the daily budget (`budget_exhausted` at 80 credits) while TMDB and `ours` still applied.

As expected from the coverage check above, the curated dataset supplies most of the JioHotstar, SonyLIV and ZEE5 releases.
