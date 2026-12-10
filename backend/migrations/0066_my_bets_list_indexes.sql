-- Speed up the My Bets list endpoints. The paper-picks list resolves each
-- pick's latest settlement audit and latest stats through LATERAL subqueries
-- ordered by id/captured_at; without indexes those scans dominate the ~1s
-- list response. Also covers the journal legs' newest-first listing.

CREATE INDEX paper_pick_settlement_audits_pick_id_idx
    ON paper_pick_settlement_audits (paper_pick_id, id DESC);

CREATE INDEX paper_picks_created_idx ON paper_picks (created_at DESC, id DESC);

CREATE INDEX personal_bet_legs_bet_idx ON personal_bet_legs (personal_bet_id, leg_number);
