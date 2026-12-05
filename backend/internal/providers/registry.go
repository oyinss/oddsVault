package providers

// Source describes one data source's access position and the fields it is
// trusted to supply. Candidate sources stay listed even when no connector
// exists: a public page is not an API, and the register is where that
// distinction is recorded.
type Source struct {
	Name         string
	Role         string // primary, secondary, historical, candidate
	Access       string // how the data is obtained
	Permitted    bool   // automated programme use allowed
	Integrated   bool   // a connector exists in this repository
	Fields       string
	Competitions string
	Notes        string
}

// Sources is the audited source register. Update it when a source's access
// position changes; the admin coverage page reads it alongside real counts.
var Sources = []Source{
	{
		Name: "fotmob", Role: "primary", Access: "public match JSON", Permitted: true, Integrated: true,
		Fields:       "score, full-time corners, sometimes period corners",
		Competitions: "catalogue-wide where the fixture is listed",
		Notes:        "Already the live statistics source. The final decoder refuses a payload that is not terminal.",
	},
	{
		Name: "espn", Role: "primary", Access: "public site API", Permitted: true, Integrated: true,
		Fields:       "fixtures, scores, events, supported final statistics",
		Competitions: "catalogue-wide",
		Notes:        "Already used for fixtures and live state. Corner coverage is fixture-dependent.",
	},
	{
		Name: "scangoal", Role: "secondary", Access: "public match pages", Permitted: true, Integrated: true,
		Fields:       "score, full-time corners, period corners where published",
		Competitions: "broad, including lower divisions",
		Notes:        "The working settlement source for fixtures the primary feeds miss. The paid API offers fuller live data and history; it is not used without approval.",
	},
	{
		Name: "football-data", Role: "historical", Access: "free season CSV downloads", Permitted: true, Integrated: true,
		Fields:       "results, half-time score, corners (HC/AC), shots, fouls, cards, closing odds",
		Competitions: "English, Scottish and major European divisions",
		Notes:        "CSV only, no API. Corners appear from 2000/01 for some leagues; a blank cell stays missing. Used for results and now cached as full-time corner evidence.",
	},
	{
		Name: "open-matchday", Role: "historical", Access: "free CSV on GitHub and jsDelivr", Permitted: true, Integrated: true,
		Fields:       "results, half-time score, full-time corners, first- and second-half corner splits (top leagues), shots, cards",
		Competitions: "75 competitions; half splits for the top 10",
		Notes:        "Informational, non-commercial use with attribution; each row keeps its upstream provider name (football-data.co.uk, FotMob, ESPN, OpenLigaDB). Daily refresh, not live.",
	},
	{
		Name: "sofascore", Role: "candidate", Access: "no public API", Permitted: false, Integrated: false,
		Fields:       "match statistics, live events, corners, period data",
		Competitions: "broad",
		Notes:        "Their FAQ states the underlying data is not offered through public API endpoints. Not scraped: the internal endpoints are not a permitted integration.",
	},
	{
		Name: "flashscore", Role: "candidate", Access: "no public API", Permitted: false, Integrated: false,
		Fields:       "fixtures and match statistics",
		Competitions: "broad",
		Notes:        "Public pages only. No documented feed and terms that do not permit automated collection; left as a candidate.",
	},
	{
		Name: "openligadb", Role: "candidate", Access: "free open API", Permitted: true, Integrated: false,
		Fields:       "fixtures, results, goals",
		Competitions: "German leagues",
		Notes:        "Access is open, but the API does not publish corner counts, so it adds no corner coverage. Already one of open-matchday's upstreams.",
	},
	{
		Name: "thesportsdb", Role: "candidate", Access: "free tier API key", Permitted: true, Integrated: false,
		Fields:       "fixtures, results, events",
		Competitions: "broad",
		Notes:        "The free tier carries no corner statistics, so it cannot settle a corner pick. Adapter code exists but is not part of settlement.",
	},
	{
		Name: "api-football", Role: "candidate", Access: "paid API", Permitted: false, Integrated: false,
		Fields:       "statistics including corners by period",
		Competitions: "broad",
		Notes:        "Requires a paid plan and explicit approval. Not evaluated beyond the public documentation.",
	},
	{
		Name: "fbref", Role: "candidate", Access: "web pages", Permitted: false, Integrated: false,
		Fields:       "match logs, passing and shooting stats",
		Competitions: "major leagues",
		Notes:        "Terms restrict automated collection. Left as a candidate; no scraper.",
	},
	{
		Name: "understat", Role: "candidate", Access: "web pages", Permitted: false, Integrated: false,
		Fields:       "xG and shot data",
		Competitions: "top five leagues",
		Notes:        "No corner statistics and no documented API; not useful for settlement.",
	},
}
