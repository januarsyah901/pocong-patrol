"use strict";

const byId = (id) => document.getElementById(id);
const login = byId("login-form");
const filters = byId("filters");
const statusForm = byId("status-form");
const transitions = {
  baru: ["terverifikasi", "ditolak"],
  terverifikasi: ["diproses", "ditolak"],
  diproses: ["selesai", "ditolak"],
  selesai: ["dibuka_kembali"],
  dibuka_kembali: ["diproses", "terverifikasi"],
  ditolak: [],
};
const labels = {
  lampu_jalan: "Lampu jalan", jalan_rusak: "Jalan rusak", drainase: "Drainase",
  infrastruktur_lain: "Infrastruktur lain",
  baru: "Baru", terverifikasi: "Terverifikasi", diproses: "Diproses",
  selesai: "Selesai", ditolak: "Ditolak", dibuka_kembali: "Dibuka kembali",
  rendah: "Rendah", sedang: "Sedang", tinggi: "Tinggi",
};
const pageSize = 25;
let offset = 0;
let appliedFilters = "";
let selectedId;
let session = 0;
let listRequest = 0;
let detailRequest = 0;
let statsRequest = 0;

const errorMessage = (message = "") => { byId("error").textContent = message; };
const date = (value) => new Date(value).toLocaleString("id-ID");

function showLogin() {
  session++;
  offset = 0;
  selectedId = undefined;
  login.reset();
  statusForm.reset();
  appliedFilters = "";
  byId("issues").replaceChildren();
  byId("stats-cards").replaceChildren();
  byId("reports").replaceChildren();
  byId("photos").replaceChildren();
  byId("events").replaceChildren();
  byId("issue-summary").textContent = "";
  byId("detail-title").textContent = "";
  byId("detail").hidden = true;
  byId("dashboard").hidden = true;
  byId("logout").hidden = true;
  byId("login").hidden = false;
}

async function request(path, options) {
  const currentSession = session;
  const response = await fetch("/api/admin" + path, options);
  if (currentSession !== session) return;
  if (response.status === 401 && path !== "/login") {
    showLogin();
    return;
  }
  if (response.status === 204) return;
  const data = await response.json();
  if (currentSession !== session) return;
  if (!response.ok) throw new Error(data.error?.message || "Permintaan gagal.");
  return data;
}

function jsonRequest(method, body) {
  return { method, headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) };
}

function element(tag, text) {
  const node = document.createElement(tag);
  node.textContent = text;
  return node;
}

for (const [name, values] of Object.entries({
  category: ["lampu_jalan", "jalan_rusak", "drainase", "infrastruktur_lain"],
  status: Object.keys(transitions),
  severity: ["rendah", "sedang", "tinggi"],
})) {
  filters.elements[name].append(...values.map((value) => new Option(labels[value], value)));
}

function statsCard(title, contents) {
  const card = document.createElement("div");
  card.className = "stats-card";
  card.append(element("h3", title), contents);
  return card;
}

function countList(counts) {
  const list = document.createElement("dl");
  for (const [key, count] of Object.entries(counts)) {
    const row = document.createElement("div");
    row.append(element("dt", labels[key]), element("dd", count));
    list.append(row);
  }
  return list;
}

async function loadStats() {
  const currentSession = session;
  const version = ++statsRequest;
  const message = byId("stats-message");
  const cards = byId("stats-cards");
  message.hidden = false;
  message.textContent = "Memuat ringkasan…";
  try {
    const stats = await PatrolAPI.stats();
    if (currentSession !== session || version !== statsRequest) return;
    const hours = stats.avg_resolution_hours.toLocaleString("id-ID", { maximumFractionDigits: 2 });
    cards.replaceChildren(
      statsCard("Total masalah", element("p", stats.total_issues)),
      statsCard("Rata-rata waktu penyelesaian", element("p", `${hours} jam`)),
      statsCard("Menurut status", countList(stats.by_status)),
      statsCard("Menurut kategori", countList(stats.by_category)),
    );
    message.hidden = true;
  } catch {
    if (currentSession !== session || version !== statsRequest) return;
    cards.replaceChildren();
    message.textContent = "Ringkasan masalah tidak dapat dimuat.";
  }
}

async function loadIssues() {
  const version = ++listRequest;
  const activeFilters = new URLSearchParams();
  for (const [key, value] of new FormData(filters)) {
    if (value) activeFilters.set(key, value);
  }
  const params = new URLSearchParams(activeFilters);
  params.set("limit", pageSize);
  params.set("offset", offset);
  const result = await request("/issues?" + params);
  if (!result || version !== listRequest) return;
  if (!result.items.length && offset && offset >= result.total) {
    offset = Math.max(0, Math.floor((result.total - 1) / pageSize) * pageSize);
    return loadIssues();
  }
  appliedFilters = activeFilters.toString();
  const openingDashboard = byId("dashboard").hidden;
  byId("login").hidden = true;
  byId("dashboard").hidden = false;
  byId("logout").hidden = false;
  byId("issues").replaceChildren(...result.items.map((issue) => {
    const row = document.createElement("tr");
    const ticket = element("button", issue.ticket_code);
    ticket.type = "button";
    ticket.addEventListener("click", () => run(() => loadDetail(issue.id)));
    row.insertCell().append(ticket);
    for (const value of [labels[issue.category], labels[issue.severity], labels[issue.status],
      issue.report_count, issue.age_hours.toLocaleString("id-ID", { maximumFractionDigits: 1 })]) {
      row.insertCell().textContent = value;
    }
    const review = row.insertCell();
    if (issue.needs_review) {
      const badge = element("span", "Perlu ditinjau");
      badge.className = "badge";
      review.append(badge);
    }
    return row;
  }));
  byId("page").textContent = result.items.length
    ? `${offset + 1}–${offset + result.items.length} dari ${result.total}`
    : "Tidak ada masalah.";
  byId("previous").disabled = offset === 0;
  byId("next").disabled = offset + pageSize >= result.total;
  if (openingDashboard) await loadStats();
}

function renderDetail(issue) {
  byId("detail").hidden = false;
  byId("detail-title").textContent = issue.ticket_code;
  byId("issue-summary").textContent = `${labels[issue.status]} · ${issue.location_label} · ${issue.summary}`;
  byId("issue-review").hidden = !issue.needs_review;
  statusForm.reset();
  const allowed = transitions[issue.status];
  statusForm.hidden = allowed.length === 0;
  byId("terminal").hidden = allowed.length > 0;
  statusForm.elements.status.replaceChildren(new Option("Pilih status", ""),
    ...allowed.map((status) => new Option(labels[status], status)));
  statusForm.elements.clear_needs_review.disabled = !issue.needs_review;

  byId("reports").replaceChildren(...issue.reports.map((report) => {
    const item = document.createElement("li");
    const message = element("p", report.raw_text || "Tanpa teks");
    message.className = "message";
    item.append(element("small", date(report.created_at) + (report.needs_review ? " · Perlu ditinjau" : "")), message);
    return item;
  }));
  byId("photos").replaceChildren(...issue.photos.map((url, index) => {
    const link = document.createElement("a");
    link.href = url;
    const photo = document.createElement("img");
    photo.src = url;
    photo.alt = `Foto laporan ${index + 1}`;
    photo.loading = "lazy";
    link.append(photo);
    return link;
  }));
  byId("events").replaceChildren(...issue.status_events.map((event) => {
    const transition = event.from_status
      ? `${labels[event.from_status]} → ${labels[event.to_status]}`
      : labels[event.to_status];
    const item = element("li", `${date(event.created_at)} · ${event.actor} · ${transition}`);
    if (event.note) item.append(element("p", event.note));
    return item;
  }));
}

async function loadDetail(id) {
  const version = ++detailRequest;
  const issue = await request("/issues/" + encodeURIComponent(id));
  if (!issue || version !== detailRequest) return;
  selectedId = id;
  renderDetail(issue);
  byId("detail-title").focus();
}

async function run(action) {
  errorMessage();
  try {
    await action();
  } catch (error) {
    errorMessage(error.message);
  }
}

function submit(form, action) {
  form.addEventListener("submit", (event) => {
    event.preventDefault();
    const button = form.querySelector("button[type=submit]");
    button.disabled = true;
    run(action).finally(() => { button.disabled = false; });
  });
}

submit(login, async () => {
  const credentials = Object.fromEntries(new FormData(login));
  const result = await request("/login", jsonRequest("POST", credentials));
  if (result) {
    login.reset();
    await loadIssues();
  }
});
submit(filters, async () => { offset = 0; await loadIssues(); });
submit(statusForm, async () => {
  const id = selectedId;
  const version = detailRequest;
  const issue = await request("/issues/" + encodeURIComponent(id) + "/status", jsonRequest("PATCH", {
    status: statusForm.elements.status.value,
    note: statusForm.elements.note.value || null,
    clear_needs_review: statusForm.elements.clear_needs_review.checked,
  }));
  if (!issue) return;
  if (version === detailRequest && selectedId === id) renderDetail(issue);
  await loadIssues();
  if (!byId("dashboard").hidden) await loadStats();
});
byId("export").addEventListener("click", () => {
  const link = document.createElement("a");
  link.href = "/api/admin/export.csv?" + appliedFilters;
  link.download = "pocong-patrol-issues.csv";
  link.click();
});
byId("previous").addEventListener("click", () => run(async () => {
  offset = Math.max(0, offset - pageSize);
  await loadIssues();
}));
byId("next").addEventListener("click", () => run(async () => { offset += pageSize; await loadIssues(); }));
byId("logout").addEventListener("click", () => run(async () => {
  const previousSession = session;
  await request("/logout", { method: "POST" });
  if (session === previousSession) showLogin();
}));
run(loadIssues);
