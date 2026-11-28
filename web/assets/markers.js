(function () {
  "use strict";

  const statuses = {
    baru: { label: "Baru", color: "#93C5FD", symbol: '<circle cx="16" cy="21" r="2.5" fill="#0F172A"/>' },
    terverifikasi: { label: "Terverifikasi", color: "#86EFAC", symbol: '<path d="m12 21 3 3 5-6"/>' },
    diproses: { label: "Diproses", color: "#FACC15", symbol: '<path d="M12 18h8m-8 6h8m-7-6 6 6m0-6-6 6"/>' },
    selesai: { label: "Selesai", color: "#F8FAFC", symbol: '<rect x="13" y="18" width="6" height="6" fill="#0F172A"/>' },
    ditolak: { label: "Ditolak", color: "#FDA4AF", symbol: '<path d="m13 18 6 6m0-6-6 6"/>' },
    dibuka_kembali: { label: "Dibuka kembali", color: "#C4B5FD", symbol: '<path d="M12 20a4 4 0 1 1 3 5m-4-8 1 3 3-1"/>' },
  };

  function svg(status) {
    const { color, symbol } = statuses[status];
    return `<svg class="patrol-marker" viewBox="0 0 32 34" aria-hidden="true" focusable="false">
      <path d="M16 2l3 4c6 2 9 8 9 15l2 7-7-1-7 5-7-5-7 1 2-7c0-7 3-13 9-15z"
        fill="${color}" stroke="#0F172A" stroke-width="1.5" stroke-linejoin="round"/>
      <path d="M10 16c0-6 2-8 6-8s6 2 6 8z" fill="#0F172A"/>
      <path d="M13 13h1m4 0h1" stroke="#F8FAFC" stroke-width="1.5" stroke-linecap="round"/>
      <g fill="none" stroke="#0F172A" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">${symbol}</g>
    </svg>`;
  }

  function size(count) {
    return count >= 5 ? 44 : count >= 2 ? 36 : 30;
  }

  window.PatrolMarkers = { statuses, svg, size };
})();
