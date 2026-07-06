# --- Stage 1: build ---
# This stage has the full Go toolchain, which is only needed to *compile* the
# program, not to *run* it. Using "AS builder" names this stage so the next
# stage can copy files out of it without carrying the whole toolchain along.
FROM golang:1.26 AS builder
WORKDIR /app
COPY . .
# CGO_ENABLED=0 forces a fully static binary (no dependency on C libraries on
# the final image) — that's what makes the tiny "scratch" image below possible.
RUN CGO_ENABLED=0 GOOS=linux go build -o ccs .

# --- Stage 2: run ---
# "scratch" is Docker's literal empty image: no OS, no shell, nothing.
# We can start from nothing because our binary is fully self-contained
# (static binary + templates/static files baked in via //go:embed in
# server.go) — it needs nothing else to run.
FROM scratch
COPY --from=builder /app/ccs /ccs
EXPOSE 8080
ENTRYPOINT ["/ccs"]
