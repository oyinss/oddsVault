-- Training evidence has two classes: a provider payload we can re-read later,
-- and a manual pair a person typed from a named source. A model should be
-- fitted on the first class, and a row saved without a projection has an
-- outcome but no features. Both facts belong on the eligibility view, so a
-- fitting query can state which set it used instead of filtering by convention.
CREATE OR REPLACE VIEW paper_pick_training_verified AS
SELECT p.*, a.id AS audit_id, a.evidence AS verification_evidence,
       COALESCE(a.evidence->>'provider', '') AS evidence_provider,
       COALESCE(a.evidence->>'source', '') AS evidence_source,
       (
           p.minute IS NOT NULL
           AND p.projected_total IS NOT NULL
           AND p.selected_model_probability IS NOT NULL
       ) AS is_model_row
FROM paper_picks p
JOIN LATERAL (
    SELECT * FROM paper_pick_settlement_audits
    WHERE paper_pick_id = p.id ORDER BY id DESC LIMIT 1
) a ON true
JOIN LATERAL (
    SELECT previous_record FROM paper_pick_settlement_audits
    WHERE paper_pick_id = p.id ORDER BY id LIMIT 1
) original ON true
WHERE a.verification_status = 'verified'
  AND p.status IN ('won', 'lost', 'push')
  AND p.final_total = a.verified_total AND p.status = a.new_status
  AND p.settlement_rule IN ('verified_regular_time_corners_v1', 'manual_verified_corners_v1')
  AND p.event_status_at_save = 'live'
  AND p.recovered_at IS NULL
  AND p.data_cutoff_at <= p.created_at
  AND (
      SELECT jsonb_object_agg(key, to_jsonb(p) -> key)
      FROM jsonb_object_keys(
          original.previous_record
          - ARRAY['status', 'final_total', 'settled_at', 'settlement_rule',
                  'settlement_reason_code', 'settlement_detail']
      ) AS key
  ) = (
      original.previous_record
      - ARRAY['status', 'final_total', 'settled_at', 'settlement_rule',
              'settlement_reason_code', 'settlement_detail']
  );

-- The fitting set: provider-verified outcome and a decision snapshot the model
-- could actually have produced. One row per pick; picks that share an event
-- stay in the set and should be weighted or deduped by the caller.
CREATE VIEW paper_pick_model_training AS
SELECT *
FROM paper_pick_training_verified
WHERE is_model_row
  AND evidence_provider NOT IN ('', 'manual');

COMMENT ON VIEW paper_pick_model_training IS
    'Provider-verified picks with a decision snapshot, for model fitting. Manual finals and featureless rows are excluded.';
