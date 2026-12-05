-- Provider settlements store an array of source payloads, one per provider that
-- verified the match; a manual final stores a single object. 0056 read only the
-- object shape, so every provider row reported an empty provider and the
-- fitting view came out empty. Read both shapes here.
CREATE OR REPLACE VIEW paper_pick_training_verified AS
SELECT p.*, a.id AS audit_id, a.evidence AS verification_evidence,
       CASE
           WHEN jsonb_typeof(a.evidence) = 'array'
               THEN COALESCE(a.evidence -> 0 ->> 'provider', '')
           ELSE COALESCE(a.evidence ->> 'provider', '')
       END AS evidence_provider,
       CASE
           WHEN jsonb_typeof(a.evidence) = 'array'
               THEN COALESCE(a.evidence -> 0 ->> 'request_key', '')
           ELSE COALESCE(a.evidence ->> 'source', '')
       END AS evidence_source,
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

CREATE OR REPLACE VIEW paper_pick_model_training AS
SELECT *
FROM paper_pick_training_verified
WHERE is_model_row
  AND evidence_provider NOT IN ('', 'manual');
