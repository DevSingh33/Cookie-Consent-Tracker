# Beginner's Guide to This Project

This document exists because you said you're new to **both** backend
development and Go. It starts from first principles (what even is a
"backend"?), then explains every tool this project uses and why it was
chosen over the alternatives, then walks through the Go concepts that show
up in the code — tied to the actual files in this repo, not generic
tutorials. Read it alongside the code, not instead of it.

---

## 1. What this project is

A cookie-consent banner (Accept/Reject) served by a Go backend. Every
decision — whether a real person clicked it, or a simulated "visitor" made
during a load test — gets recorded safely, even when thousands of decisions
happen in the same instant. The results can be exported to JSON/CSV, and the
whole test/simulation can be reset back to zero from the dashboard.

The three things being demonstrated are:
1. A working HTTP backend with real cookies (`Set-Cookie` / reading cookies back).
2. Safe handling of many things happening **concurrently** — which is the
   specific reason this had to be Go rather than, say, a simple PHP script.
3. A small but complete "product loop": run a test, look at the numbers,
   export them, reset, run again.

## 2. Absolute basics: what is a "backend," anyway?

Skip this section if you already know client/server/HTTP — it's here purely
because you said backend dev itself, not just Go, is new to you.

- **Client and server.** Your web browser is a *client*. It doesn't have the
  data or the logic — it asks for it. This Go program is the *server*: a
  long-running process that sits and waits for clients to ask it for
  something, then answers. "Backend" just means "the server-side code," as
  opposed to "frontend" (the code that runs inside the browser — here, that's
  the small amount of JavaScript in `static/dashboard.js`).
- **A request/response cycle.** Every single thing that happens on the web
  is: a client sends an HTTP *request* (e.g. "GET me the page at `/`"), the
  server runs some code, and sends back an HTTP *response* (a status code
  like `200 OK`, plus a body — HTML, JSON, whatever was asked for). In this
  project, every function in `server.go` named `handleXxx` is the code that
  runs for one specific kind of request. Nothing happens on the server
  *except* in reaction to a request — there's no background "thinking" going
  on between requests (aside from the goroutines spawned during a
  simulation, which are still just code running *because of* a request that
  asked for a simulation to happen).
- **A port and "localhost."** A server needs an address to be reachable at.
  `localhost` means "this same machine" (as opposed to some address out on
  the internet), and `:8080` is the *port* — think of the machine as a
  building and the port as a specific door number. `go run .` starts this
  program listening on door `8080`, so `http://localhost:8080/` means "ask
  the server listening on this machine's port 8080 for its `/` page."
  Different programs can run on the same machine at once as long as they use
  different port numbers.
- **HTTP methods.** `GET` means "give me this," used for pages/data you're
  just reading. `POST` means "here's some data, please act on it" — used
  here for clicking Accept/Reject, running a simulation, or resetting data,
  because all of those *change* something on the server rather than just
  reading it.
- **JSON.** A plain-text way to represent structured data (numbers, strings,
  nested objects/lists) that both humans and programs can read. This
  project's `/api/*` routes reply in JSON instead of HTML because
  `dashboard.js` needs to read the numbers back out programmatically, not
  display a whole new page.
- **A cookie.** A small piece of text the server asks the browser to
  remember and automatically send back on every future request to this site.
  It's how a stateless request/response cycle (the server doesn't inherently
  "remember" you between requests) can still feel like it recognizes a
  returning visitor. Full details in §8.

If those five bullets make sense, you already have enough backend background
to follow everything else in this file.

## 3. Why does a separate GUIDE.md exist, and what were the alternatives?

This is a fair question to ask about any project — a written guide is extra
effort to create and to keep in sync with the code, so it should earn its
place. Options that were considered:

| Approach | Why it wasn't enough on its own here |
|---|---|
| **Code comments only, no separate doc** | Comments are great for "why this line, right here" but bad for "why does this whole *file* exist," "what's the alternative architecture," or "here's the mental model before you read any code at all." Those need room to breathe that a comment squeezed between two lines of Go doesn't have. |
| **README.md only** | A README's job is "how do I run this" — quick-start info for someone who may never open the code. Cramming a full concurrency/HTTP/templating tutorial into it would bury the quick-start info a returning user actually wants. |
| **A wiki / Notion doc / Google Doc** | Lives outside the repository, so it silently goes stale the moment the code changes and nobody's watching that external doc. Also requires an account/login and isn't available if you just clone the repo and go offline. |
| **Generated API docs (`godoc`/pkg.go.dev-style)** | These are excellent for documenting a *library's* exported functions and types, but this project is an executable program (`package main`), not a library other code imports — and generated docs can't explain *why* a design choice was made, only *what* a function's signature is. |
| **A video walkthrough** | Not searchable, not diffable in git, can't be quoted alongside a specific line of code, and goes stale the instant the code changes with no easy way to patch just the affected minute. |
| **A standalone Markdown guide checked into the repo (chosen)** | Versioned in git right alongside the code it explains (so it can be updated in the same commit as a code change), readable with zero tooling (any text editor, or GitHub's own renderer), works fully offline, and — because it's just a file — an AI assistant or future contributor can read the whole thing in one shot the same way they'd read a source file. |

The trade-off accepted: a Markdown guide can still drift out of date if code
changes and this file isn't updated alongside it (unlike, say, doc comments
that live in the same file as the code). The mitigation is discipline, not
tooling — whenever a feature changes, update this file in the same change.

## 4. Project layout tour — what each file is, and why it's separate

```
main.go        entry point — decides "run headless simulation" vs "start web server"
consent.go     the data: what a ConsentEvent is, and the thread-safe Store that holds them
simulate.go    RunSimulation() — spins up N fake visitors concurrently
export.go      writes the recorded events to output/events.json and .csv
server.go      all the HTTP routes and handlers, cookie logic, template rendering
templates/     the two HTML pages (consent banner, dashboard)
static/        CSS and the dashboard's JavaScript (polling + button clicks)
output/        where events.json/events.csv land when you export
```

Every `.go` file declares `package main` and sits in the project root —
there's no `internal/`, `pkg/`, or `cmd/` folder. Larger Go projects often
use that layered structure, but for a project this size it would only add
navigation overhead. Flat is a legitimate, common choice for small programs.
Here's *why* each file is its own file, and what the alternative would have
looked like:

- **`main.go`** — Go requires exactly one `func main()` as the program's
  entry point, but nothing requires that function to contain all the logic.
  It's kept to "read flags, then delegate" on purpose: it's the first file a
  new reader (or a future you) opens, and it should read like a table of
  contents, not like the whole book. *Alternative:* put the CLI-vs-server
  branching logic and even the HTTP server startup directly in `server.go`
  or one giant file. Rejected because then the one place that answers "how
  does this program actually start?" would be buried in the middle of
  unrelated HTTP handler code.
- **`consent.go`** — holds the domain model (`ConsentEvent`, `Stats`) and the
  only place shared data is stored and locked (`Store`, `MemoryStore`). This
  is deliberately separated from `server.go` and `simulate.go` so that
  *neither* of those two files needs to know anything about mutexes or
  slices — they just call methods on a `Store`. *Alternative:* let
  `server.go` and `simulate.go` each keep their own local slice/mutex.
  Rejected immediately — that would mean two independent, uncoordinated
  copies of "the data," which defeats the entire point of recording events
  safely.
- **`simulate.go`** — isolated specifically so all the concurrency-specific
  code (goroutines, `sync.WaitGroup`, the tally mutex, `math/rand`) lives in
  exactly one place, callable identically from a CLI flag and an HTTP
  button. *Alternative:* inline the simulation loop directly inside
  `server.go`'s `/api/simulate` handler, and duplicate a slightly different
  version inside `main.go` for the CLI. Rejected because then there'd be two
  copies of the trickiest code in the project to keep in sync — and two
  places a concurrency bug could hide instead of one. See §14, "two doors,
  one function."
- **`export.go`** — writing to disk (JSON/CSV) is a distinct responsibility
  from *collecting* the data (`consent.go`) or *serving* it over HTTP
  (`server.go`). Keeping it separate means you could delete this whole file
  and the rest of the program would still compile and run fine (just without
  the export buttons/flag working) — a decent litmus test for whether a
  responsibility deserves its own file. *Alternative:* fold `WriteJSON`/
  `WriteCSV` into `server.go` next to `handleAPIExport`. Rejected because
  `main.go`'s headless CLI mode also needs to call `ExportAll` — putting it
  in `server.go` would create an odd dependency of "CLI logic depends on the
  web-server file" for a feature that has nothing to do with HTTP.
- **`server.go`** — everything HTTP-shaped: routing, handlers, cookies,
  template rendering. This is the biggest file by design, because "handle
  incoming web requests" is the single largest responsibility in the
  project. *Alternative:* split it further into `routes.go` (just the
  `NewRouter` function) and `handlers.go` (the `handleXxx` functions), which
  is a common pattern in larger Go web projects. Not done here because at
  ~10 handlers, one file is still easy to scroll through; that split starts
  paying for itself once a project has dozens of routes.
- **`templates/`, `static/`** — HTML and CSS/JS are a genuinely different
  *language* than Go, so giving them their own folder (rather than, say,
  building HTML strings inside Go code with `fmt.Sprintf`) keeps each
  language's syntax highlighting, tooling, and mental model intact.
  `//go:embed` (see §12) is what turns these plain folders into part of the
  compiled binary at build time.
- **`output/`** — the *only* folder in this repo that the program writes to
  at runtime rather than reads from. Separating "things checked into git"
  from "things generated when you run this" is why it's listed in
  `.gitignore` — generated files don't belong in version control since
  they're fully reproducible from the code.

## 5. Why Go, and why no frameworks?

The assignment required Go specifically, but it's also a *good* choice here:
Go's goroutines make "spin up 1000 concurrent visitors" almost trivial, and
its standard library already includes everything else this project needs.

This project uses **zero third-party packages** — check `go.mod`, there's no
`require` block. Everywhere a popular library might normally show up, the
standard library already covers it:

| Need | This project uses | Popular alternative | Why stdlib was enough here |
|---|---|---|---|
| HTTP routing | `net/http`'s `http.ServeMux` | [Gin](https://gin-gonic.com), [Echo](https://echo.labstack.com) | Since Go 1.22, `ServeMux` supports method + path-pattern routes (`"GET /dashboard"`) directly — the main reason people reached for Gin/Echo (nicer routing syntax) is largely solved now. Frameworks add more features (middleware chains, binding helpers) that this project doesn't need. |
| HTML rendering | `html/template` | React/Vue + a build step | No client-side framework needed for two mostly-static pages; `html/template` also auto-escapes values to prevent XSS, which a hand-rolled string-concatenation approach would not. |
| Storage | An in-memory `Store` (see §6) | SQLite, Postgres | The assignment doesn't require surviving a restart; keeping it in memory avoids setting up a database for a demo. The `Store` interface means swapping in a real database later is additive, not a rewrite. |

## 6. The domain model and the `Store` interface (`consent.go`)

A **struct** in Go is just a named bundle of fields. `ConsentEvent` is the
struct that represents one recorded decision:

```go
type ConsentEvent struct {
    ID          int
    Timestamp   time.Time
    Decision    string
    Source      string
    VisitorID   string
    CookieValue string
}
```

The backtick-quoted text after each field (e.g. `` `json:"id"` ``) is a
**struct tag** — metadata that `encoding/json` reads to decide what key name
to use when converting this struct to/from JSON. Without it, Go would
default to the field's exact name (`ID` instead of `id`).

An **interface** in Go is a set of method signatures with no implementation —
a contract. `Store` says "anything that can `RecordEvent`, report `Stats`,
list events, and `Reset`, counts as a Store," without saying *how*:

```go
type Store interface {
    RecordEvent(decision, source, visitorID, cookieValue string) ConsentEvent
    Stats() Stats
    RecentEvents(limit int) []ConsentEvent
    AllEvents() []ConsentEvent
    Reset()
}
```

`MemoryStore` is the one implementation in this project (an in-memory slice
protected by a mutex — see §7). Because every other file talks to the
`Store` *interface* and never to `MemoryStore` directly, you could write a
second implementation — say, `SQLiteStore` — and nothing in `server.go`,
`simulate.go`, or `export.go` would need to change. That's the practical
benefit of an interface: it's a seam for future substitution, not just extra
ceremony.

`Reset()` is the newest addition: it's what the dashboard's "Reset test
data" button ultimately calls (via `POST /api/reset` → `handleAPIReset` in
`server.go` → `Store.Reset()`). It sets the internal slice back to `nil` and
both counters back to `0`, under the same mutex every other method uses —
from the rest of the program's point of view, the store afterward looks
exactly like it did the instant the program started.

**Alternative considered:** skip the interface, just use `*MemoryStore`
everywhere. This would be slightly less code, and would be a totally
reasonable choice for a project this size. The interface is here because you
specifically wanted room to grow toward much larger scale later without a
rewrite — it's a small amount of extra structure bought for real
optionality, not speculative gold-plating.

## 7. Concurrency deep-dive: goroutines, mutexes, wait groups

This is the part of the project that's actually testing Go-specific
knowledge, so it's worth understanding properly.

**Goroutine** — a lightweight, independently-scheduled function call. You
start one with the `go` keyword: `go doSomething()` returns immediately, and
`doSomething` runs concurrently. Go's runtime can juggle hundreds of
thousands of these on a single machine because each one only costs a few
kilobytes of stack space, versus megabytes for an OS thread.

In `simulate.go`, `RunSimulation` starts one goroutine per simulated visitor:

```go
for i := 0; i < cfg.NumUsers; i++ {
    wg.Add(1)
    go func(i int) {
        defer wg.Done()
        // ...decide accept/reject, then store.RecordEvent(...)
    }(i)
}
```

**Why pass `i` as a parameter to the closure**, instead of just using the
loop's `i` directly inside? Historically (before Go 1.22), all iterations of
a `for` loop shared the *same* variable `i`, so goroutines that captured it
directly could all see whatever the final value happened to be by the time
they actually ran — a classic, confusing bug. Go 1.22 changed the language so
each iteration gets its own `i` automatically, but explicitly passing it in
as a parameter still makes the intent obvious to a reader and works
correctly on any Go version, so it's good habit regardless.

**`sync.WaitGroup`** — a counter for "how many goroutines are still running."
`wg.Add(1)` before starting one, `wg.Done()` when it finishes (via `defer`,
so it runs even if something inside panics), and `wg.Wait()` blocks until the
count returns to zero. This is how `RunSimulation` knows all 1000 (or a
million) goroutines have actually finished before it computes and returns a
summary.

**`sync.Mutex`** ("mutual exclusion lock") — ensures only one goroutine at a
time can execute a given block of code. `MemoryStore.RecordEvent` in
`consent.go` locks before touching `s.events`, and unlocks (via `defer
s.mu.Unlock()`) when done:

```go
func (s *MemoryStore) RecordEvent(...) ConsentEvent {
    s.mu.Lock()
    defer s.mu.Unlock()
    // ...append to s.events, bump counters...
}
```

Without this lock, two goroutines calling `RecordEvent` at the same
nanosecond could both read `len(s.events)` before either has appended,
assign the same ID to two different events, and in the worst case corrupt
the underlying array as they both try to grow the slice at once. This isn't
theoretical — run `go run -race . --simulate=1000` after temporarily removing
the lock, and Go's race detector will flag exactly this.

**Why a mutex instead of a channel + collector goroutine** (another common Go
concurrency pattern, where workers send results down a channel to one
goroutine that owns the data)? Both are valid. A mutex was chosen here
because the critical section is tiny (append + a couple of counter bumps),
so lock contention is negligible even with a million callers, and it avoids
introducing channels, `select`, and a "does the channel need closing?"
question — one fewer concept for a first Go project. If this evolved into a
system with truly heavy per-event processing (e.g. writing each event to a
network call), a channel-based worker pool would become the better choice.

**The "don't leak the internal slice" bug** — `RecentEvents` and `AllEvents`
both build a **copy** of the events slice before returning it:

```go
recent := make([]ConsentEvent, len(s.events)-start)
copy(recent, s.events[start:])
```

If they instead returned `s.events[start:]` directly, that returned slice
would still point at the *same underlying array* as `s.events`. The lock has
already been released by the time the caller uses that slice, so a
simulation running concurrently could append new events and mutate the array
out from under the caller — a data race that's easy to miss because it often
"happens to work" in testing and then fails unpredictably later. Copying
guarantees the caller has an independent snapshot.

**Why `Reset()` sets the slice to `nil` instead of `s.events[:0]`** — both
give you a slice of length 0, so either would work correctness-wise. `nil`
was chosen because it also drops the reference to the old underlying array,
letting Go's garbage collector reclaim that memory. `events[:0]` keeps the
old (possibly huge, after a million-user simulation) backing array alive in
memory, just hidden behind a zero length — a subtle way to "leak" memory
that a reset is specifically supposed to free.

## 8. Real cookies 101 (`server.go`)

A cookie is just an HTTP header. When the server wants to set one, it sends:

```
Set-Cookie: consent_choice=accepted; Path=/; Max-Age=2592000
```

In Go, you don't build that string by hand — you fill in an `http.Cookie`
struct and call `http.SetCookie`:

```go
http.SetCookie(w, &http.Cookie{
    Name:   "consent_choice",
    Value:  decision,
    Path:   "/",
    MaxAge: 30 * 24 * 60 * 60, // seconds
})
```

- **`Path: "/"`** means the cookie is sent back on every path on this site,
  not just the page that set it.
- **`MaxAge`** is in seconds; the browser deletes the cookie once it expires.
  Setting `MaxAge: -1` (as `handleConsentReset` does) tells the browser to
  delete the cookie immediately.
- **`HttpOnly`** (not set here, so it defaults to `false`) would prevent
  JavaScript from reading the cookie via `document.cookie`. Real
  authentication/session cookies almost always set `HttpOnly: true` as a
  defense against XSS attacks stealing them. It's left off here specifically
  so you can inspect the cookie's value in the browser console during a demo
  — worth turning on if this ever handled anything sensitive.

Reading a cookie back is just as direct: `r.Cookie("consent_choice")` returns
the cookie if present, or an error if it isn't — which is exactly how
`handleIndex` decides whether to show the banner or the "already responded"
message.

Note that `/api/reset` (the dashboard's data reset) and `/consent/reset`
(the banner's cookie reset) are two entirely separate things: the former
clears the *server's recorded event log*, the latter clears *your browser's
cookie* so the banner shows again. Clicking one doesn't affect the other —
worth knowing so a demo doesn't get confusing.

## 9. Randomness with `math/rand` (`simulate.go`)

Each simulated visitor decides Accept vs. Reject with:

```go
if rand.Float64() < cfg.AcceptRatio {
    decision = DecisionAccepted
}
```

`rand.Float64()` returns a value in `[0.0, 1.0)`. If `AcceptRatio` is `0.8`,
roughly 80% of calls will land below it — a standard way to get a weighted
random outcome without needing a statistics library.

**A question a beginner would reasonably ask: is this safe to call from
1000 goroutines at once?** Yes — the package-level functions in `math/rand`
(as opposed to creating your own `rand.New(...)` source) share a single
internal generator that's protected by its own lock internally. You don't
need to create a separate random source per goroutine for correctness; this
project relies on that documented guarantee rather than reinventing it.

(Note: `math/rand`, not `crypto/rand`, is the right choice here.
`crypto/rand` is for security-sensitive randomness like generating tokens or
keys, and is slower and more awkward to use for "pick a float between 0 and
1." Simulating fake user behavior isn't a security context.)

## 10. HTTP handlers and `ServeMux` (`server.go`)

Go's `net/http` package models a web server as a set of routes, each mapped
to a function with the signature `func(http.ResponseWriter, *http.Request)`.
`http.ServeMux` is the router that matches an incoming request to the right
function:

```go
mux.HandleFunc("GET /dashboard", state.handleDashboard)
mux.HandleFunc("POST /api/reset", state.handleAPIReset)
```

`state.handleDashboard` is a **method** (a function attached to the
`*AppState` type) rather than a free-standing function, specifically so it
can reach `state.Store` and `state.Templates` without those being global
variables. This is Go's normal way of giving a handler access to shared
dependencies.

`w http.ResponseWriter` is how a handler writes the response (headers, body,
status code); `r *http.Request` is how it reads the incoming request
(headers, form fields, cookies, URL).

`handleAPIReset` is a good small example of the pattern used throughout this
file: read nothing from the request (a reset needs no input), call exactly
one method on the store (`s.Store.Reset()`), then respond with the
now-empty stats as JSON so the caller (here, `dashboard.js`) doesn't need a
second round-trip to know the reset worked.

## 11. Templates with `html/template` (`templates/*.html`)

`{{.Stats.Total}}` in `dashboard.html` is a template action: it gets replaced
with the `Total` field of whatever struct was passed to
`ExecuteTemplate(w, "dashboard.html", data)`. `{{if .Responded}} ... {{else}}
... {{end}}` is a conditional; `{{range .Recent}} ... {{end}}` loops over a
slice.

Specifically **`html/template`** (not the more generic `text/template`) is
used because it understands HTML context and automatically escapes values —
e.g., if a `VisitorID` ever contained `<script>`, `html/template` renders it
as harmless text instead of letting it execute. This matters any time you're
putting values that could contain user input into an HTML page — it's a real
security feature, not boilerplate.

**Alternative considered:** a JavaScript frontend framework (React, Vue).
Rejected because these two pages are almost entirely static markup with a
couple of dynamic values — pulling in a build toolchain (npm, bundlers) would
add real complexity for no real benefit at this scale.

## 12. `embed.FS` — a single-binary deploy (`server.go`, `main.go`)

```go
//go:embed templates/*.html
var templateFS embed.FS
```

This directive tells the Go compiler to bake the contents of `templates/` and
`static/` directly into the compiled binary. The practical benefit: `go
build` produces one file that you can copy anywhere and run — you don't have
to also copy the `templates/`/`static/` folders alongside it, and the
program doesn't care what directory it's launched from. For a project you
want to hand to someone else to run, this removes a common source of "it
works on my machine" confusion.

**Alternative considered:** read templates/static files from disk at
runtime with `os.ReadFile`/`http.Dir`, the way `output/` is served. This is
simpler to hot-reload during development (no restart needed to see an HTML
change) but means the folders must travel with the binary and be found at
the right relative path wherever it's run — a common source of "works on my
machine, not on the server" bugs. `output/` *has* to use this approach
instead of embedding, since those files don't exist until the program has
already run.

The trade-off: while you're actively editing an HTML/CSS/JS file, you need to
restart the program (`go run .` again) to see the change, since the old
version is compiled into the binary already running. For a project this
small that's a non-issue.

## 13. The live dashboard: polling vs. WebSockets/SSE (`static/dashboard.js`)

The dashboard updates itself by calling `fetch("/api/stats")` every 2 seconds
(`setInterval(refreshStats, 2000)`) and rewriting the relevant parts of the
page. This is called **polling**.

**Alternatives:** WebSockets (a persistent two-way connection) or
Server-Sent Events (a one-way stream from server to browser) would let the
server *push* updates the instant something changes, instead of the browser
asking repeatedly. They're the right tool for something like a chat app or a
stock ticker needing sub-second updates. For a dashboard where "updated
within 2 seconds" is completely fine, polling is simpler to implement,
simpler to reason about, and doesn't require managing a long-lived
connection — a good trade for a first project.

The "Reset test data" button doesn't wait for the next poll — it calls
`refreshStats()` itself immediately after the reset request succeeds, so the
dashboard visibly zeroes out right away instead of up to 2 seconds later.

## 14. Two doors, one function (`main.go` + `server.go`)

Both the CLI flag and the dashboard's "Simulate" button ultimately call the
exact same function:

- `main.go`'s `runHeadlessSimulation` builds a `SimulationConfig` from
  `--simulate`/`--ratio` flags, then calls `RunSimulation(store, cfg)`.
- `server.go`'s `handleAPISimulate` builds the same `SimulationConfig` from
  parsed HTTP form fields, then calls the identical `RunSimulation(store,
  cfg)`.

Neither of those two call sites contains any goroutine, mutex, or random-number
logic — all of that lives exactly once, in `simulate.go`. This matters
because it means there's only one place that concurrency bug could ever
exist, and only one place to test it.

The reset feature deliberately does **not** follow this same "two doors"
pattern — there's no `--reset` CLI flag, only the dashboard button. That's a
judgment call, not an oversight: a headless CLI run starts from a fresh,
empty in-memory store every single time the program is launched (nothing
persists across restarts yet), so a CLI reset flag would have nothing to do.
Resetting only matters for the *long-running web server* case, where the
store accumulates data across many simulate/demo clicks in the same process.

## 15. Exporting with `encoding/json` and `encoding/csv` (`export.go`)

`json.MarshalIndent(payload, "", "  ")` converts a Go struct into
pretty-printed JSON text (the two-space indent argument is purely for human
readability — `json.Marshal` without indentation would work identically for
a program reading the file). `encoding/csv`'s `csv.NewWriter` handles all the
escaping rules for CSV (commas inside a field, quotes, etc.) that would be
easy to get subtly wrong writing CSV by hand with `fmt.Sprintf`.

**Why both formats?** JSON preserves structure and nests naturally (handy for
another program to consume, or to see the `summary` alongside the raw
`events`). CSV opens directly in Excel/Google Sheets/Numbers — useful if a
manager wants to eyeball or sort the data without any tooling. Producing
both costs almost nothing extra, so there was no reason to pick just one.

Note that exporting and resetting are independent: exporting *reads* the
store (`store.AllEvents()`, `store.Stats()`) without changing it, so you can
export, then reset, then run a fresh simulation, then export again — each
export captures a snapshot of whatever was in the store at that moment,
overwriting the previous `events.json`/`events.csv`.

## 16. Error handling idioms used in this project

Go doesn't have exceptions; functions that can fail return an `error` as
their last return value, and callers check it explicitly:

```go
if err := s.Templates.ExecuteTemplate(w, "index.html", data); err != nil {
    log.Printf("render index: %v", err)
    http.Error(w, "internal error", http.StatusInternalServerError)
}
```

The pattern throughout this codebase: **log the real error server-side**
(`log.Printf`, useful for you while debugging) **but send the client a
generic, safe message** (`http.Error(..., "internal error", ...)`) rather
than leaking internal details in the HTTP response. In `main.go`'s
`runHeadlessSimulation`, a failed export instead calls `log.Fatalf`, which
logs and exits — appropriate there because it's a one-shot CLI run with no
"client" to protect from internal details, and no reason to continue if the
one thing the command was asked to do (write the export) failed.

## 17. Core Go concepts reference

- **Package** — a folder of `.go` files that are compiled together, declared
  with `package name` at the top of each file. `package main` is special: it
  marks a program as directly runnable (needs a `func main()`), as opposed
  to a *library* package that other code would `import`.
- **Struct** — a bundle of named fields (`type ConsentEvent struct { ... }`).
- **Pointer receiver** (`func (s *MemoryStore) RecordEvent(...)`) — methods
  defined on `*MemoryStore` (a pointer) can modify the struct's fields;
  methods on plain `MemoryStore` would only see a copy. Since `RecordEvent`
  needs to actually change `s.events`, it must use a pointer receiver.
- **Slice** — a resizable view over an array (`[]ConsentEvent`). `append`
  adds to one, `copy` duplicates values from one slice into another.
- **`defer`** — schedules a call to run when the surrounding function
  returns, regardless of how it returns (normal return, or a panic). Used
  constantly for "unlock this mutex" / "close this file" right next to the
  line that acquired/opened it, so it's impossible to forget the cleanup.
- **JSON struct tags** — `` `json:"visitor_id"` `` controls the field name
  used by `encoding/json`; `,omitempty` (as on `CookieValue`) skips the field
  entirely in the output when it's empty.
- **Interface** — a contract of method signatures with no implementation
  (see `Store` in §6).
- **Closure** — a function literal (`func(i int) { ... }`) that "closes
  over" variables from the surrounding scope. The goroutines in
  `simulate.go` are closures that capture `store` and `t` (the tally) from
  `RunSimulation`'s scope.

## 18. Running, testing, and extending

- `go run .` — start the web server.
- `go run . --simulate=1000 --ratio=0.8` — headless simulation.
- `go build ./...` — compile everything without running it; catches type
  errors and typos.
- `go vet ./...` — a static checker that flags common mistakes (e.g.
  mismatched `Printf` format verbs) beyond what compilation alone catches.
- `go run -race . --simulate=1000` — runs with the data race detector
  enabled; a genuinely convincing way to demonstrate the mutex is doing its
  job (try temporarily deleting `s.mu.Lock()`/`Unlock()` in `consent.go` and
  re-running this to see it fail loudly).

## 19. Ideas for going further

- **Swap `MemoryStore` for a database** (e.g. SQLite via
  `database/sql` + a driver) behind the same `Store` interface — the rest of
  the codebase wouldn't need to change.
- **Scale toward millions of simulated users.** At that scale, real network
  calls per simulated visitor would hit OS limits (open file descriptors,
  ephemeral ports) long before Go's goroutines became the bottleneck — you'd
  want to simulate in-process (calling the recording logic directly, as this
  project already does) rather than over real sockets. You'd also want to
  replace the single mutex-protected slice with `sync/atomic` counters for
  aggregate stats, and stream detailed events to disk/a database as they
  happen instead of holding them all in memory before exporting.
- **Timestamp each export** (`events-20260706-153000.json`) instead of
  always overwriting `events.json`.
- **Persist across restarts**, so a reset could become optional/undoable
  (e.g. "archive current run" instead of permanently discarding it) rather
  than being the only way to clear an in-memory store that would otherwise
  vanish on its own the moment the process exits.
- **Add automated tests** with `go test`, e.g. a test that runs
  `RunSimulation` with a fixed ratio and asserts the accepted/rejected split
  is within a reasonable statistical range, or a test that calls `Reset()`
  and asserts `Stats()` comes back all-zero afterward.
