package syncjob

import (
	"testing"
	"time"

	"github.com/oyins/oddsvault/backend/internal/providers"
	"github.com/oyins/oddsvault/backend/internal/store"
)

func espnState(id, home, away string, start time.Time, status providers.Status) providers.LiveState {
	homeScore, awayScore := 2, 0
	return providers.LiveState{
		ProviderEventID: id,
		StartUTC:        start,
		Status:          status,
		HomeName:        home,
		AwayName:        away,
		HomeScore:       &homeScore,
		AwayScore:       &awayScore,
	}
}

func TestBestESPNFixture(t *testing.T) {
	kickoff := time.Date(2026, 12, 5, 21, 30, 0, 0, time.UTC)
	candidate := store.ReconciliationCandidate{
		Home:    "Liga Deportiva Universitaria de Quito",
		Away:    "Independiente del Valle",
		Kickoff: kickoff,
	}
	finished := providers.StatusFinished

	t.Run("matches finished fixture with provider spelling", func(t *testing.T) {
		states := []providers.LiveState{
			espnState("1", "Liga de Quito", "Independiente del Valle", kickoff, finished),
		}
		got := bestESPNFixture(candidate, states)
		if got == nil || got.ProviderEventID != "1" {
			t.Fatalf("got %v, want fixture 1", got)
		}
	})

	t.Run("rejects kickoff outside the window", func(t *testing.T) {
		states := []providers.LiveState{
			espnState("1", "Liga de Quito", "Independiente del Valle", kickoff.Add(2*time.Hour), finished),
		}
		if got := bestESPNFixture(candidate, states); got != nil {
			t.Fatalf("got fixture %s, want nil", got.ProviderEventID)
		}
	})

	t.Run("rejects a fixture that is not finished", func(t *testing.T) {
		states := []providers.LiveState{
			espnState("1", "Liga de Quito", "Independiente del Valle", kickoff, providers.StatusLive),
		}
		if got := bestESPNFixture(candidate, states); got != nil {
			t.Fatalf("got fixture %s, want nil", got.ProviderEventID)
		}
	})

	t.Run("rejects a different away side", func(t *testing.T) {
		states := []providers.LiveState{
			espnState("1", "Liga de Quito", "Barcelona SC", kickoff, finished),
		}
		if got := bestESPNFixture(candidate, states); got != nil {
			t.Fatalf("got fixture %s, want nil", got.ProviderEventID)
		}
	})

	t.Run("picks the closest kickoff", func(t *testing.T) {
		states := []providers.LiveState{
			espnState("far", "Liga de Quito", "Independiente del Valle", kickoff.Add(20*time.Minute), finished),
			espnState("near", "Liga de Quito", "Independiente del Valle", kickoff.Add(-3*time.Minute), finished),
		}
		got := bestESPNFixture(candidate, states)
		if got == nil || got.ProviderEventID != "near" {
			t.Fatalf("got %v, want fixture near", got)
		}
	})

	t.Run("women's fixture is not matched by the men's game", func(t *testing.T) {
		c := store.ReconciliationCandidate{Home: "Arsenal (Women)", Away: "Chelsea (Women)", Kickoff: kickoff}
		states := []providers.LiveState{
			espnState("7", "Arsenal", "Chelsea", kickoff, finished),
		}
		if got := bestESPNFixture(c, states); got != nil {
			t.Fatalf("got fixture %s, want nil", got.ProviderEventID)
		}
	})

	t.Run("club prefix spelling still matches", func(t *testing.T) {
		c := store.ReconciliationCandidate{Home: "SC Emmen", Away: "Utrecht", Kickoff: kickoff}
		states := []providers.LiveState{
			espnState("9", "Emmen", "Utrecht", kickoff, finished),
		}
		got := bestESPNFixture(c, states)
		if got == nil || got.ProviderEventID != "9" {
			t.Fatalf("got %v, want fixture 9", got)
		}
	})
}
