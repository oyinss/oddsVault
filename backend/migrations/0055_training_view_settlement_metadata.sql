-- The training view proves the frozen decision was not edited. Settlement
-- reason and detail change legitimately when a pending pick becomes needs_data
-- and later settles, so they are settlement metadata, not decision context.
-- New audits still capture every column; the key intersection keeps older audit
-- snapshots comparable.
DROP VIEW IF EXISTS paper_pick_training_verified;
CREATE VIEW paper_pick_training_verified AS
SELECT p.*, a.id AS audit_id, a.evidence AS verification_evidence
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
