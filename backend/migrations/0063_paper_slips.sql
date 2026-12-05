-- A recorded accumulator: two or more corner lines from different live
-- fixtures, combined into one slip at the prices frozen at the decision.
-- This is separate from paper_picks on purpose: a slip is one bet, and its
-- result must not double-count the single-pick won/lost tally.
CREATE TABLE paper_slips (
    id                      bigint PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    created_at              timestamptz NOT NULL DEFAULT now(),
    data_cutoff_at          timestamptz NOT NULL,
    leg_count               smallint NOT NULL CHECK (leg_count >= 2 AND leg_count <= 5),
    combined_odds           numeric(18, 4) NOT NULL CHECK (combined_odds > 1),
    status                  text NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'needs_data', 'won', 'lost', 'push', 'void')),
    settled_at              timestamptz,
    settlement_rule         text,
    settlement_reason_code  text,
    settlement_detail       text,
    source                  text NOT NULL DEFAULT 'board',
    note                    text
);

CREATE INDEX paper_slips_created_idx ON paper_slips (created_at DESC);
CREATE INDEX paper_slips_status_idx ON paper_slips (status, created_at DESC);

-- One selection per leg. The odds, model probability and observed count are
-- frozen here, so a later price move or a back-filled result cannot change
-- what the person actually saw when they recorded the slip.
CREATE TABLE paper_slip_legs (
    id                          bigint PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    slip_id                     bigint NOT NULL REFERENCES paper_slips(id) ON DELETE CASCADE,
    leg_number                  smallint NOT NULL CHECK (leg_number >= 1),
    event_id                    bigint REFERENCES events(id) ON DELETE SET NULL,
    competition_id              bigint NOT NULL REFERENCES competitions(id),
    home_team_id                bigint NOT NULL REFERENCES teams(id),
    away_team_id                bigint NOT NULL REFERENCES teams(id),
    side                        text NOT NULL CHECK (side IN ('over', 'under')),
    line                        numeric(5, 2) NOT NULL CHECK (line > 0 AND line <= 40),
    odds                        numeric(6, 3) NOT NULL CHECK (odds > 1 AND odds <= 1000),
    provider_slug               text NOT NULL DEFAULT '1xbet' REFERENCES bookmakers(slug),
    price_captured_at           timestamptz,
    minute                      integer,
    total_corners               integer,
    projected_total             numeric(6, 2),
    model_over                  numeric(5, 4),
    model_under                 numeric(5, 4),
    selected_model_probability  numeric(5, 4) GENERATED ALWAYS AS (
        CASE WHEN side = 'over' THEN model_over ELSE model_under END
    ) STORED,
    -- Sample behind the prior that produced the probability. A neutral prior
    -- has no form sample, and that stays visible instead of being shown as 0
    -- games of evidence.
    form_sample                 integer NOT NULL DEFAULT 0,
    prior_source                text NOT NULL DEFAULT 'neutral',
    status                      text NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'needs_data', 'won', 'lost', 'push', 'void')),
    final_total                 integer,
    settled_at                  timestamptz,
    settlement_rule             text,
    settlement_reason_code      text,
    settlement_detail           text,
    UNIQUE (slip_id, leg_number),
    UNIQUE (slip_id, event_id)
);

CREATE INDEX paper_slip_legs_event_idx ON paper_slip_legs (event_id);

-- Append-only audit for every leg and slip transition. The evidence is the
-- verified fixture corner outcome plus its provenance, never a live count.
CREATE TABLE paper_slip_audits (
    id                  bigint PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    scope               text NOT NULL CHECK (scope IN ('leg', 'slip')),
    entity_id           bigint NOT NULL,
    slip_id             bigint NOT NULL REFERENCES paper_slips(id) ON DELETE CASCADE,
    verification_status text NOT NULL,
    reason              text,
    previous_record     jsonb,
    new_status          text NOT NULL,
    verified_total      integer,
    evidence            jsonb,
    result_code         text,
    reason_code         text,
    rule_version        text NOT NULL,
    entered_at          timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX paper_slip_audits_slip_idx ON paper_slip_audits (slip_id, id);
