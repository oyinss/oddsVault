package espn

import (
	"encoding/json"
	"fmt"
	"github.com/oyins/oddsvault/backend/internal/providers"
	"strconv"
	"time"
)

func DecodeFinalCorners(body []byte) (providers.FinalCorners, error) {
	var d struct {
		Header struct {
			ID           string
			Competitions []struct {
				Date   string
				Status struct {
					Type struct {
						Completed bool
						Name      string
					}
				}
			}
		}
		Boxscore struct {
			Teams []struct {
				HomeAway   string
				Team       struct{ DisplayName string }
				Statistics []struct{ Name, DisplayValue string }
			}
		}
	}
	if err := json.Unmarshal(body, &d); err != nil {
		return providers.FinalCorners{}, err
	}
	if len(d.Header.Competitions) != 1 || !d.Header.Competitions[0].Status.Type.Completed || d.Header.Competitions[0].Status.Type.Name != "STATUS_FULL_TIME" {
		return providers.FinalCorners{}, fmt.Errorf("not a confirmed regular-time final")
	}
	kickoff, err := time.Parse(time.RFC3339, d.Header.Competitions[0].Date)
	if err != nil {
		kickoff, err = time.Parse("2006-01-02T15:04Z", d.Header.Competitions[0].Date)
	}
	if err != nil {
		return providers.FinalCorners{}, fmt.Errorf("invalid final kickoff: %w", err)
	}
	out := providers.FinalCorners{ID: d.Header.ID, Kickoff: kickoff}
	seen := map[string]bool{}
	for _, team := range d.Boxscore.Teams {
		if team.HomeAway != "home" && team.HomeAway != "away" {
			continue
		}
		for _, s := range team.Statistics {
			if s.Name != "wonCorners" {
				continue
			}
			n, err := strconv.Atoi(s.DisplayValue)
			if err != nil || n < 0 || n > 100 || seen[team.HomeAway] {
				return providers.FinalCorners{}, fmt.Errorf("invalid corner pair")
			}
			seen[team.HomeAway] = true
			if team.HomeAway == "home" {
				out.Home = team.Team.DisplayName
				out.HomeCorners = n
			} else {
				out.Away = team.Team.DisplayName
				out.AwayCorners = n
			}
		}
	}
	if len(seen) != 2 {
		return providers.FinalCorners{}, fmt.Errorf("missing final corner pair")
	}
	return out, nil
}
