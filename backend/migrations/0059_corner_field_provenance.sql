-- Field-level provenance for the post-match record.
--
-- A fixture can be verified from more than one source: a primary live feed, a
-- secondary match page and a historical results file. The corner pair and the
-- score may come from different places, and half splits may come from a third.
-- These columns name the source that supplied the field actually stored, so a
-- later reader never has to guess. Existing rows keep their source_name until
-- they are re-verified; nothing here rewrites a settled value.
ALTER TABLE fixture_corner_outcomes
    ADD COLUMN full_time_corners_source text,
    ADD COLUMN full_time_score_source text;

COMMENT ON COLUMN fixture_corner_outcomes.full_time_corners_source IS
    'Provider that supplied the stored full-time corner pair.';
COMMENT ON COLUMN fixture_corner_outcomes.full_time_score_source IS
    'Provider that supplied the stored full-time score.';

-- The coverage page counts verified fixtures per source.
CREATE INDEX IF NOT EXISTS fixture_corner_outcomes_source_idx
    ON fixture_corner_outcomes (source_name);
