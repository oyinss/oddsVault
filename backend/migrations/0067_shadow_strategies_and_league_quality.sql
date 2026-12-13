-- Shadow strategies and league data quality, kept strictly separate from
-- the journal: shadow picks never touch paper_picks/paper_slips, so the
-- frozen pace-model record stays untouched while V2/V3 are tested.

CREATE TABLE shadow_picks (
    id               BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    event_id         BIGINT NOT NULL,
    strategy         TEXT NOT NULL,
    side             TEXT NOT NULL,
    line             NUMERIC(5,2) NOT NULL,
    odds             NUMERIC(6,3) NOT NULL,
    form_sample      INTEGER NOT NULL DEFAULT 0,
    data_cutoff_at   TIMESTAMPTZ NOT NULL,
    status           TEXT NOT NULL DEFAULT 'pending',
    final_total      INTEGER,
    settled_at       TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (event_id, strategy, side, line)
);

CREATE INDEX shadow_picks_strategy_status_idx
    ON shadow_picks (strategy, status);

-- Versioned league data-quality profiles. A profile reflects only data
-- available at computed_at; coverage and performance stay separate fields
-- so a well-covered league is never mistaken for a profitable one.
CREATE TABLE league_quality_profiles (
    id                        BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    competition_id            BIGINT NOT NULL,
    computed_at               TIMESTAMPTZ NOT NULL DEFAULT now(),
    fixtures_total            INTEGER NOT NULL DEFAULT 0,
    verified_fulltime_pct     NUMERIC(5,2) NOT NULL DEFAULT 0,
    period_coverage_pct       NUMERIC(5,2) NOT NULL DEFAULT 0,
    live_observation_pct      NUMERIC(5,2) NOT NULL DEFAULT 0,
    freshness_hours           NUMERIC(8,2) NOT NULL DEFAULT 0,
    provider_agreement_pct    NUMERIC(5,2) NOT NULL DEFAULT 0,
    continuity_pct            NUMERIC(5,2) NOT NULL DEFAULT 0,
    quality_score             NUMERIC(5,2) NOT NULL DEFAULT 0,
    legs_settled              INTEGER NOT NULL DEFAULT 0,
    legs_won                  INTEGER NOT NULL DEFAULT 0,
    legs_lost                 INTEGER NOT NULL DEFAULT 0,
    under_win_pct             NUMERIC(5,2),
    under_roi_pct             NUMERIC(5,2)
);

CREATE INDEX league_quality_competition_idx
    ON league_quality_profiles (competition_id, computed_at DESC);
