-- The 1xBet live feed carries the match-result prices next to the corner
-- statistics. They are the market's own strength read: the side with the
-- shorter win price is the favourite, which helps when a team has no last-five
-- corner history to compare. Stored on the live state so the board can show
-- them without a second request.
ALTER TABLE event_live_states
    ADD COLUMN home_odds numeric(8, 3),
    ADD COLUMN draw_odds numeric(8, 3),
    ADD COLUMN away_odds numeric(8, 3);

COMMENT ON COLUMN event_live_states.home_odds IS
    '1xBet live home-win price, captured with the live state.';
COMMENT ON COLUMN event_live_states.draw_odds IS
    '1xBet live draw price, captured with the live state.';
COMMENT ON COLUMN event_live_states.away_odds IS
    '1xBet live away-win price, captured with the live state.';
