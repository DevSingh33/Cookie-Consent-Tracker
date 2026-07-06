// This file is the "web layer": every URL this program responds to, and the
// function that runs for each one, lives here. If you're new to backend
// development: a web server's whole job is to listen for incoming HTTP
// requests (a browser or curl asking for a URL) and send back an HTTP
// response (usually HTML for a page, or JSON for an API call). Each function
// below named handleXxx is one of those "when this URL is requested, run
// this code" mappings — see GUIDE.md section 2 for the plain-English version
// of client/server/HTTP if that's unfamiliar.
package main

import (
	"embed"         // bakes templates/ and static/ into the compiled binary at build time
	"encoding/json" // encodes Go structs as JSON for the /api/* endpoints
	"html/template" // renders index.html / dashboard.html, auto-escaping any dynamic values
	"log"           // logs errors to the terminal without stopping the server
	"net/http"      // the actual HTTP server, request/response types, cookies
	"strconv"       // parses text form fields (e.g. "1000") into real numbers
)

// go:embed compiles these files straight into the binary, so `go build`
// produces one self-contained executable — no need to ship the templates/
// and static/ folders alongside it, or worry about the working directory
// when the binary runs. See GUIDE.md for more on why this is useful here.
//
//go:embed templates/*.html
var templateFS embed.FS

//go:embed static/*
var staticFS embed.FS

// consentCookieName is the real browser cookie set when someone
// accepts/rejects on the dummy site. Its value ("accepted" or "rejected") is
// also what handleIndex reads back to decide whether to show the banner
// again on a later visit.
const consentCookieName = "consent_choice"

// AppState holds everything the HTTP handlers need. It's created once in
// main.go and passed to NewRouter; handlers read from it but never replace
// it, so no locking is needed at this level (the locking that matters
// happens inside Store, which AppState just holds a reference to).
type AppState struct {
	Store     Store
	OutputDir string
	Templates *template.Template
}

// NewRouter builds the complete set of HTTP routes for this app. See
// CLAUDE.md / README.md for the full route table.
func NewRouter(state *AppState) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /{$}", state.handleIndex)
	mux.HandleFunc("POST /consent", state.handleConsent)
	mux.HandleFunc("POST /consent/reset", state.handleConsentReset)
	mux.HandleFunc("GET /dashboard", state.handleDashboard)
	mux.HandleFunc("GET /api/stats", state.handleAPIStats)
	mux.HandleFunc("POST /api/simulate", state.handleAPISimulate)
	mux.HandleFunc("POST /api/export", state.handleAPIExport)
	mux.HandleFunc("POST /api/reset", state.handleAPIReset)

	// /static/* serves the embedded CSS/JS. http.FileServerFS understands
	// embed.FS directly (added in Go 1.22), so there's no need to strip a
	// prefix or wrap anything by hand.
	mux.Handle("GET /static/", http.FileServerFS(staticFS))

	// /output/* serves whatever's actually on disk in OutputDir right now.
	// Unlike static/, this can't be embedded at compile time because the
	// files don't exist until a simulation/export has actually run.
	mux.Handle("GET /output/", http.StripPrefix("/output/", http.FileServer(http.Dir(state.OutputDir))))

	return mux
}

// handleIndex serves the dummy website's homepage. If the visitor's browser
// already has a consent_choice cookie, we skip the banner and show a small
// "you already responded" notice instead — this mirrors how real
// consent-banner scripts behave (they don't nag a visitor who already chose)
// and it's what lets a manager click Accept once and see the banner disappear
// on subsequent visits.
func (s *AppState) handleIndex(w http.ResponseWriter, r *http.Request) {
	data := struct {
		Responded bool
		Decision  string
	}{}

	if cookie, err := r.Cookie(consentCookieName); err == nil {
		data.Responded = true
		data.Decision = cookie.Value
	}

	if err := s.Templates.ExecuteTemplate(w, "index.html", data); err != nil {
		log.Printf("render index: %v", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
	}
}

// handleConsent processes a click on the Accept/Reject banner. It's a plain
// HTML form POST (not a fetch() call), so it works even with JavaScript
// disabled — appropriate for something as fundamental as a cookie-consent
// choice.
func (s *AppState) handleConsent(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form data", http.StatusBadRequest)
		return
	}

	decision := r.FormValue("decision")
	if decision != DecisionAccepted && decision != DecisionRejected {
		http.Error(w, "decision must be 'accepted' or 'rejected'", http.StatusBadRequest)
		return
	}

	// This is the real Set-Cookie header — the literal "cookie" in
	// "cookie-consent". MaxAge is in seconds; 30 days is a typical
	// real-world consent-cookie lifetime. HttpOnly is deliberately left off
	// (false) so you can inspect the cookie's value from the browser
	// console during a demo; GUIDE.md discusses the HttpOnly security
	// trade-off in more detail.
	http.SetCookie(w, &http.Cookie{
		Name:   consentCookieName,
		Value:  decision,
		Path:   "/",
		MaxAge: 30 * 24 * 60 * 60,
	})

	s.Store.RecordEvent(decision, SourceManual, "manual", decision)

	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// handleConsentReset clears the consent cookie so the banner can be
// demonstrated again without having to dig into browser devtools.
func (s *AppState) handleConsentReset(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:   consentCookieName,
		Value:  "",
		Path:   "/",
		MaxAge: -1, // MaxAge < 0 tells the browser to delete the cookie immediately.
	})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// handleDashboard server-renders the initial dashboard state. dashboard.js
// takes over from there, polling /api/stats to keep the numbers fresh.
func (s *AppState) handleDashboard(w http.ResponseWriter, r *http.Request) {
	data := struct {
		Stats  Stats
		Recent []ConsentEvent
	}{
		Stats:  s.Store.Stats(),
		Recent: s.Store.RecentEvents(50),
	}

	if err := s.Templates.ExecuteTemplate(w, "dashboard.html", data); err != nil {
		log.Printf("render dashboard: %v", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
	}
}

// apiStatsResponse is the JSON shape returned by /api/stats and read by
// dashboard.js's refreshStats().
type apiStatsResponse struct {
	Total        int            `json:"total"`
	Accepted     int            `json:"accepted"`
	Rejected     int            `json:"rejected"`
	RecentEvents []ConsentEvent `json:"recent_events"`
}

func (s *AppState) handleAPIStats(w http.ResponseWriter, r *http.Request) {
	stats := s.Store.Stats()
	resp := apiStatsResponse{
		Total:        stats.Total,
		Accepted:     stats.Accepted,
		Rejected:     stats.Rejected,
		RecentEvents: s.Store.RecentEvents(50),
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

// handleAPISimulate runs a full simulation synchronously and returns its
// summary as JSON. Running it synchronously (rather than kicking off a
// background job and polling for completion) is a deliberate simplification:
// even 1,000,000 goroutines complete in well under a second on typical
// hardware, so there's no user-facing benefit to the extra complexity of a
// job queue at this scale.
func (s *AppState) handleAPISimulate(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form data", http.StatusBadRequest)
		return
	}

	n, err := strconv.Atoi(r.FormValue("n"))
	if err != nil || n <= 0 {
		http.Error(w, "n must be a positive integer", http.StatusBadRequest)
		return
	}

	ratio, err := strconv.ParseFloat(r.FormValue("ratio"), 64)
	if err != nil || ratio < 0 || ratio > 1 {
		http.Error(w, "ratio must be a number between 0 and 1", http.StatusBadRequest)
		return
	}

	summary := RunSimulation(s.Store, SimulationConfig{NumUsers: n, AcceptRatio: ratio})

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(summary)
}

// apiExportResponse tells the dashboard where to find the files that were
// just written, so it can render download links.
type apiExportResponse struct {
	JSONURL string `json:"json_url"`
	CSVURL  string `json:"csv_url"`
}

func (s *AppState) handleAPIExport(w http.ResponseWriter, r *http.Request) {
	if _, _, err := ExportAll(s.Store, s.OutputDir); err != nil {
		log.Printf("export: %v", err)
		http.Error(w, "export failed", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(apiExportResponse{
		JSONURL: "/output/events.json",
		CSVURL:  "/output/events.csv",
	})
}

// handleAPIReset wipes every recorded event (manual and simulated) so the
// dashboard can start a fresh test/simulation run without restarting the
// server. It does not touch the browser's consent_choice cookie — that's a
// separate concern handled by POST /consent/reset.
func (s *AppState) handleAPIReset(w http.ResponseWriter, r *http.Request) {
	s.Store.Reset()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(s.Store.Stats())
}
