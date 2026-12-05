# Automatic match observations

A final statistics file answers "what happened". A corner model has to train on
"what was knowable at minute 37", which is a different question. This is the
decision-time series.

## What is stored

`match_observations` holds one row per team per captured minute. It is
append-only: a new poll is a new observation, and a repeated poll inside the
same minute is ignored. It never writes back into `paper_picks`,
`corner_snapshots` or `team_attack_stats`.

| Column | Meaning |
| --- | --- |
| `captured_at` | when the platform read the payload |
| `source_observed_at` | the provider clock behind the minute, when the minute came from the live state |
| `minute` | the provider's own clock (for example `43’` reads as 43) |
| `match_period` | `first_half`, `half_time`, `second_half`, `full_time`, `extra_time` |
| `status` | `live`, `finished`, `scheduled` |
| `goals` | that team's score at the capture |
| `corners` | corners for that team so far |
| `possession`, `shots`, `shots_on_target`, `big_chances` | attacking line |
| `attacks`, `dangerous_attacks`, `xg`, `passes` | published only when the source carries them |
| `yellow_cards`, `red_cards` | cards |
| `missing_fields` | normalized fields the payload did not publish |
| `source_url`, `payload_hash` | evidence and the hash of the exact payload |

## Normalization

FotMob's titles are mapped onto the columns above:

| Provider title | Column |
| --- | --- |
| Ball possession / possession | `possession` |
| Total shots / shots | `shots` |
| Shots on target | `shots_on_target` |
| Big chances | `big_chances` |
| Attacks | `attacks` |
| Dangerous attacks | `dangerous_attacks` |
| Expected goals (xG) / xG | `xg` |
| Passes | `passes` |
| Corners | `corners` |
| Yellow cards / red cards | `yellow_cards` / `red_cards` |

A blank cell stays `NULL` and is named in `missing_fields`. `0` means the
provider reported zero.

## Collection

The existing FotMob live job (`sync_fotmob_corners`, every two minutes) already
fetches `matchDetails` for every live match it can match. The collector re-reads
the same request from the client cache, so an observation costs no extra
network traffic per match. It records the observation after a successful
corner read, and it records it even when no corner pair is published; the two
answer different questions.

A payload whose statistics block is empty is not stored. A payload with at least
one normalized field is stored, with every absent field named.

The minute comes from the provider's `liveTime` when the payload carries it. If
it does not, the live state's minute is used together with the live state's own
capture time. The two clocks are never mixed.

## Current coverage and limits

- FotMob's live payload commonly publishes possession, total shots, shots on
  target and corners. Big chances, passes, xG, attacks, dangerous attacks and
  cards appear on some matches and not others.
- A match that has not opened its statistics block produces no observation.
- The series is captured for live matches the board already polls. A finished
  match is not back-filled into this table; final attacking numbers live in
  `team_attack_stats`, which is a different record with a different meaning.
- No final value is ever inserted at an earlier `captured_at`. If a field was
  not published at the time, it stays missing in that row.

## Using it

```sql
-- One team's decision-time series, only rows where the attacking line exists
SELECT captured_at, minute, possession, shots, shots_on_target, corners
FROM match_observations
WHERE event_id = $1 AND team_id = $2
  AND NOT ('shots' = ANY(missing_fields))
ORDER BY captured_at;
```

A training query should carry `minute`, `captured_at`, `missing_fields` and the
sample count next to any rate it derives. A field that is missing is not zero,
and a row captured at minute 5 is not evidence of the same model state as a row
captured at minute 65.
