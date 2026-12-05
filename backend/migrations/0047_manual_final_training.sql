-- Manual finals are a person checking a named source (AiScore and similar) for
-- a match no reachable provider covers. They carry the same append-only audit
-- evidence as a provider final, and the source is recorded in that evidence.
-- Keep the rule distinct so the provenance is never lost, but allow the label
-- into the training view: the row still has to survive every identity and
-- provenance check below.
CREATE OR REPLACE VIEW paper_pick_training_verified AS
SELECT p.*, a.id AS audit_id, a.evidence AS verification_evidence
FROM paper_picks p
JOIN LATERAL (
 SELECT * FROM paper_pick_settlement_audits
 WHERE paper_pick_id=p.id ORDER BY id DESC LIMIT 1
) a ON true
JOIN LATERAL (
 SELECT previous_record FROM paper_pick_settlement_audits
 WHERE paper_pick_id=p.id ORDER BY id LIMIT 1
) original ON true
WHERE a.verification_status='verified'
 AND p.status IN ('won','lost','push')
 AND p.final_total=a.verified_total AND p.status=a.new_status
 AND p.settlement_rule IN ('verified_regular_time_corners_v1','manual_verified_corners_v1')
 AND p.event_status_at_save='live'
 AND p.recovered_at IS NULL
 AND p.data_cutoff_at<=p.created_at
 AND (original.previous_record - ARRAY['status','final_total','settled_at','settlement_rule'])
     = (to_jsonb(p) - ARRAY['status','final_total','settled_at','settlement_rule']);
