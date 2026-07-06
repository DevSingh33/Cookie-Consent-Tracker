// This file is the heart of the "backend must be Go" requirement: it fires
// many fake website visitors at once and proves they can all be recorded
// safely. If you're new to backend/concurrency concepts, read GUIDE.md
// section 5 alongside this file — it explains goroutines, sync.WaitGroup,
// and sync.Mutex using the exact code below as the example.
package main

import (
	"fmt"       // Sprintf, to build visitor IDs like "sim-00042"
	"math/rand" // random numbers, used to flip a weighted accept/reject coin
	"sync"      // WaitGroup (wait for goroutines to finish) and Mutex (safe shared counters)
	"time"      // measuring how long the whole simulation took
)

// SimulationConfig describes one simulation run: how many fake visitors to
// create, and what fraction of them should click "Accept".
type SimulationConfig struct {
	NumUsers    int
	AcceptRatio float64 // 0.0 to 1.0, e.g. 0.8 means ~80% accept
}

// SimulationSummary is what RunSimulation hands back once every simulated
// visitor has been recorded. It's used both to print a summary to the
// terminal (CLI mode) and to return as JSON from the /api/simulate endpoint.
type SimulationSummary struct {
	RequestedUsers  int       `json:"requested_users"`
	RequestedRatio  float64   `json:"requested_ratio"`
	Accepted        int       `json:"accepted"`
	Rejected        int       `json:"rejected"`
	StartedAt       time.Time `json:"started_at"`
	EndedAt         time.Time `json:"ended_at"`
	DurationMS      int64     `json:"duration_ms"`
	EarliestEventAt time.Time `json:"earliest_event_at"`
	LatestEventAt   time.Time `json:"latest_event_at"`
	// SpreadMS is LatestEventAt minus EarliestEventAt, in milliseconds. This
	// is the number that answers "did all these requests really arrive at
	// roughly the same time?" — the smaller it is relative to NumUsers, the
	// more genuinely concurrent the burst was.
	SpreadMS int64 `json:"spread_ms"`
}

// tally is a small helper used only inside RunSimulation to accumulate this
// run's own results. It has its own mutex, separate from the Store's mutex.
// That might look redundant — "didn't we just add a mutex in consent.go?" —
// but the two locks protect two different things: the Store's mutex protects
// the *permanent, global* event log that the dashboard reads from, while
// this tally's mutex protects a small set of numbers that only exist for the
// duration of a single RunSimulation call. Keeping them separate means each
// piece of code only ever has to reason about the state it actually owns.
type tally struct {
	mu       sync.Mutex
	accepted int
	rejected int
	earliest time.Time
	latest   time.Time
}

func (t *tally) record(event ConsentEvent) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if event.Decision == DecisionAccepted {
		t.accepted++
	} else {
		t.rejected++
	}

	if t.earliest.IsZero() || event.Timestamp.Before(t.earliest) {
		t.earliest = event.Timestamp
	}
	if t.latest.IsZero() || event.Timestamp.After(t.latest) {
		t.latest = event.Timestamp
	}
}

// RunSimulation is the single function that both the web dashboard's
// "Simulate" button and the --simulate CLI flag call into. Neither of those
// two call sites contains any goroutine or locking logic themselves — it all
// lives here, exactly once.
//
// It spawns cfg.NumUsers goroutines, each one acting like an independent
// visitor: it flips a weighted coin (using cfg.AcceptRatio) to decide
// Accept/Reject, then records that decision through the same Store used by
// real browser visits. A sync.WaitGroup makes sure this function doesn't
// return a summary until every single goroutine has finished recording.
func RunSimulation(store Store, cfg SimulationConfig) SimulationSummary {
	startedAt := time.Now()

	var wg sync.WaitGroup
	t := &tally{}

	for i := 0; i < cfg.NumUsers; i++ {
		wg.Add(1)

		// We pass i in as a parameter (rather than reading the outer loop
		// variable directly inside the closure) to make it explicit that
		// each goroutine gets its own independent copy. This used to be a
		// famous Go footgun before Go 1.22 changed loop variable semantics;
		// passing it explicitly keeps the code correct and readable
		// regardless of Go version, and makes the intent obvious to a
		// beginner reading this later.
		go func(i int) {
			defer wg.Done()

			// rand.Float64() returns a value in [0.0, 1.0). If it lands
			// below our accept ratio, this simulated visitor accepts.
			// Package-level functions in math/rand (like rand.Float64) are
			// safe to call from many goroutines at once — they're backed by
			// an internal lock — so we don't need to give each goroutine its
			// own random number generator here.
			decision := DecisionRejected
			if rand.Float64() < cfg.AcceptRatio {
				decision = DecisionAccepted
			}

			visitorID := fmt.Sprintf("sim-%05d", i)
			// Simulated visitors don't have a real browser, so there's no
			// actual Set-Cookie value to record for them (unlike manual
			// visits handled in server.go).
			event := store.RecordEvent(decision, SourceSimulated, visitorID, "")

			t.record(event)
		}(i)
	}

	wg.Wait()
	endedAt := time.Now()

	return SimulationSummary{
		RequestedUsers:  cfg.NumUsers,
		RequestedRatio:  cfg.AcceptRatio,
		Accepted:        t.accepted,
		Rejected:        t.rejected,
		StartedAt:       startedAt,
		EndedAt:         endedAt,
		DurationMS:      endedAt.Sub(startedAt).Milliseconds(),
		EarliestEventAt: t.earliest,
		LatestEventAt:   t.latest,
		SpreadMS:        t.latest.Sub(t.earliest).Milliseconds(),
	}
}
