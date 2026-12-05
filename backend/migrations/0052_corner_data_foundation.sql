-- Decision-time data foundation.
--
-- The frozen pick keeps everything that was knowable when the decision was
-- made. Verified period and full-time results live in their own table, so a
-- later feed can never overwrite what the picker saw. The existing pace model
-- and Poisson arithmetic are untouched; they just gain a name and a version.

-- ---------------------------------------------------------------------------
-- 1. Decision-time context on the frozen pick
-- ---------------------------------------------------------------------------
ALTER TABLE paper_picks
    ADD COLUMN match_period text,
    ADD COLUMN first_half_corners_so_far integer,
    ADD COLUMN second_half_corners_so_far integer,
    ADD COLUMN prior_rate numeric(6,2),
    ADD COLUMN prior_method text,
    ADD COLUMN home_form_avg_total numeric(6,2),
    ADD COLUMN away_form_avg_total numeric(6,2),
    ADD COLUMN home_form_sample integer,
    ADD COLUMN away_form_sample integer;

ALTER TABLE paper_picks
    ADD CONSTRAINT paper_picks_match_period_check CHECK (
        match_period IS NULL OR match_period IN (
            'pre_match', 'first_half', 'half_time', 'second_half',
            'full_time', 'extra_time', 'unknown'
        )
    ),
    ADD CONSTRAINT paper_picks_half_corners_check CHECK (
        (first_half_corners_so_far IS NULL OR first_half_corners_so_far >= 0)
        AND (second_half_corners_so_far IS NULL OR second_half_corners_so_far >= 0)
    );

-- Who produced this decision, and with which formula, so a later model can be
-- compared against the baseline without guessing. Existing rows were all the
-- same pace model.
ALTER TABLE paper_picks
    ADD COLUMN model_name text NOT NULL DEFAULT 'corner_pace',
    ADD COLUMN model_version text NOT NULL DEFAULT 'v1',
    ADD COLUMN projection_formula_version text NOT NULL DEFAULT 'posterior_poisson_v1',
    ADD COLUMN feature_schema_version text NOT NULL DEFAULT '1',
    ADD COLUMN strategy_name text NOT NULL DEFAULT 'pace_board',
    ADD COLUMN strategy_version text NOT NULL DEFAULT 'v1';

-- Derived from the frozen values, so they cannot drift or be back-filled with
-- later information.
ALTER TABLE paper_picks
    ADD COLUMN bookmaker_implied_probability numeric(6,4)
        GENERATED ALWAYS AS (round(1 / odds, 4)) STORED,
    ADD COLUMN selected_model_probability numeric(6,4)
        GENERATED ALWAYS AS (round(
            CASE WHEN side = 'over' THEN model_over ELSE model_under END, 4
        )) STORED,
    ADD COLUMN model_minus_implied_probability numeric(6,4)
        GENERATED ALWAYS AS (round(
            (CASE WHEN side = 'over' THEN model_over ELSE model_under END)
            - 1 / odds, 4
        )) STORED,
    ADD COLUMN score_difference_at_pick integer
        GENERATED ALWAYS AS (home_score_at_save - away_score_at_save) STORED,
    ADD COLUMN home_is_leading boolean
        GENERATED ALWAYS AS (home_score_at_save > away_score_at_save) STORED,
    ADD COLUMN away_is_leading boolean
        GENERATED ALWAYS AS (away_score_at_save > home_score_at_save) STORED,
    ADD COLUMN is_draw boolean
        GENERATED ALWAYS AS (home_score_at_save = away_score_at_save) STORED,
    ADD COLUMN total_goals_at_pick integer
        GENERATED ALWAYS AS (home_score_at_save + away_score_at_save) STORED;

CREATE INDEX paper_picks_dataset_idx
    ON paper_picks (competition_id, data_cutoff_at DESC);
CREATE INDEX paper_picks_model_idx
    ON paper_picks (model_name, model_version, status);
CREATE INDEX paper_picks_event_snapshot_idx
    ON paper_picks (event_id, data_cutoff_at DESC);

-- ---------------------------------------------------------------------------
-- 2. Verified post-match outcome, one row per fixture
-- ---------------------------------------------------------------------------
-- Appended by settlement. A period that the provider did not publish stays
-- NULL; it is never derived from the final count alone.
CREATE TABLE fixture_corner_outcomes (
    event_id bigint PRIMARY KEY REFERENCES events(id) ON DELETE CASCADE,
    verification_status text NOT NULL,
    reason_code text,
    halftime_home_score integer,
    halftime_away_score integer,
    full_time_home_score integer,
    full_time_away_score integer,
    first_half_home_corners integer,
    first_half_away_corners integer,
    second_half_home_corners integer,
    second_half_away_corners integer,
    full_time_home_corners integer,
    full_time_away_corners integer,
    first_half_total_corners integer
        GENERATED ALWAYS AS (first_half_home_corners + first_half_away_corners) STORED,
    second_half_total_corners integer
        GENERATED ALWAYS AS (second_half_home_corners + second_half_away_corners) STORED,
    full_time_total_corners integer
        GENERATED ALWAYS AS (full_time_home_corners + full_time_away_corners) STORED,
    first_half_corner_source text,
    second_half_corner_source text,
    source_name text NOT NULL,
    source_url text,
    source_updated_at timestamptz,
    verified_at timestamptz NOT NULL DEFAULT now(),
    note text,
    CONSTRAINT fixture_corner_outcomes_status_check CHECK (
        verification_status IN ('pending', 'verified', 'needs_data', 'conflict')
    ),
    CONSTRAINT fixture_corner_outcomes_scores_check CHECK (
        (halftime_home_score IS NULL OR halftime_home_score >= 0)
        AND (halftime_away_score IS NULL OR halftime_away_score >= 0)
        AND (full_time_home_score IS NULL OR full_time_home_score >= 0)
        AND (full_time_away_score IS NULL OR full_time_away_score >= 0)
    ),
    CONSTRAINT fixture_corner_outcomes_corners_check CHECK (
        (first_half_home_corners IS NULL OR first_half_home_corners >= 0)
        AND (first_half_away_corners IS NULL OR first_half_away_corners >= 0)
        AND (second_half_home_corners IS NULL OR second_half_home_corners >= 0)
        AND (second_half_away_corners IS NULL OR second_half_away_corners >= 0)
        AND (full_time_home_corners IS NULL OR full_time_home_corners >= 0)
        AND (full_time_away_corners IS NULL OR full_time_away_corners >= 0)
    )
);

CREATE INDEX fixture_corner_outcomes_status_idx
    ON fixture_corner_outcomes (verification_status, verified_at DESC);

-- ---------------------------------------------------------------------------
-- 3. Rich settlement semantics on the append-only audit
-- ---------------------------------------------------------------------------
ALTER TABLE paper_pick_settlement_audits
    ADD COLUMN result_code text,
    ADD COLUMN reason_code text,
    ADD COLUMN data_source text,
    ADD COLUMN source_updated_at timestamptz,
    ADD COLUMN rule_version text,
    ADD COLUMN evaluation_version text;

ALTER TABLE paper_pick_settlement_audits
    ADD CONSTRAINT paper_pick_settlement_audits_result_code_check CHECK (
        result_code IS NULL OR result_code IN (
            'hit', 'miss', 'push', 'void', 'pending', 'needs_data', 'not_gradable'
        )
    );

-- Existing audits keep their coarse status but gain the mapped result code and
-- the rule that produced them. Nothing is rewritten as a new decision.
UPDATE paper_pick_settlement_audits
SET result_code = CASE new_status
        WHEN 'won' THEN 'hit'
        WHEN 'lost' THEN 'miss'
        WHEN 'push' THEN 'push'
        WHEN 'void' THEN 'void'
        ELSE 'pending'
    END,
    reason_code = CASE
        WHEN verification_status = 'verified' THEN 'full_time_corners_verified'
        WHEN verification_status = 'conflict' THEN 'provider_conflict'
        ELSE 'no_verified_final'
    END,
    data_source = CASE
        WHEN evidence->>'provider' IS NOT NULL THEN evidence->>'provider'
        WHEN jsonb_typeof(evidence) = 'array' THEN evidence->0->>'provider'
        WHEN evidence->>'source' IS NOT NULL THEN 'manual'
        ELSE NULL
    END,
    rule_version = (
        SELECT p.settlement_rule FROM paper_picks p WHERE p.id = paper_pick_id
    ),
    evaluation_version = '1'
WHERE result_code IS NULL;
