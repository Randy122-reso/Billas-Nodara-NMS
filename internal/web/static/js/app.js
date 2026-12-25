// Billas Go v1.0 — JS app.js: polling status, countdown, konfirmasi aksi
// berbahaya (kontrak 15.1). Rumus uang tidak diduplikasi di JS.
(function () {
  "use strict";

  // Polling status order: GET /api/pay/status/{orderId} tiap 3 detik,
  // berhenti saat status bukan pending (alur 14.1 langkah 2).
  window.billasPolling = function (orderId, kind) {
    var base = kind === "wifi" ? "/api/wifi/status/" : "/api/pay/status/";
    var el = document.getElementById("poll-status");
    if (!el || !orderId) return;
    var timer = null;
    var stopped = false;

    function stop() { stopped = true; if (timer) clearTimeout(timer); }

    function tick() {
      if (stopped) return;
      fetch(base + encodeURIComponent(orderId), { headers: { "Accept": "application/json" } })
        .then(function (res) {
          if (!res.ok) throw new Error("status " + res.status);
          return res.json();
        })
        .then(function (data) {
          if (data.status && data.status !== "pending") {
            stop();
            el.setAttribute("data-status", data.status);
            el.textContent = data.status === "paid" ? "Lunas" : ("Status: " + data.status);
            if (data.voucher_url) {
              window.location.href = data.voucher_url;
              return;
            }
            // Refresh halaman status (invoice paid dsb).
            window.location.reload();
            return;
          }
          timer = setTimeout(tick, 3000);
        })
        .catch(function () {
          // Jaringan gagal: coba lagi, jangan hentikan alur.
          timer = setTimeout(tick, 6000);
        });
    }
    tick();
  };

  // Countdown expire: data-attribute ISO "YYYY-MM-DD HH:MM:SS" (Asia/Jakarta, +07:00).
  window.billasCountdown = function () {
    var els = document.querySelectorAll("[data-expires-at]");
    els.forEach(function (el) {
      var raw = el.getAttribute("data-expires-at");
      if (!raw) return;
      var iso = raw.replace(" ", "T") + "+07:00";
      var target = new Date(iso).getTime();
      function render() {
        var diff = Math.floor((target - Date.now()) / 1000);
        if (diff <= 0) {
          el.textContent = "Kedaluwarsa";
          el.removeAttribute("data-live");
          window.clearInterval(iv);
          return;
        }
        var h = Math.floor(diff / 3600);
        var m = Math.floor((diff % 3600) / 60);
        var s = diff % 60;
        el.textContent = (h > 0 ? h + " jam " : "") + m + " menit " + s + " detik";
        el.setAttribute("data-live", String(diff));
      }
      render();
      var iv = window.setInterval(render, 1000);
    });
  };

  // Konfirmasi aksi berbahaya: form dengan data-confirm.
  document.addEventListener("submit", function (ev) {
    var form = ev.target;
    if (form && form.matches("form[data-confirm]")) {
      if (!window.confirm(form.getAttribute("data-confirm"))) {
        ev.preventDefault();
      }
    }
  });

  // Salin ke clipboard dengan fallback manual (kontrak 15.1: salin snippet
  // dan QR tidak bergantung secure context).
  window.billasCopy = function (btn) {
    var targetSel = btn.getAttribute("data-copy-target");
    if (!targetSel) return;
    var el = document.querySelector(targetSel);
    if (!el) return;
    var text = el.value || el.textContent || "";
    function manual() {
      if (el.select) { el.select(); }
      try { document.execCommand("copy"); } catch (e) { /* biarkan manual */ }
      btn.textContent = "Tersalin";
      setTimeout(function () { btn.textContent = "Salin"; }, 1500);
    }
    if (navigator.clipboard && window.isSecureContext) {
      navigator.clipboard.writeText(text).then(function () {
        btn.textContent = "Tersalin";
        setTimeout(function () { btn.textContent = "Salin"; }, 1500);
      }, manual);
    } else {
      manual();
    }
  };

  document.addEventListener("DOMContentLoaded", function () {
    window.billasCountdown();
    var pollEl = document.getElementById("poll-status");
    if (pollEl && pollEl.getAttribute("data-order-id")) {
      window.billasPolling(pollEl.getAttribute("data-order-id"), pollEl.getAttribute("data-kind"));
    }
  });
})();
