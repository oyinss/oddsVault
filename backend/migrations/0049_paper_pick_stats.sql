-- The match statistics panel as a person read it when making the pick:
-- possession, xG, shots, dangerous attacks and the rest. Append-only, one row
-- per capture, because the point is to train a model on what was visible at the
-- decision, not on a tidied version of it. The corners/pace/projection columns
-- on paper_picks stay the authoritative frozen context; this adds the signal
-- the panel shows that the feed does not carry.
CREATE TABLE paper_pick_stats (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    paper_pick_id bigint NOT NULL REFERENCES paper_picks(id) ON DELETE CASCADE,
    captured_at   timestamptz NOT NULL DEFAULT now(),
    minute        integer,
    source_name   text NOT NULL,
    source_url    text,
    -- {"possession":{"home":35,"away":65}, ...} with the panel's own labels.
    stats         jsonb NOT NULL,
    note          text,
    CONSTRAINT paper_pick_stats_stats_check CHECK (jsonb_typeof(stats) = 'object'),
    CONSTRAINT paper_pick_stats_minute_check CHECK (minute IS NULL OR (minute >= 0 AND minute <= 130))
);

CREATE INDEX paper_pick_stats_pick_idx ON paper_pick_stats (paper_pick_id, captured_at DESC);
