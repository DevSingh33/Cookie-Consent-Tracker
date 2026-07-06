// This is the program's entry point. Every runnable Go program has exactly
// one function called main(), inside a file whose package is "main" — that
// combination is how `go run`/`go build` know where execution should begin.
// Think of this file as the "front door": it doesn't contain business logic
// itself, it just reads command-line flags and then decides which of the
// other files' code to hand control to.
package main

import (
	"flag"          // reads command-line flags like --simulate=1000
	"fmt"           // Printf/Sprintf — formatted text, for terminal output here
	"html/template" // renders the HTML pages in templates/, auto-escaping values
	"log"           // log.Fatal(f) prints an error and exits the program
	"net/http"      // the standard library's web server toolkit
	"os"            // reads the $PORT environment variable set by cloud hosts like Railway
	"strconv"       // converts that env var's text into an int
)

// defaultPort figures out what port to listen on before flags are even
// parsed. Locally there's no $PORT set, so it falls back to 8080. On a host
// like Railway, the platform assigns a port dynamically each time your app
// starts and tells you which one via the $PORT environment variable — your
// app is expected to read it and listen there, not assume a fixed number.
// See DEPLOY.md section 2 ("environment variables") for why this exists.
func defaultPort() int {
	if p := os.Getenv("PORT"); p != "" {
		if n, err := strconv.Atoi(p); err == nil {
			return n
		}
	}
	return 8080
}

func main() {
	// These four flags are the entire CLI surface of this program. When
	// --simulate is left at its default (0), the program starts the web
	// server instead of running a headless simulation. See "Two doors, one
	// function" in GUIDE.md for why this and the dashboard's Simulate button
	// both end up calling the exact same RunSimulation function.
	simulateUsers := flag.Int("simulate", 0, "if > 0, run a headless simulation of this many users and exit (instead of starting the web server)")
	acceptRatio := flag.Float64("ratio", 0.8, "fraction of simulated users (0.0-1.0) who accept cookies")
	port := flag.Int("port", defaultPort(), "port to listen on when running as a web server (defaults to $PORT env var if set, else 8080)")
	outputDir := flag.String("output", "output", "directory to write events.json / events.csv into")
	flag.Parse()

	// store is created once here, in main(), and then handed down into
	// whichever mode runs next. There's deliberately only one store for the
	// whole program's lifetime — both the CLI simulation path and the web
	// server path record into the exact same in-memory data.
	store := NewMemoryStore()

	// *simulateUsers dereferences the pointer flag.Int gave us, to read the
	// actual int value the user passed on the command line (or the default,
	// 0, if they passed nothing).
	if *simulateUsers > 0 {
		runHeadlessSimulation(store, *simulateUsers, *acceptRatio, *outputDir)
		return // exit the program immediately after the simulation finishes — no web server starts in this mode
	}

	runServer(store, *port, *outputDir)
}

// runHeadlessSimulation is the CLI half of the "two doors, one function"
// design: it calls the exact same RunSimulation that the dashboard's
// Simulate button calls (in server.go's handleAPISimulate), just with its
// config coming from command-line flags instead of an HTTP form.
func runHeadlessSimulation(store Store, numUsers int, ratio float64, outputDir string) {
	fmt.Printf("Simulating %d users at accept ratio %.2f...\n", numUsers, ratio)

	summary := RunSimulation(store, SimulationConfig{NumUsers: numUsers, AcceptRatio: ratio})

	fmt.Printf(
		"Done in %dms: %d accepted, %d rejected (requests arrived within a %dms spread of each other)\n",
		summary.DurationMS, summary.Accepted, summary.Rejected, summary.SpreadMS,
	)

	jsonPath, csvPath, err := ExportAll(store, outputDir)
	if err != nil {
		log.Fatalf("export failed: %v", err)
	}
	fmt.Printf("Wrote %s and %s\n", jsonPath, csvPath)
}

// runServer starts the web server: the dummy consent-banner site plus the
// dashboard and its supporting API endpoints.
func runServer(store Store, port int, outputDir string) {
	// template.ParseFS reads every embedded *.html file up front, at
	// startup, rather than re-reading and re-parsing them from disk on every
	// request. Combined with go:embed in server.go, this also means the
	// compiled binary carries its own templates and doesn't need the
	// templates/ folder to exist alongside it at runtime.
	templates, err := template.ParseFS(templateFS, "templates/*.html")
	if err != nil {
		log.Fatalf("parse templates: %v", err)
	}

	state := &AppState{
		Store:     store,
		OutputDir: outputDir,
		Templates: templates,
	}

	addr := fmt.Sprintf(":%d", port)
	fmt.Printf("Listening on http://localhost:%d\n", port)
	fmt.Printf("  Dummy site:  http://localhost:%d/\n", port)
	fmt.Printf("  Dashboard:   http://localhost:%d/dashboard\n", port)

	log.Fatal(http.ListenAndServe(addr, NewRouter(state)))
}
