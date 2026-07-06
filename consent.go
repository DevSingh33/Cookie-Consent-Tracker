// This file defines the project's "domain model" — the plain data this
// program is actually about (a recorded consent decision), and the one place
// in the whole codebase where that data is stored and protected from
// concurrent access. Every other file (simulate.go, server.go, export.go)
// only ever talks to the Store interface defined below; none of them touch
// a slice or a mutex directly. If you're new to backend code: this is the
// "model" layer you'll see mentioned in MVC-style tutorials — the part that
// represents real-world things (here, "a person accepted/rejected cookies"),
// separate from how that data got in (server.go) or where it goes out
// (export.go).
package main

import (
	"sync" // sync.Mutex — a lock that prevents two goroutines from touching the same data at once
	"time" // time.Time — Go's type for representing a specific moment in time
)

// These constants exist so the rest of the codebase never has to type the
// literal strings "accepted", "rejected", "manual", or "simulated" by hand.
// If you ever need to rename one of these values, you only change it here.
const (
	DecisionAccepted = "accepted"
	DecisionRejected = "rejected"

	SourceManual    = "manual"    // a real person clicked the banner in a browser
	SourceSimulated = "simulated" // a fake "visitor" created by RunSimulation
)

// ConsentEvent is one recorded decision: either a real person clicking
// Accept/Reject on the dummy website, or one simulated visitor during a
// load-test run. The JSON tags control the field names when this struct is
// written to output/events.json or returned by the /api/stats endpoint.
type ConsentEvent struct {
	ID          int       `json:"id"`
	Timestamp   time.Time `json:"timestamp"`
	Decision    string    `json:"decision"`   // DecisionAccepted or DecisionRejected
	Source      string    `json:"source"`     // SourceManual or SourceSimulated
	VisitorID   string    `json:"visitor_id"` // "manual" for real clicks, "sim-00042" etc. for simulated ones
	CookieValue string    `json:"cookie_value,omitempty"`
}

// Stats is a small snapshot of totals, used by the dashboard.
type Stats struct {
	Total    int `json:"total"`
	Accepted int `json:"accepted"`
	Rejected int `json:"rejected"`
}

// Store is the interface everything else in this project talks to instead of
// touching a slice/map directly. Today the only implementation is
// MemoryStore (keeps everything in RAM), which is plenty for a few thousand
// events. If this project ever needed to survive a restart or scale to
// millions of events, you'd write a new type (e.g. SQLiteStore) that
// implements the same three methods, and nothing else in the codebase would
// need to change.
type Store interface {
	// RecordEvent saves one decision and returns the fully-populated event
	// (with its assigned ID and timestamp) so the caller can use it.
	RecordEvent(decision, source, visitorID, cookieValue string) ConsentEvent
	Stats() Stats
	// RecentEvents returns up to `limit` of the most recently recorded
	// events, newest first.
	RecentEvents(limit int) []ConsentEvent
	// AllEvents returns every recorded event, oldest first. Used by export.go.
	AllEvents() []ConsentEvent
	// Reset wipes every recorded event and count, returning the store to a
	// freshly-created state. Used by the dashboard's "Reset" button so a demo
	// or test run can start clean without restarting the server.
	Reset()
}

// MemoryStore is an in-memory, concurrency-safe implementation of Store.
//
// Why a mutex? During a simulation run, hundreds or thousands of goroutines
// call RecordEvent at nearly the same instant. Without a lock, two
// goroutines could both read `len(events)` at the same time, assign the same
// ID to two different events, and corrupt the slice as they append
// concurrently. sync.Mutex makes sure only one goroutine is inside
// RecordEvent's critical section at a time. Because that critical section is
// tiny (a few field assignments and an append), the lock is held for a
// fraction of a microsecond per call, so even 1000 goroutines contending for
// it finish essentially instantly.
type MemoryStore struct {
	mu       sync.Mutex
	events   []ConsentEvent
	accepted int
	rejected int
}

// NewMemoryStore creates an empty store, ready to use.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{}
}

func (s *MemoryStore) RecordEvent(decision, source, visitorID, cookieValue string) ConsentEvent {
	s.mu.Lock()
	defer s.mu.Unlock()

	// ID and Timestamp are assigned *inside* the lock, not before it. That
	// way the timestamp genuinely reflects the moment this event became
	// visible to everyone else, and two concurrent callers can never end up
	// with the same ID.
	event := ConsentEvent{
		ID:          len(s.events) + 1,
		Timestamp:   time.Now(),
		Decision:    decision,
		Source:      source,
		VisitorID:   visitorID,
		CookieValue: cookieValue,
	}

	s.events = append(s.events, event)
	if decision == DecisionAccepted {
		s.accepted++
	} else {
		s.rejected++
	}

	return event
}

func (s *MemoryStore) Stats() Stats {
	s.mu.Lock()
	defer s.mu.Unlock()

	return Stats{
		Total:    len(s.events),
		Accepted: s.accepted,
		Rejected: s.rejected,
	}
}

func (s *MemoryStore) RecentEvents(limit int) []ConsentEvent {
	s.mu.Lock()
	defer s.mu.Unlock()

	start := len(s.events) - limit
	if start < 0 {
		start = 0
	}

	// Important: we copy the slice here instead of returning s.events[start:]
	// directly. A slice expression like that would still point at the same
	// underlying array as s.events. If we handed that out and then released
	// the lock, a goroutine calling RecordEvent afterwards could append to
	// s.events and mutate the array the caller is still reading from — a
	// classic Go data race that doesn't even need the race detector to bite
	// you in production. Copying guarantees the caller gets a truly
	// independent snapshot.
	recent := make([]ConsentEvent, len(s.events)-start)
	copy(recent, s.events[start:])

	// Reverse in place so the newest event comes first, which is what a
	// dashboard's "recent activity" table wants to show.
	for i, j := 0, len(recent)-1; i < j; i, j = i+1, j-1 {
		recent[i], recent[j] = recent[j], recent[i]
	}

	return recent
}

func (s *MemoryStore) AllEvents() []ConsentEvent {
	s.mu.Lock()
	defer s.mu.Unlock()

	all := make([]ConsentEvent, len(s.events))
	copy(all, s.events)
	return all
}

// Reset wipes the store back to empty, as if the program had just started.
// It's called from server.go's handleAPIReset, which is what the dashboard's
// "Reset test data" button sends a request to.
func (s *MemoryStore) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Setting the slice to nil (rather than events[:0]) lets the old
	// underlying array be garbage-collected instead of just hiding its
	// contents behind a zero length — the point of a reset is to actually
	// free the memory a big simulation run used, not just forget about it.
	s.events = nil
	s.accepted = 0
	s.rejected = 0
}
