-- Evidence and corrections are append-only. The frozen pick context is untouched.
CREATE TABLE paper_pick_settlement_audits (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 paper_pick_id bigint NOT NULL,
 audited_at timestamptz NOT NULL DEFAULT now(),
 verification_status text NOT NULL CHECK (verification_status IN ('verified','unverified','conflict')),
 reason text NOT NULL,
 previous_record jsonb NOT NULL,
 new_status text NOT NULL,
 verified_total integer,
 evidence jsonb NOT NULL
);

-- Fail closed: a settlement alone is not proof. Reconstructed decisions and
-- post-cutoff edits cannot be used as historical model recommendations.
CREATE VIEW paper_pick_training_verified AS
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
 AND p.settlement_rule='verified_regular_time_corners_v1'
 AND p.event_status_at_save='live'
 AND p.recovered_at IS NULL
 AND p.data_cutoff_at<=p.created_at
 AND (original.previous_record - ARRAY['status','final_total','settled_at','settlement_rule'])
     = (to_jsonb(p) - ARRAY['status','final_total','settled_at','settlement_rule']);
