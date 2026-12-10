package store

import (
	"errors"
	"testing"
)

func TestSideMatchesUsesExplicitAlias(t *testing.T) {
	aliases := map[string]int64{
		"fotmob|erzurumspor": 42,
	}
	if !sideMatches("BB Erzurumspor", "BB Erzurumspor", 42, "fotmob", aliases) {
		t.Fatal("canonical name refused")
	}
	if !sideMatches("Erzurumspor FK", "BB Erzurumspor", 42, "fotmob", aliases) {
		t.Fatal("explicit alias refused")
	}
	if sideMatches("Erzurumspor FK", "BB Erzurumspor", 99, "fotmob", aliases) {
		t.Fatal("alias matched the wrong team id")
	}
	// An explicit alias stays provider-scoped: a spelling that only matches
	// through the alias row must not match for another provider. (A partial
	// spelling such as "Erzurumspor" inside "BB Erzurumspor" matches for any
	// provider by name rule; see TestFinalIdentityPartialSpellings.)
	aliases["espn|sporting cp"] = 31
	if sideMatches("Sporting CP", "Sporting Clube de Portugal", 31, "fotmob", aliases) {
		t.Fatal("alias leaked across providers")
	}
	if !sideMatches("Sporting CP", "Sporting Clube de Portugal", 31, "espn", aliases) {
		t.Fatal("provider alias refused")
	}
	if sideMatches("Some Other FC", "BB Erzurumspor", 42, "fotmob", aliases) {
		t.Fatal("a near name matched without an alias")
	}
}

func TestClassifyDecodeError(t *testing.T) {
	cases := map[string]string{
		"missing final corner pair":          "final_corner_data_missing",
		"missing corner pair":                "final_corner_data_missing",
		"not a confirmed regular-time final": "provider_payload_not_terminal",
		"something else":                     "provider_payload_invalid",
	}
	for message, want := range cases {
		if got := classifyDecodeError(errors.New(message)); got != want {
			t.Fatalf("%q = %s, want %s", message, got, want)
		}
	}
}

func TestFailureReason(t *testing.T) {
	finished := true
	cases := []struct {
		name        string
		diagnostics []sourceDiagnostic
		finished    bool
		want        string
	}{
		{"unfinished", nil, false, "final_score_pending"},
		{"no payload", nil, true, "provider_payload_missing"},
		{"no corners", []sourceDiagnostic{{code: "final_corner_data_missing"}}, finished, "final_corner_data_missing"},
		{"identity", []sourceDiagnostic{{code: "team_identity_mismatch"}}, finished, "team_identity_mismatch"},
		{"not terminal", []sourceDiagnostic{{code: "provider_payload_not_terminal"}}, finished, "provider_payload_not_terminal"},
		{"priority", []sourceDiagnostic{
			{code: "team_identity_mismatch"},
			{code: "final_corner_data_missing"},
		}, finished, "final_corner_data_missing"},
	}
	for _, c := range cases {
		if got, _ := failureReason(c.diagnostics, c.finished); got != c.want {
			t.Fatalf("%s = %s, want %s", c.name, got, c.want)
		}
	}
}

func TestAuditReasonTextExplainsIdentity(t *testing.T) {
	detail := `provider team "X" did not match canonical "Y"`
	if got := auditReasonText("team_identity_mismatch", detail); got != detail {
		t.Fatalf("identity reason = %q", got)
	}
	if got := auditReasonText("final_corner_data_missing", "ignored"); got == "" {
		t.Fatal("missing corner reason is empty")
	}
}
