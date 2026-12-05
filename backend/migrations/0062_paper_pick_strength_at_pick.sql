-- The strength read at the moment of the pick.
--
-- A star on the board is only useful for learning if the signal it showed is
-- frozen with the decision. These columns record the 1xBet 1X2 prices and the
-- two strength reads (last-five corner form and market favourite) exactly as
-- they stood when the pick was recorded. A later price move or a new form run
-- cannot rewrite them.
ALTER TABLE paper_picks
    ADD COLUMN home_odds_at_pick numeric(8, 3),
    ADD COLUMN draw_odds_at_pick numeric(8, 3),
    ADD COLUMN away_odds_at_pick numeric(8, 3),
    ADD COLUMN market_favourite text,
    ADD COLUMN form_stronger text;

ALTER TABLE paper_picks
    ADD CONSTRAINT paper_picks_market_favourite_check CHECK (
        market_favourite IS NULL OR market_favourite IN ('home', 'away')
    ),
    ADD CONSTRAINT paper_picks_form_stronger_check CHECK (
        form_stronger IS NULL OR form_stronger IN ('home', 'away')
    );

COMMENT ON COLUMN paper_picks.market_favourite IS
    'Shorter 1xBet home/away win price at the moment of the pick.';
COMMENT ON COLUMN paper_picks.form_stronger IS
    'Higher last-five corners-won average at the moment of the pick.';
