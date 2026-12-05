-- Complete append-only observations, including successful reads with no offers.
-- This prevents a disappeared line from inheriting a formerly available price.
CREATE TABLE corner_odds_captures (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    import_run_id bigint NOT NULL REFERENCES import_runs(id),
    event_id bigint REFERENCES events(id) ON DELETE SET NULL,
    provider_event_id text NOT NULL,
    bookmaker_slug text NOT NULL REFERENCES bookmakers(slug),
    home_name text NOT NULL,
    away_name text NOT NULL,
    captured_at timestamptz NOT NULL,
    status text NOT NULL CHECK (status IN ('available','unavailable','suspended')),
    unmapped_count integer NOT NULL DEFAULT 0 CHECK (unmapped_count >= 0),
    UNIQUE (bookmaker_slug, provider_event_id, captured_at)
);

CREATE TABLE corner_odds_quotes (
    capture_id bigint NOT NULL REFERENCES corner_odds_captures(id) ON DELETE CASCADE,
    line numeric(6,2) NOT NULL CHECK (line > 0),
    side text NOT NULL CHECK (side IN ('over','under')),
    decimal_odds numeric(8,3),
    status text NOT NULL CHECK (status IN ('available','unavailable','suspended')),
    PRIMARY KEY (capture_id, line, side),
    CHECK ((status = 'available' AND decimal_odds > 1 AND decimal_odds IS NOT NULL)
        OR (status <> 'available' AND decimal_odds IS NULL))
);
