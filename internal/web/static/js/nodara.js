// nodara.js — Modul 11: polling snapshot untuk label basi + tautan SSE.
// Rumus status, denominator, suffix, dan kode tampil TIDAK diduplikasi di JS.
(function () {
  "use strict";
  var pollSec = 15;
  function csrf() {
    var el = document.querySelector('input[name="_csrf"]');
    return el ? el.value : "";
  }
  function fetchSnapshot() {
    fetch("/admin/nodara/snapshot", { headers: { "X-CSRF-Token": csrf() } })
      .then(function (r) { return r.json(); })
      .then(function (snap) {
        // Snapshot hanya dipakai untuk memperbarui status node di tabel
        // dashboard tanpa reload halaman (detail lengkap via reload).
        var rows = document.querySelectorAll("#nodara-node-rows tr");
        (snap.nodes || []).forEach(function (n, i) {
          if (rows[i]) {
            var cells = rows[i].children;
            if (cells[5]) cells[5].textContent = n.status + (n.kandidat ? " (kandidat)" : "") + (n.burst ? " · burst" : "");
            if (cells[6]) cells[6].textContent = n.eligible;
            if (cells[7]) cells[7].textContent = n.online;
            if (cells[8]) cells[8].textContent = n.offline;
            if (cells[9]) cells[9].textContent = n.persen_offline + "%";
            if (cells[10]) cells[10].textContent = n.certainty;
          }
        });
      })
      .catch(function () {});
  }
  var table = document.querySelector(".table-scroll table");
  if (table && document.getElementById("nodara-node-rows") === null) {
    var tb = table.querySelector("tbody");
    if (tb) tb.id = "nodara-node-rows";
  }
  setInterval(fetchSnapshot, pollSec * 1000);
})();
