// This file only does two things: (1) poll /api/stats every couple of
// seconds so the numbers and recent-events table stay fresh without a page
// reload, and (2) wire up the "Simulate" and "Export" buttons to call their
// respective API endpoints and show the result. No frameworks, no build
// step — just fetch() and plain DOM updates, which is all a page this small
// needs.

function formatTimestamp(isoString) {
  // Convert e.g. "2026-07-06T15:30:00.123456789Z" into something readable,
  // without needing a date-formatting library.
  return new Date(isoString).toLocaleString();
}

function renderRecentEvents(events) {
  const tbody = document.querySelector("#recent-events tbody");
  tbody.innerHTML = "";
  for (const event of events) {
    const row = document.createElement("tr");
    row.innerHTML = `
      <td>${event.id}</td>
      <td>${formatTimestamp(event.timestamp)}</td>
      <td>${event.decision}</td>
      <td>${event.source}</td>
      <td>${event.visitor_id}</td>
    `;
    tbody.appendChild(row);
  }
}

async function refreshStats() {
  const response = await fetch("/api/stats");
  if (!response.ok) return;
  const data = await response.json();

  document.getElementById("stat-total").textContent = data.total;
  document.getElementById("stat-accepted").textContent = data.accepted;
  document.getElementById("stat-rejected").textContent = data.rejected;
  renderRecentEvents(data.recent_events);
}

document.getElementById("simulate-form").addEventListener("submit", async (event) => {
  event.preventDefault();

  const n = document.getElementById("simulate-n").value;
  const ratio = document.getElementById("simulate-ratio").value;
  const resultEl = document.getElementById("simulate-result");

  resultEl.textContent = `Simulating ${n} users...`;

  const response = await fetch("/api/simulate", {
    method: "POST",
    headers: { "Content-Type": "application/x-www-form-urlencoded" },
    body: new URLSearchParams({ n, ratio }),
  });

  if (!response.ok) {
    resultEl.textContent = `Simulation failed: ${await response.text()}`;
    return;
  }

  const summary = await response.json();
  resultEl.textContent =
    `Done: ${summary.accepted} accepted, ${summary.rejected} rejected, ` +
    `took ${summary.duration_ms}ms, arrival spread ${summary.spread_ms}ms.`;

  await refreshStats();
});

document.getElementById("export-btn").addEventListener("click", async () => {
  const resultEl = document.getElementById("export-result");
  resultEl.textContent = "Writing files...";

  const response = await fetch("/api/export", { method: "POST" });
  if (!response.ok) {
    resultEl.textContent = `Export failed: ${await response.text()}`;
    return;
  }

  const { json_url, csv_url } = await response.json();
  resultEl.innerHTML =
    `Saved: <a href="${json_url}" download>events.json</a> &middot; ` +
    `<a href="${csv_url}" download>events.csv</a>`;
});

// "Reset test data" wipes every recorded event on the server (see
// handleAPIReset in server.go) so you can start a clean simulation run.
// confirm() pops up the browser's built-in yes/no dialog — a simple guard
// against clicking this by accident, since it can't be undone.
document.getElementById("reset-btn").addEventListener("click", async () => {
  if (!confirm("Clear all recorded events? This cannot be undone.")) return;

  const response = await fetch("/api/reset", { method: "POST" });
  if (!response.ok) {
    alert(`Reset failed: ${await response.text()}`);
    return;
  }

  document.getElementById("simulate-result").textContent = "";
  document.getElementById("export-result").textContent = "";
  await refreshStats();
});

refreshStats();
setInterval(refreshStats, 2000);
