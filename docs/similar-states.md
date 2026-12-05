# Historical similar-state engine

An empirical layer that answers "when the match looked like this, what
happened?" It is independent of the pace model and the bookmaker price. All
three remain separate numbers:

```
model probability      from the frozen projection and Poisson arithmetic
historical hit rate    from genuinely similar settled decisions
implied probability    1 / decimal odds
```

Nothing here modifies the pace model or a recorded pick.

## Source cohort

Only `paper_picks` joined to `fixture_corner_outcomes` and the latest
settlement audit. Personal bets are never in the cohort. Missing values stay
missing; a candidate is dropped only when the active profile requires a
feature it does not have.

## Profiles

Each profile is a named, versioned list of features. The registry lives in
`backend/internal/similarstate/profiles.go`, so a profile can be read and
audited line by line.

| Feature | Method | Default | Strict | Broad |
| --- | --- | --- | --- | --- |
| score_state | exact | required, w2 | required, w2 | optional, w1 |
| match_minute | numeric range | ±5, w2, required | ±3, w2, required | ±10, w1, required |
| total_corners | numeric range | ±1, w3, required | exact, w3, required | ±2, w2, required |
| selected_line | numeric range | ±1.0, w2, required | ±0.5, w2, required | ±1.5, w1, required |
| projection | numeric range | ±1.5, w2 | ±1.0, w2, required | ±2.5, w1 |
| model_probability | numeric range | ±0.10, w1 | ±0.05, w1, required | ±0.20, w1 |
| competition | exact | - | optional, w1 | - |

Profiles are `corner_similarity_v1`, `corner_similarity_strict_v1` and
`corner_similarity_broad_v1`, version `1`. The selected side is always a gate:
an over pick never joins an under cohort.

## Score

For a numeric feature:

```
feature_score = max(0, 1 - |query - candidate| / tolerance)
```

For an exact feature: `1` when equal, `0` otherwise. The overall score is:

```
score = sum(weight * feature_score) / sum(weight of applicable features)
```

Required features gate the candidate; optional features only contribute when
both sides have the value, and a miss scores 0 without excluding the row. The
score is deterministic, reproducible and returned with every match.

## Narrowing and leakage

SQL narrows on `side`, the cutoff, the model version and the **required**
features only. Optional features never remove a row; they lower its score.
The response reports candidates, exclusions for missing required data and
exclusions outside tolerance.

Leakage rules:

- Candidates must be captured strictly before the query cutoff.
- When a fixture or pick is supplied, snapshots of that same fixture are
  excluded entirely, because their outcome is the query match's own future.
- Live mode also requires the candidate's kickoff plus three hours to be before
  the cutoff, so an outcome that was not knowable at the decision time cannot
  enter the cohort.
- `mode=retrospective` disables the finish-time guard for offline analysis. The
  same-fixture exclusion still applies.

## Dedupe

A fixture can produce several snapshots. `dedupe` controls the cohort:

| Value | Behaviour |
| --- | --- |
| `none` | every snapshot is its own observation |
| `closest_state_per_fixture` | keep the highest-scoring snapshot per fixture (default) |
| `earliest_pick_per_fixture` | keep the earliest snapshot per fixture |

The response reports `deduped_from` so the reduction is visible.

## Metrics

`sample_size` is the deduped cohort. `settled_sample_size` is hits plus
misses. `outcome_sample_size` is the rows with a verified full-time corner
total.

Hit rate is `hits / (hits + misses)`. Void, needs-data, pending and
not-gradable are counted separately and never treated as losses. Over, under
and push rates apply the **query's** line to every matched final for that
line's perspective. Remaining corners are `full-time - corners at pick`, only
when both are verified, with average, median, p25 and p75.

`historical_minus_model` compares the cohort hit rate with the query's model
probability. `historical_minus_implied` compares it with the query's implied
price. Both are descriptive; neither changes a recommendation.

Sample quality labels, based on settled rows:

| settled | label |
| --- | --- |
| 0-9 | insufficient |
| 10-24 | very_low |
| 25-49 | low |
| 50-99 | moderate |
| 100+ | stronger |

The UI never prints a percentage below 10 settled states; it prints the count
and "Insufficient sample".

## API

`GET /api/v1/admin/similar-states` (signed-in admin guard).

Parameters: `pick_id` or an explicit state (`minute`, `total_corners`,
`home_score`, `away_score`, `score_state`, `line`, `selected_side`,
`projection`, `model_probability`, `bookmaker_odds`, `competition_id`,
`fixture_id`/`event_id`), `profile`, per-feature tolerance overrides, `before`,
`mode=live|retrospective`, `same_model_version`, `model_version`, `dedupe`,
`limit` (matches, max 100), `offset`.

Response: `query_state`, `profile`, `sample_size`, `settled_sample_size`,
`sample_quality`, `metrics`, `diagnostics`, `matches`, `pagination`.

`GET /api/v1/admin/calibration` now accepts `group_by`:
`minute_bucket`, `line_bucket`, `score_state`, `competition`, `side`,
`first_half_bucket`, `match_period`. It returns the overall buckets plus a
`segments` array of the same bucket table per slice.

## UI

- Every live card has a `similar states` button beside the model strip. It
  opens a drawer with the profile selector (default, strict, broad), side
  toggle and fixture dedupe selector.
- The drawer shows the sample quality, hit rate only when the sample is large
  enough, average full-time, remaining and second-half corners, the
  over/under rate at the current line, the model-vs-history and
  history-vs-price differences, the scoring diagnostics and the matched rows
  with their similarity scores.
- `/admin/calibration` has a segment selector; each segment renders the same
  probability buckets.

## Current dataset limit

The cohort is small today. A live query from the board commonly finds fewer
than ten settled states, which the UI reports as insufficient rather than a
percentage. Broad and retrospective profiles are there to inspect the wider
cohort transparently.
