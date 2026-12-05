-- Timestamped match observations.
--
-- A final statistics file answers "what happened". It cannot answer "what was
-- knowable at minute 37", which is the question a corner model has to train on.
-- This table is the append-only decision-time series: one row per team per
-- captured minute, with the attacking numbers the provider published at that
-- moment and the fields it did not publish left NULL and named.
--
-- It is deliberately separate from paper_picks, corner_snapshots and
-- team_attack_stats. Frozen picks are never back-filled from it, and a final
-- attacking line never substitutes for a live one.
CREATE TABLE match_observations (
    id                 bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    event_id           bigint NOT NULL REFERENCES events (id) ON DELETE CASCADE,
    provider           text NOT NULL,
    team_id            bigint NOT NULL REFERENCES teams (id) ON DELETE CASCADE,
    is_home            boolean NOT NULL,
    -- When the platform captured the payload.
    captured_at        timestamptz NOT NULL,
    -- When the provider's live state behind the minute was last observed.
    source_observed_at timestamptz,
    minute             integer,
    match_period       text,
    status             text,
    goals              integer,
    corners            integer,
    possession         numeric(5, 2),
    shots              integer,
    shots_on_target    integer,
    big_chances        integer,
    attacks            integer,
    dangerous_attacks  integer,
    xg                 numeric(5, 2),
    passes             integer,
    yellow_cards       integer,
    red_cards          integer,
    -- Normalized fields the source did not publish in this payload. An absent
    -- value is never turned into zero.
    missing_fields     text[] NOT NULL DEFAULT '{}',
    source_url         text,
    payload_hash       text,
    CONSTRAINT match_observations_minute_check CHECK (
        minute IS NULL OR (minute >= 0 AND minute <= 130)
    ),
    CONSTRAINT match_observations_goals_check CHECK (goals IS NULL OR goals >= 0),
    CONSTRAINT match_observations_corners_check CHECK (corners IS NULL OR corners >= 0),
    CONSTRAINT match_observations_possession_check CHECK (
        possession IS NULL OR (possession >= 0 AND possession <= 100)
    ),
    CONSTRAINT match_observations_shots_check CHECK (
        (shots IS NULL OR shots >= 0)
        AND (shots_on_target IS NULL OR shots_on_target >= 0)
        AND (big_chances IS NULL OR big_chances >= 0)
        AND (attacks IS NULL OR attacks >= 0)
        AND (dangerous_attacks IS NULL OR dangerous_attacks >= 0)
        AND (passes IS NULL OR passes >= 0)
        AND (yellow_cards IS NULL OR yellow_cards >= 0)
        AND (red_cards IS NULL OR red_cards >= 0)
    ),
    CONSTRAINT match_observations_xg_check CHECK (xg IS NULL OR xg >= 0)
);

-- One row per team per minute is the series; a second capture inside the same
-- minute is a duplicate observation, not new information.
CREATE UNIQUE INDEX match_observations_minute_idx
    ON match_observations (event_id, provider, team_id, minute)
    WHERE minute IS NOT NULL;

CREATE INDEX match_observations_event_idx
    ON match_observations (event_id, captured_at DESC);
CREATE INDEX match_observations_provider_idx
    ON match_observations (provider, captured_at DESC);
CREATE INDEX match_observations_captured_idx
    ON match_observations (captured_at DESC);

COMMENT ON TABLE match_observations IS
    'Append-only, per-minute attacking statistics as published during the match. Missing fields stay NULL and are named in missing_fields.';
