# Data sources

The board keeps one rule above every source: a public page is not an API. A
source is only used when programme access is permitted and the fields it
supplies can be tied to one fixture and one observation time. Sources that
cannot meet that stay listed here as candidates, with no scraper.

## What is integrated

| Source | Role | Access | Fields used | Coverage |
| --- | --- | --- | --- | --- |
| FotMob | primary | public match JSON | score, full-time corners, sometimes period corners | catalogue-wide fixtures it lists |
| ESPN | primary | public site API | fixtures, scores, events, supported final statistics | catalogue-wide |
| ScanGoal | secondary | public match pages | score, full-time corners, half-time score, 1H/2H corner splits, possession, shots, attacks, cards | broad, including lower divisions |
| football-data.co.uk | historical | free season CSV | results, half-time score, corners, shots, fouls, cards, closing odds | English, Scottish and major European divisions |
| open-matchday | historical | free CSV on GitHub / jsDelivr | results, half-time score, full-time and half-by-half corners, shots, cards | 75 competitions; half splits for the top 10 |

### football-data.co.uk

The season CSVs are plain downloads, no key and no signup. The notes page
documents `HC`/`AC` (corners), `HS`/`AS` (shots), `HST`/`AST` (shots on target),
`HF`/`AF` (fouls), cards and closing odds. A blank cell is missing, never zero.
Their terms also name the upstream sources they compile (BBC, Flashscore, ESPN,
Bundesliga.de and others), which is why the raw row is kept as evidence rather
than only the computed pair.

In OddsVault the existing results import now also caches a full-time corner pair
per finished match as source evidence. It never creates a fixture: the row must
match exactly one finished event on competition, date and both teams, and a
published score that contradicts the stored result is treated as a different
fixture.

### ScanGoal

The match page publishes more than the full-time grid. A per-period statistics
panel carries 1st-half and 2nd-half rows, including corners, possession, shots,
attacks, fouls and cards. The adapter now reads those panels for the half corner
pairs; a page without the panel leaves both halves nil.

Checked against the user's example,
[Tondela vs Farense, 15 November 2026](https://scangoal.com/match/tondela-vs-farense-20261115):

| Field | Published value |
| --- | --- |
| Full-time score | Tondela 2-0 Farense (page), half-time 1-0 |
| Full-time corners | 1-7 |
| First-half corners | 0-2 |
| Second-half corners | 1-5 |
| Possession | 50% - 50% |
| Shots on target | 6 - 1 |
| Shots off target | 8 - 1 |
| Attacks / dangerous attacks | 93-82 / 40-50 (page order) |
| Fouls | 8 - 8 |
| Yellow cards | published |
| xG | published on some matches, absent on others |

The halves add up to the full-time pair, so they are usable evidence. After the
decoder change, re-reading the cached ScanGoal pages added first- and second-half
pairs to 20 previously full-time-only fixtures. Access remains the public page;
the paid API is not used.

### open-matchday

A daily CSV compilation of 75 competitions. For the top 10 leagues it publishes
first-half and second-half corner pairs alongside the full-time pair; this is
the only integrated source that fills period splits. The README states the use
is informational and non-commercial with attribution, no key and no rate limit,
and that upstream rights remain with the named providers. Each cached row keeps
the `source` column it was built from, so an open-matchday row is not presented
as independent of its upstream.

A half pair is only accepted when both halves add up to the published full-time
pair. A mismatch drops the halves; it never repairs them.

## Candidates, not integrations

| Source | Access position | Why it is not active |
| --- | --- | --- |
| SofaScore | no public API | Their FAQ says the underlying data is not offered through public API endpoints. The internal endpoints are not a permitted integration. |
| Flashscore | no public API | Public pages only, terms do not permit automated collection. |
| OpenLigaDB | open API | No corner counts, so it adds no corner coverage. Already an open-matchday upstream. |
| TheSportsDB | free tier key | Free tier has results and events but no corner statistics. |
| API-Football | paid API | Requires a paid plan and explicit approval. |
| FBref | web pages | Terms restrict automated collection. |
| Understat | web pages | No corners, no documented API. |

## How field-level fallback works

1. The primary feeds are read first: FotMob, ESPN and ScanGoal payloads already
   linked to the event.
2. If a finished fixture only has a score, or the linked payload carries no
   corner pair, the historical evidence cached by football-data and
   open-matchday is considered.
3. Identity is checked before use: exact linked provider id, then date and both
   teams, with explicit aliases for known spellings. A date-only source compares
   the event's own `start_date`; it is never compared through a UTC conversion
   that could shift a midnight kickoff.
4. Two sources that disagree on the full-time pair produce `conflict`: the pick
   stays `needs_data` with `provider_corner_conflict`, both payloads stay in the
   cache and the audit trail, and no value is chosen because it would win.
5. Two sources that agree on the full-time pair but disagree on the half split
   keep the full-time result and drop the halves, with a note on the fixture
   outcome.
6. A verified row that only carries the full-time pair does not erase a half
   split already verified for the same pair. It may take over the full-time
   source while the half source keeps its own name. If the full-time pair
   changes, the old halves are dropped rather than mixed into the new result.
7. A missing field is never filled with zero, and a verified row is never
   replaced by a missing one.

## Provenance

`fixture_corner_outcomes` now records `full_time_corners_source` and
`full_time_score_source` separately, alongside the existing
`first_half_corner_source` and `second_half_corner_source`. A direct half is
labelled with the provider name; a half computed from the other half and the
full-time pair is labelled `derived:<provider>`.

`provider_request_cache` is the evidence store. Every accepted row keeps its
payload, hash, fetch time and provider id, so a later reader can see exactly
what was received. Settlement audits name the `data_source` that settled the
pick.

## Operational notes

- `sports-sync -once` refreshes results and historical corner evidence for the
  enabled competitions. Each run writes an `import_runs` row
  (`sync_football_results`, `backfill_corner_evidence`).
- `settlement-worker -once` re-reads linked evidence, writes fixture outcomes and
  settles picks. It never settles from a live snapshot.
- The admin page `/admin/sources` lists every source with its access position and
  real coverage counts: fixtures matched, verified full-time and half corners,
  settled picks, conflicts and rate-limit failures.

## Attribution

open-matchday is used under its informational, non-commercial terms and must be
attributed to
[oladeeayo/open-matchday](https://github.com/oladeeayo/open-matchday). Its
upstream providers keep their own rights.
