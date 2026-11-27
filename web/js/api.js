(function () {
  "use strict";

  async function get(path, params = {}, signal) {
    const query = new URLSearchParams();
    for (const [key, value] of Object.entries(params)) {
      if (value !== "" && value != null) query.set(key, value);
    }
    const response = await fetch(query.size ? `${path}?${query}` : path, { signal });
    if (!response.ok) throw new Error(`HTTP ${response.status}`);
    return response.json();
  }

  window.PatrolAPI = {
    issues: (filters, signal) => get("/api/issues", filters, signal),
    issue: (id, signal) => get(`/api/issues/${encodeURIComponent(id)}`, {}, signal),
    heatmap: (filters, signal) => get("/api/heatmap", filters, signal),
    stats: (signal) => get("/api/stats", {}, signal),
  };
})();
