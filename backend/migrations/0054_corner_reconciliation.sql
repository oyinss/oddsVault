-- Corner-pick reconciliation.
--
-- A finished score is not a corner result. This migration separates "the game
-- is over but the corner pair is not verified" from "still waiting for the
-- match", and records why a pick has not settled.

ALTER TABLE paper_picks DROP CONSTRAINT paper_picks_status_check;
ALTER TABLE paper_picks ADD CONSTRAINT paper_picks_status_check CHECK (
    status IN ('pending', 'needs_data', 'won', 'lost', 'push', 'void')
);

ALTER TABLE paper_picks
    ADD COLUMN settlement_reason_code text,
    ADD COLUMN settlement_detail text;

ALTER TABLE paper_picks
    ADD CONSTRAINT paper_picks_settled_needs_data_check CHECK (
        status <> 'needs_data' OR settlement_reason_code IS NOT NULL
    );

ALTER TABLE paper_pick_settlement_audits
    ADD COLUMN verification_method text,
    ADD COLUMN entered_by text;

CREATE INDEX paper_picks_settlement_status_idx
    ON paper_picks (status, event_id);

-- One row per fixture that still has an unresolved corner pick.
CREATE TABLE corner_reconciliation_state (
    event_id            bigint PRIMARY KEY REFERENCES events(id) ON DELETE CASCADE,
    attempts            integer NOT NULL DEFAULT 0,
    last_attempt_at     timestamptz,
    next_attempt_at     timestamptz,
    last_reason_code    text,
    last_detail         text,
    last_data_source    text,
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT corner_reconciliation_attempts_check CHECK (attempts >= 0)
);

CREATE INDEX corner_reconciliation_due_idx
    ON corner_reconciliation_state (next_attempt_at)
    WHERE next_attempt_at IS NOT NULL;

-- The alias table already exists and is provider-aware; add the audit reason
-- the new flow records for each explicit spelling.
ALTER TABLE team_aliases ADD COLUMN reason text;

INSERT INTO team_aliases (team_id, provider, alias, alias_key, reason)
SELECT id, 'fotmob', 'Erzurumspor FK', 'erzurumspor',
       'FotMob drops the BB prefix used by the canonical team name'
FROM teams
WHERE name = 'BB Erzurumspor'
ON CONFLICT (alias_key, provider) DO UPDATE SET reason = EXCLUDED.reason;
