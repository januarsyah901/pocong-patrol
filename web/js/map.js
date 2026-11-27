(function () {
  "use strict";

  const byId = (id) => document.getElementById(id);
  const message = byId("map-message");
  if (!window.L || !window.PatrolAPI) {
    message.textContent = "Peta tidak dapat dimuat.";
    return;
  }

  const statuses = {
    baru: ["Baru", "#174e83", "●"],
    terverifikasi: ["Terverifikasi", "#24623d", "✓"],
    diproses: ["Diproses", "#734f00", "▲"],
    selesai: ["Selesai", "#41454b", "■"],
    ditolak: ["Ditolak", "#922b38", "×"],
    dibuka_kembali: ["Dibuka kembali", "#5e4189", "↻"],
  };
  const filterKeys = ["category", "status", "severity"];
  const heatToggle = byId("heatmap");
  const drawer = byId("issue-drawer");
  const detailMessage = byId("detail-message");
  const detailContent = byId("issue-content");
  const dateFormat = new Intl.DateTimeFormat("id-ID", { dateStyle: "medium", timeStyle: "short" });

  function symbol([label, color, icon]) {
    return `<span class="marker-symbol" aria-hidden="true" style="--marker-color:${color}">${icon}</span>`;
  }

  for (const status of Object.values(statuses)) {
    const item = document.createElement("li");
    item.innerHTML = symbol(status);
    item.append(` ${status[0]}`);
    byId("status-legend").append(item);
  }

  const map = L.map("map", { maxBounds: [[-85, -180], [85, 180]], minZoom: 2 })
    .setView([-7.72, 110.38], 12);
  const osmCredit = '&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a>';
  const fallbackTiles = L.tileLayer("https://tile.openstreetmap.org/{z}/{x}/{y}.png", {
    attribution: osmCredit, maxZoom: 19, noWrap: true,
  });
  const tiles = L.tileLayer("https://{s}.basemaps.cartocdn.com/dark_all/{z}/{x}/{y}{r}.png", {
    attribution: `${osmCredit} &copy; <a href="https://carto.com/attributions">CARTO</a>`,
    maxZoom: 19, noWrap: true,
  });
  tiles.once("tileerror", () => {
    tiles.remove();
    fallbackTiles.addTo(map);
  });
  tiles.addTo(map);
  const markers = L.layerGroup().addTo(map);
  const heat = L.heatLayer ? L.heatLayer([], { radius: 24, blur: 18, maxZoom: 12 }) : null;
  if (!heat) {
    heatToggle.disabled = true;
    heatToggle.parentElement.title = "Peta kepadatan tidak dapat dimuat.";
  }

  function optionLabel(key, value) {
    const option = Array.from(byId(key).options).find((entry) => entry.value === value);
    return option ? option.textContent : value;
  }

  function appendText(parent, tag, text) {
    const element = document.createElement(tag);
    element.textContent = text;
    parent.append(element);
    return element;
  }

  let detailRequest;
  drawer.addEventListener("close", () => {
    if (!drawer.open) detailRequest?.abort();
  });

  async function openIssue(issue) {
    detailRequest?.abort();
    detailRequest = new AbortController();
    const { signal } = detailRequest;
    byId("detail-title").textContent = issue.ticket_code;
    detailContent.replaceChildren();
    detailMessage.textContent = "Memuat detail…";
    if (!drawer.open) drawer.showModal();
    try {
      const detail = await PatrolAPI.issue(issue.id, signal);
      if (signal.aborted) return;
      detailMessage.textContent = "";
      appendText(detailContent, "p", detail.summary);
      const fields = document.createElement("dl");
      for (const [label, value] of [
        ["Kategori", optionLabel("category", detail.category)],
        ["Status", optionLabel("status", detail.status)],
        ["Keparahan", optionLabel("severity", detail.severity)],
        ["Jumlah laporan", detail.report_count],
        ["Lokasi", detail.location_label],
        ["Tanggal laporan", dateFormat.format(new Date(detail.created_at))],
      ]) {
        appendText(fields, "dt", label);
        appendText(fields, "dd", value);
      }
      detailContent.append(fields);
      if (/^\/uploads\/[a-f0-9-]{36}\.(jpg|png|webp)$/.test(detail.photo_url)) {
        const photo = document.createElement("img");
        photo.alt = "Foto kondisi yang dilaporkan";
        photo.src = detail.photo_url;
        photo.addEventListener("error", () => photo.replaceWith("Foto tidak dapat dimuat."));
        detailContent.append(photo);
      }
      if (detail.timeline.length) {
        appendText(detailContent, "h3", "Riwayat status");
        const timeline = document.createElement("ol");
        for (const event of detail.timeline) {
          const status = optionLabel("status", event.to_status);
          const date = dateFormat.format(new Date(event.created_at));
          const item = appendText(timeline, "li", `${status} · ${date}`);
          if (event.note) appendText(item, "p", event.note);
        }
        detailContent.append(timeline);
      }
    } catch {
      if (!signal.aborted) detailMessage.textContent = "Detail laporan tidak dapat dimuat.";
    }
  }

  function addMarker(issue) {
    const status = statuses[issue.status];
    const size = issue.report_count >= 5 ? 36 : issue.report_count >= 2 ? 30 : 24;
    const label = `${issue.ticket_code}: ${status[0]}, ${issue.report_count} laporan`;
    const marker = L.marker([issue.lat, issue.lng], {
      icon: L.divIcon({ className: "", html: symbol(status), iconSize: [size, size] }),
      title: label,
    }).addTo(markers);
    marker.getElement().setAttribute("aria-label", label);
    marker.on("click", () => openIssue(issue));
  }

  function severityHeatPoints(items, status) {
    // The heatmap endpoint accepts bbox, category and status. A severity filter
    // instead uses the severity-filtered issue list for this viewport.
    const multiplier = { rendah: 1, sedang: 2, tinggi: 3.5 };
    const weighted = items
      .filter((issue) => status || !["selesai", "ditolak"].includes(issue.status))
      .map((issue) => ({ ...issue, raw: issue.report_count * multiplier[issue.severity] }));
    const max = weighted.reduce((highest, issue) => Math.max(highest, issue.raw), 0);
    return weighted.map((issue) => [issue.lat, issue.lng, Math.max(0.15, issue.raw / max)]);
  }

  let mapRequest;
  async function refresh() {
    mapRequest?.abort();
    mapRequest = new AbortController();
    const { signal } = mapRequest;
    const bounds = map.getBounds();
    const bbox = [
      Math.max(-180, bounds.getWest()), Math.max(-90, bounds.getSouth()),
      Math.min(180, bounds.getEast()), Math.min(90, bounds.getNorth()),
    ].join(",");
    const [category, status, severity] = filterKeys.map((key) => byId(key).value);
    const showHeat = heat && heatToggle.checked;
    if (!showHeat) heat?.remove();
    try {
      const [{ items }, heatData] = await Promise.all([
        PatrolAPI.issues({ bbox, category, status, severity, limit: 500 }, signal),
        showHeat && !severity ? PatrolAPI.heatmap({ bbox, category, status }, signal) : null,
      ]);
      if (signal.aborted) return;
      markers.clearLayers();
      items.forEach(addMarker);
      if (showHeat) {
        const points = heatData
          ? heatData.points.map(({ lat, lng, weight }) => [lat, lng, weight])
          : severityHeatPoints(items, status);
        heat.setLatLngs(points).addTo(map);
      }
      message.textContent = items.length ? "" : "Tidak ada laporan di area ini.";
    } catch {
      if (signal.aborted) return;
      markers.clearLayers();
      heat?.remove();
      message.textContent = "Laporan peta tidak dapat dimuat.";
    }
  }

  map.on("moveend", refresh);
  for (const id of [...filterKeys, "heatmap"]) byId(id).addEventListener("change", refresh);
  refresh();
})();
