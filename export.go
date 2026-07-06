// This file turns whatever is currently in the Store into files on disk
// (output/events.json and output/events.csv), so the recorded data can be
// shared with someone who isn't running this program — e.g. attached to an
// email, or opened directly in Excel.
package main

import (
	"encoding/csv"  // writes CSV (spreadsheet-style) files, handling escaping rules for you
	"encoding/json" // converts Go structs into JSON text and back
	"os"            // create files/directories on disk
	"path/filepath" // joins directory + filename in an OS-correct way (handles / vs \)
	"strconv"       // converts numbers to strings, e.g. an int ID for a CSV cell
	"time"          // timestamps for "generated_at" and formatting event times
)

// exportPayload is the shape written to output/events.json. Bundling a
// generated_at timestamp and a summary alongside the raw events makes the
// file useful on its own, without needing to re-derive totals from the list.
type exportPayload struct {
	GeneratedAt time.Time      `json:"generated_at"`
	Summary     Stats          `json:"summary"`
	Events      []ConsentEvent `json:"events"`
}

// WriteJSON writes every recorded event to disk as a single JSON file.
func WriteJSON(store Store, path string) error {
	payload := exportPayload{
		GeneratedAt: time.Now(),
		Summary:     store.Stats(),
		Events:      store.AllEvents(),
	}

	// MarshalIndent (rather than Marshal) produces human-readable,
	// pretty-printed JSON, which matters here since a manager might actually
	// open this file to look at it.
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0o644)
}

// WriteCSV writes every recorded event to disk as a CSV file, one row per
// event, with a header row naming the columns.
func WriteCSV(store Store, path string) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()

	writer := csv.NewWriter(file)
	defer writer.Flush()

	header := []string{"id", "timestamp", "decision", "source", "visitor_id", "cookie_value"}
	if err := writer.Write(header); err != nil {
		return err
	}

	for _, event := range store.AllEvents() {
		row := []string{
			strconv.Itoa(event.ID),
			// RFC3339Nano keeps full precision (down to nanoseconds), which
			// is what lets us later prove how tightly clustered a batch of
			// "simultaneous" requests really was.
			event.Timestamp.Format(time.RFC3339Nano),
			event.Decision,
			event.Source,
			event.VisitorID,
			event.CookieValue,
		}
		if err := writer.Write(row); err != nil {
			return err
		}
	}

	return nil
}

// ExportAll writes both events.json and events.csv into outputDir, creating
// the directory first if it doesn't already exist. It always uses the same
// two filenames, overwriting any previous export — simple behavior that's
// easy to reason about. (A natural future improvement would be to timestamp
// each export instead of overwriting, e.g. events-20260706-153000.json.)
func ExportAll(store Store, outputDir string) (jsonPath, csvPath string, err error) {
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return "", "", err
	}

	jsonPath = filepath.Join(outputDir, "events.json")
	csvPath = filepath.Join(outputDir, "events.csv")

	if err := WriteJSON(store, jsonPath); err != nil {
		return "", "", err
	}
	if err := WriteCSV(store, csvPath); err != nil {
		return "", "", err
	}

	return jsonPath, csvPath, nil
}
