# Corner decision data foundation

Every paper pick now freezes the full decision-time state and is later joined to
a verified post-match record. The pace model and its Poisson arithmetic are
unchanged; this work adds provenance, period outcomes and an evaluation
dataset.

## What was extended

| Object | Role |
| --- | --- |
| `paper_picks` | The decision snapshot. Existing frozen columns stay; new columns add period, half state, prior, form sample and model identity. |
| `fixture_corner_outcomes` | One verified post-match row per fixture: HT/FT scores, 1H/2H/FT corner pairs, sources and reconciliation status. |
| `paper_pick_settlement_audits` | Append-only settlement record, now carrying `result_code`, `reason_code`, `data_source`, `rule_version` and `evaluation_version`. |
| `paper_pick_stats` | Optional manual panel capture (xG, shots, possession, ...) stored beside the pick, never merged into it. |

## Decision-time columns on `paper_picks`

Frozen at insert and never rewritten:

```
match_period                  pre_match | first_half | second_half | extra_time
first_half_corners_so_far     total at the pick when minute <= 45, else the break snapshot
second_half_corners_so_far    NULL before the break, total - break after it
prior_rate, prior_method      the historical prior the projection blended in
home_form_avg_total, away_form_avg_total
home_form_sample, away_form_sample
model_name, model_version                  corner_pace / v1
projection_formula_version                 posterior_poisson_v1
feature_schema_version, strategy_name, strategy_version
```

Derived by generated columns, so they cannot drift:

```
bookmaker_implied_probability    round(1/odds, 4)
selected_model_probability       model_over for over, model_under for under
model_minus_implied_probability  selected probability - implied
score_difference_at_pick, home_is_leading, away_is_leading, is_draw, total_goals_at_pick
```

`NULL` means the value was not knowable at the pick. A missing half is never
stored as zero.

## Outcome semantics

`paper_picks.status` keeps its coarse UI contract: `pending`, `won`, `lost`,
`push`, `void`. The audit's `result_code` carries the richer language:
`hit`, `miss`, `push`, `void`, `pending`, `needs_data`, `not_gradable`.

A fixture outcome is `verified` when the full-time corner pair is confirmed.
Period pairs are used exactly as published. If only one half is published, the
other is derived from the verified full-time pair and
`second_half_corner_source` (or `first_half_corner_source`) is set to
`derived_from_verified_totals`. If the published halves do not add up, the
fixture is marked `conflict` with `period_corner_mismatch` and the halves are
dropped, never repaired. Two providers disagreeing on the full-time pair gives
`conflict` with `provider_conflict`.

A pick settles from the verified full-time pair only. A period conflict does not
invent a result and does not overturn a verified full-time pair.

## Where the data comes from

| Field | Source | Notes |
| --- | --- | --- |
| corners, scores, minute | odds feed + live state | our snapshot pipeline |
| 1H/2H corner pairs | FotMob period stats | only when the payload publishes them |
| HT score | FotMob match event | only when the payload publishes it |
| final corner pair | FotMob / ESPN terminal payload | identity, kickoff and pair checked |
| researched finals | manual settlement (scangoal, ownedcore, ...) | full-time pair only, source recorded |
| xG, shots, possession, dangerous attacks, cards | not in our feed | no provider column is invented; the optional manual panel is the only source today |

ESPN publishes only full-time corners, so its outcomes are full-time only. The
manual panel in the pick form is the only source for attacking statistics, and
it is labelled `stats_at_save`, never mixed with provider data.

## Settlement flow

1. A pick freezes the decision columns.
2. `SettlePaperPicks` (every 5 minutes) re-reads terminal provider payloads,
   settles pending picks, writes the audit row and upserts the fixture outcome.
3. `SyncCornerOutcomes` (every 15 minutes) fills outcomes for finished fixtures
   with a cached terminal payload, whether or not a pick exists.
4. Manual finals write a full-time outcome with the source string.

Finished results are terminal: a pick with a verified settlement is not
re-evaluated from a lagging feed.

## Endpoints (admin, signed-in)

`GET /api/v1/admin/predictions`

Filters: `competition`, `team`, `minute_from`, `minute_to`, `line_from`,
`line_to`, `model_version`, `result`, `first_half_from`, `first_half_to`,
`score_state` (`leading|drawing|trailing`), `date_from`, `date_to`, `limit`,
`offset`.

Each row contains the decision-time fields, the settlement block, the outcome
block (HT/FT scores, 1H/2H/FT corners) and the optional manual stats.

`GET /api/v1/admin/calibration?model_version=v1`

Buckets below 50%, then 50-54.9% through 80%+, plus `all`. Each bucket reports
predictions, wins, losses, pushes, hit rate, average predicted probability and
the calibration difference. Pushes are counted but excluded from the hit rate.

Personal bets are never part of either endpoint.

## No leakage

- Prediction columns are written once, at insert.
- Outcome data lives in a different table, joined by `event_id`.
- Generated probability and score columns read only frozen pick columns.
- The settlement audit copies evidence but never writes back into the pick's
  decision columns.
- Multiple picks on one fixture are separate observations at different minutes.

## Backfills applied

- Existing picks: `model_name`/`model_version` defaulted to `corner_pace`/`v1`;
  half state filled from our own snapshots where the break was observed.
- Existing audits: `result_code`, `reason_code`, `data_source`, `rule_version`
  and `evaluation_version` mapped from the coarse status and evidence.
- Fixture outcomes: over a thousand filled by decoding cached terminal payloads
  (period pairs where published), plus 41 full-time-only rows recovered from
  existing settlement evidence.

No historical field was inferred. Missing period data stays `NULL`.

## Known gaps

- Our live feed does not carry xG, shots, dangerous attacks, possession or cards.
  No provider stat columns were added, because they would only ever hold NULL
  today. The manual panel (`paper_pick_stats`) records them when a person reads
  them; when a provider supplies them, add explicit frozen columns rather than
  reusing outcome fields.
- The board does not display the historical similar-state rate yet. The dataset
  endpoint supports the query; the UI should only show it once the sample is
  large enough.
- `personal_bets` remain a separate user decision. Linking a bet to a pick is
  possible by event; the dataset never treats a bet as a model prediction.
