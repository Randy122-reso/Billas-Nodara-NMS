// Billas Go v1.0 — JS wifi.js untuk captive portal RTRWNET (Modul 5).
(function () {
  "use strict";
  document.addEventListener("DOMContentLoaded", function () {
    // Token captive disisipkan ke form order oleh server; JS hanya memastikan
    // field terisi sebelum submit.
    var form = document.querySelector("form.wifi-order");
    if (form) {
      var tokenField = form.querySelector('input[name="session_token"]');
      var sessionToken = document.body.getAttribute("data-session-token") || "";
      if (tokenField && !tokenField.value && sessionToken) {
        tokenField.value = sessionToken;
      }
      form.addEventListener("submit", function (ev) {
        if (tokenField && !tokenField.value) {
          ev.preventDefault();
          alert("Session captive tidak valid, muat ulang halaman portal WiFi.");
        }
      });
    }
  });
})();
