-- EXPLAIN ANALYZE on the first real capture showed a scan of every bookmaker
-- capture followed by an event filter and sort. Keep the latest-per-event board
-- lookup bounded as append-only history grows.
CREATE INDEX corner_odds_captures_event_latest_idx
    ON corner_odds_captures (event_id, bookmaker_slug, captured_at DESC, id DESC);
