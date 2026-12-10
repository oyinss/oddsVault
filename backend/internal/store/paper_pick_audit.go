package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/oyins/oddsvault/backend/internal/cornermodel"
	"github.com/oyins/oddsvault/backend/internal/normalize"
	"github.com/oyins/oddsvault/backend/internal/providers"
	"github.com/oyins/oddsvault/backend/internal/providers/espn"
	"github.com/oyins/oddsvault/backend/internal/providers/fotmob"
	"github.com/oyins/oddsvault/backend/internal/providers/scangoal"
)

type paperAuditEvidence struct {
	Provider      string                 `json:"provider"`
	RequestKey    string                 `json:"request_key"`
	PayloadSHA256 string                 `json:"payload_sha256"`
	CapturedAt    time.Time              `json:"captured_at"`
	Payload       json.RawMessage        `json:"payload"`
	Final         providers.FinalCorners `json:"final"`
}

func finalMatches(f providers.FinalCorners, id, home, away, competition string, kickoff time.Time) bool {
	if f.ID != id || kickoff.IsZero() {
		return false
	}
	delta := f.Kickoff.Sub(kickoff)
	if delta < -15*time.Minute || delta > 15*time.Minute {
		return false
	}
	// Use the same club-key normalisation the importer links with, so "Pattani
	// FC" and "Pattani" are the same side while the provider id and kickoff
	// still have to agree. The women's marker is normalised too, because
	// providers write "(W)" where our rows say "(Women)".
	finalHome := normalize.FixtureKey(f.Home)
	finalAway := normalize.FixtureKey(f.Away)
	pickHome := normalize.FixtureKey(home)
	pickAway := normalize.FixtureKey(away)

	// A women's pick must not be settled by the men's fixture with the same club
	// name. When the provider names its league, the two must agree on gender.
	pickWomen := strings.Contains(strings.ToLower(competition), "women")
	if f.Competition != "" {
		providerWomen := strings.Contains(strings.ToLower(f.Competition), "women")
		if providerWomen != pickWomen {
			return false
		}
		if pickWomen {
			// FotMob's final payload drops the (W) marker from the team name, so
			// compare the club names after removing it from both sides.
			pickHome = strings.TrimSuffix(pickHome, " w")
			pickAway = strings.TrimSuffix(pickAway, " w")
			finalHome = strings.TrimSuffix(finalHome, " w")
			finalAway = strings.TrimSuffix(finalAway, " w")
		}
	}

	return finalHome != "" && finalAway != "" &&
		finalHome == pickHome && finalAway == pickAway
}

func paperOutcome(side string, line float64, total int) string {
	if float64(total) == line {
		return "push"
	}
	if (side == "over" && float64(total) > line) || (side == "under" && float64(total) < line) {
		return "won"
	}
	return "lost"
}

// decodeFinal picks the provider-specific decoder for one cached payload.
func decodeFinal(provider string, body []byte) (providers.FinalCorners, error) {
	switch provider {
	case "fotmob":
		return fotmob.DecodeFinalCorners(body)
	case "espn":
		return espn.DecodeFinalCorners(body)
	case "scangoal":
		return scangoal.DecodeFinalCorners(body)
	case "football-data", "open-matchday":
		// Both publish the same normalized evidence payload: the source's own
		// strings, the URL it came from and the period pairs it printed.
		return providers.DecodeCornerEvidence(body)
	default:
		return providers.FinalCorners{}, fmt.Errorf("unsupported provider %q", provider)
	}
}

// outcomeFromFinal turns one verified provider payload into the fixture record.
// The period resolver refuses contradictory halves instead of repairing them.
func outcomeFromFinal(eventID int64, provider, key string, capturedAt time.Time, f providers.FinalCorners) FixtureCornerOutcome {
	out := FixtureCornerOutcome{
		EventID:            eventID,
		SourceName:         provider,
		SourceUpdatedAt:    &capturedAt,
		VerifiedAt:         time.Now().UTC(),
		HalftimeHomeScore:  f.HalftimeHomeScore,
		HalftimeAwayScore:  f.HalftimeAwayScore,
		FullTimeHomeScore:  f.FullTimeHomeScore,
		FullTimeAwayScore:  f.FullTimeAwayScore,
		FullTimeHome:       ptrInt(f.HomeCorners),
		FullTimeAway:       ptrInt(f.AwayCorners),
		VerificationStatus: cornermodel.PeriodVerified,
	}
	var first, second *cornermodel.Pair
	if f.FirstHalf != nil {
		pair := cornermodel.Pair{Home: f.FirstHalf.Home, Away: f.FirstHalf.Away}
		first = &pair
	}
	if f.SecondHalf != nil {
		pair := cornermodel.Pair{Home: f.SecondHalf.Home, Away: f.SecondHalf.Away}
		second = &pair
	}
	resolved := cornermodel.ResolvePeriods(
		cornermodel.Pair{Home: f.HomeCorners, Away: f.AwayCorners}, first, second)
	reason := resolved.Reason
	out.ReasonCode = &reason
	if resolved.Status == cornermodel.PeriodConflict {
		out.VerificationStatus = cornermodel.PeriodConflict
		out.Note = ptrString("provider period corners do not add up; halves dropped")
		return out
	}
	sourceName := provider
	out.FullTimeCornersSource = &sourceName
	if f.FullTimeHomeScore != nil && f.FullTimeAwayScore != nil {
		out.FullTimeScoreSource = &sourceName
	}
	if resolved.First != nil {
		out.FirstHalfHome = ptrInt(resolved.First.Home)
		out.FirstHalfAway = ptrInt(resolved.First.Away)
		firstSource := sourceName
		if resolved.FirstSource == cornermodel.SourceDerived {
			firstSource = "derived:" + sourceName
		}
		out.FirstHalfSource = ptrString(firstSource)
	}
	if resolved.Second != nil {
		out.SecondHalfHome = ptrInt(resolved.Second.Home)
		out.SecondHalfAway = ptrInt(resolved.Second.Away)
		secondSource := sourceName
		if resolved.SecondSource == cornermodel.SourceDerived {
			secondSource = "derived:" + sourceName
		}
		out.SecondHalfSource = ptrString(secondSource)
	}
	if key != "" {
		out.Note = &key
	}
	return out
}

// AuditPaperPicks rechecks every record against terminal responses. Cached live
// observations and elapsed time are never evidence of a final result.
// sourceDiagnostic records why one provider payload did or did not produce
// verified evidence. It feeds the specific reason code on the pick.
type sourceDiagnostic struct {
	provider string
	code     string
	detail   string
}

// classifyDecodeError turns a decoder refusal into a settlement reason.
func classifyDecodeError(err error) string {
	message := strings.ToLower(err.Error())
	switch {
	case strings.Contains(message, "corner pair"), strings.Contains(message, "corner totals"):
		return "final_corner_data_missing"
	case strings.Contains(message, "regular-time final"), strings.Contains(message, "not a confirmed"):
		return "provider_payload_not_terminal"
	default:
		return "provider_payload_invalid"
	}
}

type aliasQuerier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

// loadTeamAliases builds the explicit provider spelling lookup. A missing alias
// never falls back to a fuzzy name.
func loadTeamAliases(ctx context.Context, q aliasQuerier) (map[string]int64, error) {
	rows, err := q.Query(ctx, `SELECT provider, alias_key, team_id FROM team_aliases`)
	if err != nil {
		return nil, fmt.Errorf("team aliases: %w", err)
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var provider, key string
		var teamID int64
		if err := rows.Scan(&provider, &key, &teamID); err != nil {
			return nil, err
		}
		out[provider+"|"+key] = teamID
	}
	return out, rows.Err()
}

// finalMatchesWithAlias is the strict identity check plus explicit aliases.
// The name and kickoff check runs first; only an exact linked provider id plus
// a provider-specific alias for both sides can rescue it.
func finalMatchesWithAlias(f providers.FinalCorners, id, home, away, competition string, kickoff, fixtureDate time.Time, provider string, homeTeamID, awayTeamID int64, aliases map[string]int64) (bool, string) {
	if finalMatches(f, id, home, away, competition, kickoff) {
		return true, ""
	}
	if f.ID != id {
		return false, fmt.Sprintf("provider fixture %q did not match linked id %q", f.ID, id)
	}
	if f.DateOnly {
		// A historical results file carries a calendar date, not a clock. The
		// event's own start_date is that date; converting the kickoff to UTC
		// would shift a midnight fixture to the previous day in a non-UTC
		// database timezone. The linked provider id still has to match.
		reference := fixtureDate
		if reference.IsZero() {
			reference = kickoff
		}
		if f.Kickoff.Format("2006-01-02") != reference.Format("2006-01-02") {
			return false, "provider match date does not match the fixture date"
		}
	} else {
		delta := f.Kickoff.Sub(kickoff)
		if delta < -15*time.Minute || delta > 15*time.Minute {
			return false, "provider kickoff is outside 15 minutes of the fixture"
		}
	}
	if sideMatches(f.Home, home, homeTeamID, provider, aliases) &&
		sideMatches(f.Away, away, awayTeamID, provider, aliases) {
		return true, ""
	}
	return false, fmt.Sprintf("provider team %q did not match canonical %q, or %q did not match %q", f.Home, home, f.Away, away)
}

// sideMatches resolves one provider spelling: the normal key first, then an
// explicit alias row for that provider. A side that already matches by name
// needs no alias, so only the renamed side has to be aliased.
func sideMatches(providerName, canonical string, teamID int64, provider string, aliases map[string]int64) bool {
	if normalize.FixtureKey(providerName) == normalize.FixtureKey(canonical) {
		return true
	}
	key := normalize.FixtureKey(providerName)
	// An explicit alias row decides on its own: when one provider spelling is
	// recorded for a different team, the partial rule below must not resurrect
	// it for this team.
	if id, ok := aliases[provider+"|"+key]; ok {
		return id == teamID
	}
	if id, ok := aliases["|"+key]; ok {
		return id == teamID
	}
	// The caller has already required the exact linked provider id and a
	// matching kickoff for this fixture, with both sides checked. A provider
	// spelling that is the canonical name minus a legal-form prefix or
	// suffix ("Toluca" for "Deportivo Toluca", "Emmen" for "SC Emmen"), or
	// whose tokens all appear in the canonical name ("Liga de Quito" for
	// "Liga Deportiva Universitaria de Quito"), is the same side under the
	// importer's partial-matching rule. An abbreviation contraction such as
	// "Sporting CP" still needs an explicit alias row above.
	return partialTeamMatch(normalize.FixtureKey(canonical), key)
}

// partialTeamMatch reports whether two fixture keys can be the same side by
// the partial-name rule: one whole key as a token prefix or suffix of the
// other, or every token of the shorter key present in the longer one. The
// women's marker must agree, so a men's key never matches a women's fixture.
// Both keys must be non-empty fixture keys.
func partialTeamMatch(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if strings.HasSuffix(a, " w") != strings.HasSuffix(b, " w") {
		return false
	}
	if a == b {
		return true
	}
	if strings.HasPrefix(a, b+" ") || strings.HasPrefix(b, a+" ") ||
		strings.HasSuffix(a, " "+b) || strings.HasSuffix(b, " "+a) {
		return true
	}
	small, large := a, b
	if len(strings.Fields(a)) > len(strings.Fields(b)) {
		small, large = b, a
	}
	smallFields := strings.Fields(small)
	if len(smallFields) < 2 {
		return false
	}
	largeSet := make(map[string]bool, len(strings.Fields(large)))
	for _, token := range strings.Fields(large) {
		largeSet[token] = true
	}
	for _, token := range smallFields {
		if !largeSet[token] {
			return false
		}
	}
	return true
}

// failureReason picks the most specific reason for an unfinished settlement.
func failureReason(diagnostics []sourceDiagnostic, finished bool) (string, string) {
	if !finished {
		return "final_score_pending", "The event is not finished yet."
	}
	priority := []string{
		"final_corner_data_missing",
		"team_identity_mismatch",
		"provider_payload_not_terminal",
		"provider_payload_invalid",
	}
	for _, code := range priority {
		for _, diagnostic := range diagnostics {
			if diagnostic.code == code {
				return code, diagnostic.detail
			}
		}
	}
	if len(diagnostics) == 0 {
		return "provider_payload_missing", "No terminal provider payload is cached for this fixture."
	}
	return "final_corner_data_missing", diagnostics[0].detail
}

func auditReasonText(code, detail string) string {
	switch code {
	case "final_corner_data_missing":
		return "A verified full-time response was available but carried no corner statistics."
	case "team_identity_mismatch":
		if detail != "" {
			return detail
		}
		return "The provider team names did not match the fixture."
	case "provider_payload_missing":
		return "No verified final corner data is available from a matched provider. Secondary-source lookup or a sourced manual final is required."
	case "provider_payload_not_terminal":
		return "The cached provider payload is not a confirmed full-time response."
	case "provider_payload_invalid":
		return "The cached provider payload could not be decoded."
	case "provider_corner_conflict":
		return "Verified providers disagree on the final corner pair."
	case "final_score_pending":
		return "The event is not finished yet."
	case "unsupported_quarter_line":
		return "Quarter-line settlement is unsupported."
	case "void_bookmaker_evidence":
		return "Void outcome requires bookmaker evidence."
	default:
		if detail != "" {
			return detail
		}
		return code
	}
}

// AuditPaperPicks rechecks every record against terminal responses. Cached live
// observations and elapsed time are never evidence of a final result.
//
// A finished fixture with no verified corner pair is marked needs_data with a
// specific reason instead of waiting silently as pending.
func (im *Importer) AuditPaperPicks(ctx context.Context) (int64, error) {
	tx, err := im.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(761046)`); err != nil {
		return 0, err
	}
	aliases, err := loadTeamAliases(ctx, tx)
	if err != nil {
		return 0, err
	}
	rows, err := tx.Query(ctx, `SELECT p.id,p.event_id,e.status,h.id,h.name,a.id,a.name,COALESCE(cn.name,''),COALESCE(e.start_time,e.start_date::timestamptz),COALESCE(e.start_date,'0001-01-01'::date),p.side,p.line::float8,p.status,p.final_total,p.settlement_rule,p.settlement_reason_code,to_jsonb(p),
 EXISTS(SELECT 1 FROM paper_pick_settlement_audits s WHERE s.id=(SELECT max(id) FROM paper_pick_settlement_audits WHERE paper_pick_id=p.id) AND s.verification_status='verified')
 FROM paper_picks p JOIN teams h ON h.id=p.home_team_id JOIN teams a ON a.id=p.away_team_id LEFT JOIN competitions cn ON cn.id=p.competition_id LEFT JOIN events e ON e.id=p.event_id ORDER BY p.id FOR UPDATE OF p`)
	if err != nil {
		return 0, err
	}
	type pick struct {
		id                      int64
		eventID                 *int64
		eventStatus             *string
		homeTeamID, awayTeamID  int64
		home, away, competition string
		side, status            string
		kickoff                 *time.Time
		fixtureDate             time.Time
		line                    float64
		total                   *int
		rule                    *string
		reason                  *string
		previous                []byte
		verifiedAudit           bool
	}
	picks := []pick{}
	for rows.Next() {
		var p pick
		if err = rows.Scan(&p.id, &p.eventID, &p.eventStatus, &p.homeTeamID, &p.home, &p.awayTeamID, &p.away, &p.competition, &p.kickoff, &p.fixtureDate, &p.side, &p.line, &p.status, &p.total, &p.rule, &p.reason, &p.previous, &p.verifiedAudit); err != nil {
			rows.Close()
			return 0, err
		}
		picks = append(picks, p)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return 0, err
	}
	var changed int64
	seenEvents := map[int64]bool{}
	for _, p := range picks {
		// A finished result backed by verified evidence is terminal. Re-reading
		// it without fresh contradicting evidence would let a cached or lagging
		// feed quietly erase a verified final, manual or provider.
		if p.status != "pending" && p.status != "needs_data" && p.verifiedAudit {
			continue
		}
		eventStatus := ""
		if p.eventStatus != nil {
			eventStatus = *p.eventStatus
		}
		finished := eventStatus == "finished"
		// A fixture whose status feed never finalised is still over once its
		// kickoff is more than three hours old; that is enough to stop calling
		// it pending, but it is not evidence of a corner result.
		if !finished && eventStatus == "unknown" && p.kickoff != nil && time.Since(*p.kickoff) > 3*time.Hour {
			finished = true
		}

		evidence := []paperAuditEvidence{}
		diagnostics := []sourceDiagnostic{}
		// Only exact linked provider IDs; do not infer identity from a similar name.
		sources, err := tx.Query(ctx, `SELECT ep.provider,ep.provider_event_id,c.request_key,c.body,c.fetched_at FROM event_provider_ids ep JOIN provider_request_cache c ON c.provider=ep.provider AND ((ep.provider IN ('fotmob','scangoal','football-data','open-matchday') AND c.request_key='match/'||ep.provider_event_id) OR (ep.provider='espn' AND c.request_key LIKE '%/summary/'||ep.provider_event_id)) WHERE ep.event_id=$1 ORDER BY (ep.provider='fotmob') DESC, (ep.provider='scangoal') DESC`, p.eventID)
		if err != nil {
			return changed, err
		}
		for sources.Next() {
			var provider, id, key string
			var body []byte
			var at time.Time
			if err = sources.Scan(&provider, &id, &key, &body, &at); err != nil {
				sources.Close()
				return changed, err
			}
			f, decodeErr := decodeFinal(provider, body)
			if decodeErr != nil {
				if strings.Contains(strings.ToLower(decodeErr.Error()), "unsupported provider") {
					continue
				}
				diagnostics = append(diagnostics, sourceDiagnostic{provider: provider, code: classifyDecodeError(decodeErr), detail: decodeErr.Error()})
				continue
			}
			if p.kickoff == nil {
				diagnostics = append(diagnostics, sourceDiagnostic{provider: provider, code: "fixture_identity_unresolved", detail: "The fixture has no kickoff to check against."})
				continue
			}
			ok, detail := finalMatchesWithAlias(f, id, p.home, p.away, p.competition, *p.kickoff, p.fixtureDate, provider, p.homeTeamID, p.awayTeamID, aliases)
			if !ok {
				diagnostics = append(diagnostics, sourceDiagnostic{provider: provider, code: "team_identity_mismatch", detail: detail})
				continue
			}
			sum := sha256.Sum256(body)
			evidence = append(evidence, paperAuditEvidence{Provider: provider, RequestKey: key, PayloadSHA256: hex.EncodeToString(sum[:]), CapturedAt: at, Payload: auditPayload(body), Final: f})
		}
		err = sources.Err()
		sources.Close()
		if err != nil {
			return changed, err
		}

		verification := "unverified"
		status := "pending"
		rule := "awaiting_verified_final"
		resultCode := "pending"
		reasonCode, detail := failureReason(diagnostics, finished)
		var total *int
		var dataSource *string
		var sourceUpdatedAt *time.Time

		if len(evidence) > 0 {
			dataSource = &evidence[0].Provider
			sourceUpdatedAt = &evidence[0].CapturedAt
			n := evidence[0].Final.HomeCorners + evidence[0].Final.AwayCorners
			total = &n
			verification = "verified"
			status = paperOutcome(p.side, p.line, n)
			rule = "verified_regular_time_corners_v1"
			resultCode = map[string]string{"won": "hit", "lost": "miss", "push": "push"}[status]
			reasonCode = "full_time_corners_verified"
			detail = "Explicit full-time response; identity, kickoff and corner pair checked."
			for _, e := range evidence[1:] {
				if e.Final.HomeCorners != evidence[0].Final.HomeCorners || e.Final.AwayCorners != evidence[0].Final.AwayCorners {
					verification = "conflict"
					reasonCode = "provider_corner_conflict"
					detail = "Verified providers disagree on the final corner pair."
					total = nil
					break
				}
			}
			if total == nil {
				status = "pending"
				resultCode = "pending"
				rule = "awaiting_verified_final"
				if finished {
					status = "needs_data"
					resultCode = "needs_data"
					rule = "awaiting_final_corner_data"
				}
			}
		} else if finished {
			status = "needs_data"
			resultCode = "needs_data"
			rule = "awaiting_final_corner_data"
		}

		if math.Mod(p.line*2, 1) != 0 {
			verification, status, rule, total = "unverified", "pending", "awaiting_verified_final", nil
			resultCode = "pending"
			reasonCode = "unsupported_quarter_line"
			detail = "Quarter-line settlement is unsupported."
			if finished {
				status = "needs_data"
				resultCode = "needs_data"
				rule = "awaiting_final_corner_data"
			}
		}
		// Void is not a corner-count settlement and requires separate evidence.
		if p.status == "void" {
			verification, status, rule, total = "unverified", "void", "awaiting_verified_void", nil
			resultCode = "void"
			reasonCode = "void_bookmaker_evidence"
			detail = "Void outcome requires bookmaker evidence."
		}

		// A verified pair becomes the fixture outcome, independent of whether
		// this pick settles from it.
		if len(evidence) > 0 && p.eventID != nil {
			if !seenEvents[*p.eventID] {
				final := evidence[0].Final
				halvesConflict := false
				for _, other := range evidence[1:] {
					if providers.HalvesConflict(final, other.Final) {
						halvesConflict = true
						break
					}
				}
				if halvesConflict {
					// The full-time pair still settles the pick. The period
					// split is not published when two sources disagree on it.
					final.FirstHalf, final.SecondHalf = nil, nil
				}
				out := outcomeFromFinal(*p.eventID, evidence[0].Provider, evidence[0].RequestKey, evidence[0].CapturedAt, final)
				if halvesConflict {
					out.Note = ptrString("providers disagree on the period split; halves dropped, full time kept")
				}
				if verification == "conflict" {
					out.VerificationStatus = "conflict"
					out.ReasonCode = ptrString("provider_conflict")
					out.FullTimeHome, out.FullTimeAway = nil, nil
					out.FirstHalfHome, out.FirstHalfAway = nil, nil
					out.SecondHalfHome, out.SecondHalfAway = nil, nil
					out.FirstHalfSource, out.SecondHalfSource = nil, nil
				}
				if err = im.UpsertCornerOutcome(ctx, out); err != nil {
					return changed, err
				}
				seenEvents[*p.eventID] = true
			}
		}

		var verificationMethod *string
		if len(evidence) > 0 && total != nil {
			method := "provider_full_time"
			verificationMethod = &method
		}
		raw, _ := json.Marshal(evidence)
		var unchanged bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM paper_pick_settlement_audits a WHERE a.id=(SELECT max(id) FROM paper_pick_settlement_audits WHERE paper_pick_id=$1) AND a.verification_status=$2 AND a.evidence=$3::jsonb AND a.new_status=$4 AND a.verified_total IS NOT DISTINCT FROM $5 AND a.reason_code=$6)`, p.id, verification, raw, status, total, reasonCode).Scan(&unchanged)
		if err != nil {
			return changed, err
		}
		sameTotal := (p.total == nil && total == nil) || (p.total != nil && total != nil && *p.total == *total)
		sameReason := (p.reason == nil && reasonCode == "") || (p.reason != nil && *p.reason == reasonCode)
		var previousDetail struct {
			Detail string `json:"settlement_detail"`
		}
		if err := json.Unmarshal(p.previous, &previousDetail); err != nil {
			return changed, err
		}
		sameDetail := previousDetail.Detail == auditReasonText(reasonCode, detail)
		if unchanged && p.status == status && sameTotal && sameReason && sameDetail && p.rule != nil && *p.rule == rule {
			continue
		}
		if _, err = tx.Exec(ctx, `INSERT INTO paper_pick_settlement_audits(
			paper_pick_id, verification_status, reason, previous_record, new_status,
			verified_total, evidence, result_code, reason_code, data_source,
			source_updated_at, rule_version, evaluation_version, verification_method)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`,
			p.id, verification, auditReasonText(reasonCode, detail), p.previous, status, total, raw,
			resultCode, reasonCode, dataSource, sourceUpdatedAt, rule, "1", verificationMethod); err != nil {
			return changed, err
		}
		if _, err = tx.Exec(ctx, `UPDATE paper_picks
			SET status=$2, final_total=$3, settlement_rule=$4,
			    settled_at=CASE WHEN $3::integer IS NOT NULL THEN now() ELSE NULL END,
			    settlement_reason_code=$5, settlement_detail=$6
			WHERE id=$1`, p.id, status, total, rule, reasonCode, auditReasonText(reasonCode, detail)); err != nil {
			return changed, err
		}
		changed++
	}
	if err = tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit paper audit: %w", err)
	}
	return changed, nil
}

// SyncCornerOutcomes fills the post-match record for every finished fixture
// that still has a cached terminal provider payload. It is independent of the
// picks, so historical fixtures gain period data too, and it never touches the
// frozen decision columns.
func (im *Importer) SyncCornerOutcomes(ctx context.Context) (int64, error) {
	rows, err := im.pool.Query(ctx, `
		SELECT e.id, hp.team_id, ap.team_id, h.name, a.name, COALESCE(cn.name, ''),
		       COALESCE(e.start_time, e.start_date::timestamptz), COALESCE(e.start_date, '0001-01-01'::date),
		       ep.provider, c.request_key, c.body, c.fetched_at
		FROM events e
		JOIN event_participants hp ON hp.event_id = e.id AND hp.role = 'home'
		JOIN teams h ON h.id = hp.team_id
		JOIN event_participants ap ON ap.event_id = e.id AND ap.role = 'away'
		JOIN teams a ON a.id = ap.team_id
		LEFT JOIN competitions cn ON cn.id = e.competition_id
		JOIN event_provider_ids ep ON ep.event_id = e.id
		JOIN provider_request_cache c ON c.provider = ep.provider
		 AND ((ep.provider IN ('fotmob','scangoal','football-data','open-matchday') AND c.request_key = 'match/' || ep.provider_event_id)
		   OR (ep.provider = 'espn' AND c.request_key LIKE '%/summary/' || ep.provider_event_id))
		WHERE e.status = 'finished'
		ORDER BY e.id, (ep.provider = 'fotmob') DESC`)
	if err != nil {
		return 0, fmt.Errorf("outcome sync query: %w", err)
	}
	defer rows.Close()

	type candidate struct {
		provider string
		key      string
		fetched  time.Time
		final    providers.FinalCorners
	}
	byEvent := map[int64][]candidate{}
	aliases, err := loadTeamAliases(ctx, im.pool)
	if err != nil {
		return 0, err
	}
	meta := map[int64]struct {
		homeID, awayID          int64
		home, away, competition string
		kickoff, fixtureDate    time.Time
	}{}
	for rows.Next() {
		var eventID, homeID, awayID int64
		var home, away, competition, provider, key string
		var kickoff, fixtureDate time.Time
		var body []byte
		var fetched time.Time
		if err := rows.Scan(&eventID, &homeID, &awayID, &home, &away, &competition, &kickoff, &fixtureDate, &provider, &key, &body, &fetched); err != nil {
			return 0, err
		}
		f, decodeErr := decodeFinal(provider, body)
		if decodeErr != nil {
			continue
		}
		meta[eventID] = struct {
			homeID, awayID          int64
			home, away, competition string
			kickoff, fixtureDate    time.Time
		}{homeID, awayID, home, away, competition, kickoff, fixtureDate}
		byEvent[eventID] = append(byEvent[eventID], candidate{provider, key, fetched, f})
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	var written int64
	for eventID, candidates := range byEvent {
		m := meta[eventID]
		matched := make([]candidate, 0, len(candidates))
		for _, c := range candidates {
			if ok, _ := finalMatchesWithAlias(c.final, c.final.ID, m.home, m.away, m.competition, m.kickoff, m.fixtureDate, c.provider, m.homeID, m.awayID, aliases); ok {
				matched = append(matched, c)
			}
		}
		if len(matched) == 0 {
			continue
		}
		first := matched[0]
		conflict := false
		for _, other := range matched[1:] {
			if other.final.HomeCorners != first.final.HomeCorners || other.final.AwayCorners != first.final.AwayCorners {
				conflict = true
			}
		}
		out := outcomeFromFinal(eventID, first.provider, first.key, first.fetched, first.final)
		if conflict {
			out.VerificationStatus = "conflict"
			out.ReasonCode = ptrString("provider_conflict")
			out.FullTimeHome, out.FullTimeAway = nil, nil
			out.FirstHalfHome, out.FirstHalfAway = nil, nil
			out.SecondHalfHome, out.SecondHalfAway = nil, nil
			out.FirstHalfSource, out.SecondHalfSource = nil, nil
		}
		if err := im.UpsertCornerOutcome(ctx, out); err != nil {
			return written, err
		}
		written++
	}
	return written, nil
}

func ptrInt(value int) *int { return &value }

func ptrString(value string) *string { return &value }

// auditPayload preserves HTML evidence as a JSON string and API evidence as JSON.
func auditPayload(body []byte) json.RawMessage {
	if json.Valid(body) {
		return json.RawMessage(body)
	}
	encoded, _ := json.Marshal(string(body))
	return encoded
}
