// burst.js — Modul 9 BurstCalc (Bab 15.1): JS mengirim input ke server dan
// menampilkan CalcResult. Rumus burst TIDAK diduplikasi di JavaScript.
(function () {
  "use strict";

  function csrfToken() {
    var el = document.querySelector('input[name="_csrf"]');
    return el ? el.value : "";
  }

  function apiJSON(url, opts) {
    opts = opts || {};
    opts.headers = opts.headers || {};
    opts.headers["Content-Type"] = "application/json";
    opts.headers["X-CSRF-Token"] = csrfToken();
    return fetch(url, opts).then(function (r) {
      return r.json().then(function (body) { return { ok: r.ok, status: r.status, body: body }; });
    });
  }

  function formToInput(form) {
    var f = new FormData(form);
    var num = function (k) { return parseInt(f.get(k, "0"), 10) || 0; };
    var str = function (k) { return (f.get(k) || "").toString(); };
    return {
      snippet_name: str("snippet_name"),
      service_type: str("service_type"),
      upload: { max_kbps: num("upload_max_kbps"), burst_ratio_pct: num("upload_burst_ratio_pct") },
      download: { max_kbps: num("download_max_kbps"), burst_ratio_pct: num("download_burst_ratio_pct") },
      threshold_pct: num("threshold_pct"),
      limit_at_pct: num("limit_at_pct"),
      burst_time_sec: num("burst_time_sec"),
      priority: num("priority"),
      username: str("username"),
      target_ipv4: str("target_ipv4"),
      queue_target: str("queue_target"),
      mac_address: str("mac_address"),
      dhcp_server: str("dhcp_server")
    };
  }

  var lastResult = null;
  var currentSnippetKind = "rate_limit";

  function fillDownloadInputs() {
    var form = document.getElementById("burst-calc-form");
    if (!form) return;
    var f = new FormData(form);
    ["snippet_name", "service_type", "upload_max_kbps", "upload_burst_ratio_pct",
     "download_max_kbps", "download_burst_ratio_pct", "threshold_pct", "limit_at_pct",
     "burst_time_sec", "priority", "username", "target_ipv4", "queue_target",
     "mac_address", "dhcp_server"].forEach(function (k) {
      var el = document.getElementById("dl-" + k);
      if (el) el.value = f.get(k, "") || "";
    });
  }

  function showResult(res) {
    lastResult = res;
    var box = document.getElementById("burst-result");
    box.style.display = "";
    document.getElementById("burst-rate-limit").textContent = res.rate_limit;
    var warn = document.getElementById("burst-warnings");
    warn.innerHTML = "";
    (res.warnings || []).forEach(function (w) {
      var p = document.createElement("p");
      p.className = "warn-box";
      p.textContent = w.code + ": " + w.message;
      warn.appendChild(p);
    });
    fillDownloadInputs();
    showSnippet(currentSnippetKind);
  }

  function showSnippet(kind) {
    currentSnippetKind = kind;
    var sk = document.getElementById("dl-snippet_kind");
    if (sk) sk.value = kind;
    var out = "";
    if (lastResult) {
      out = lastResult.snippets[kind] || "";
    }
    var ta = document.getElementById("burst-snippet");
    ta.value = out;
    if (!out && lastResult) {
      var miss = (lastResult.snippets.missing_fields || []);
      ta.value = miss.length ? "(Snippet kekurangan field: " + miss.join(", ") + ")" : "(Snippet kosong untuk jenis ini)";
    }
  }

  var calcForm = document.getElementById("burst-calc-form");
  if (calcForm) {
    calcForm.addEventListener("submit", function (ev) {
      ev.preventDefault();
      apiJSON("/admin/burst/calc", { method: "POST", body: JSON.stringify(formToInput(calcForm)) })
        .then(function (r) {
          if (!r.ok) { alert(r.body.message || "Hitung gagal"); return; }
          showResult(r.body);
        });
    });
    calcForm.addEventListener("change", function () { fillDownloadInputs(); });
  }

  var tabs = document.getElementById("burst-snippets");
  if (tabs) {
    tabs.addEventListener("click", function (ev) {
      var k = ev.target.getAttribute("data-tab");
      if (k) showSnippet(k);
    });
  }

  var presetForm = document.getElementById("burst-preset-save");
  if (presetForm) {
    presetForm.addEventListener("submit", function (ev) {
      ev.preventDefault();
      apiJSON("/admin/burst/presets", { method: "POST", body: JSON.stringify(formToInput(calcForm)) })
        .then(function (r) {
          alert(r.ok ? "Preset tersimpan" : (r.body.message || "Gagal simpan preset"));
          if (r.ok) location.reload();
        });
    });
  }

  var pkgForm = document.getElementById("burst-package-save");
  if (pkgForm) {
    pkgForm.addEventListener("submit", function (ev) {
      ev.preventDefault();
      var pid = pkgForm.getAttribute("data-package-id");
      var payload = { input: formToInput(calcForm), result_id: lastResult ? lastResult.result_id : "" };
      apiJSON("/admin/packages/" + pid + "/burst", { method: "POST", body: JSON.stringify(payload) })
        .then(function (r) {
          var st = document.getElementById("burst-package-status");
          st.textContent = r.ok ? "Tersimpan: " + r.body.rate_limit : (r.body.message || "Gagal");
        });
    });
  }

  var targetsForm = document.getElementById("burst-targets-form");
  if (targetsForm) {
    targetsForm.addEventListener("submit", function (ev) {
      ev.preventDefault();
      var f = new FormData(targetsForm);
      var rid = f.get("router_id"), kind = f.get("kind");
      fetch("/admin/burst/targets?router_id=" + encodeURIComponent(rid) + "&kind=" + encodeURIComponent(kind),
        { headers: { "X-CSRF-Token": csrfToken() } })
        .then(function (r) { return r.json(); })
        .then(function (body) {
          var tb = document.querySelector("#burst-targets-table tbody");
          tb.innerHTML = "";
          (body.targets || []).forEach(function (t) {
            var tr = document.createElement("tr");
            var cur = [];
            Object.keys(t.fields || {}).forEach(function (k) {
              if ((t.fields[k] || "") !== "") cur.push(k + "=" + t.fields[k]);
            });
            var status = t.disabled ? "disabled" : (t.dynamic ? "dinamis (tidak bisa apply)" : "existing");
            tr.innerHTML = "<td>" + t.routeros_id + "</td><td>" + t.name + "</td><td><code>" +
              cur.join("<br>") + "</code></td><td>" + status + "</td>";
            var td = document.createElement("td");
            if (!t.dynamic && !t.disabled) {
              var btn = document.createElement("button");
              btn.className = "btn small";
              btn.type = "button";
              btn.textContent = "Apply";
              btn.addEventListener("click", function () { openApplyModal(rid, kind, t); });
              td.appendChild(btn);
            }
            tr.appendChild(td);
            tb.appendChild(tr);
          });
        });
    });
  }

  function newRequestId() {
    return "srv-" + Date.now().toString(36) + "-" + Math.random().toString(36).slice(2, 10);
  }

  function openApplyModal(routerID, kind, target) {
    var modal = document.getElementById("burst-apply-modal");
    if (!modal || !lastResult) { alert("Hitung dulu di kalkulator."); return; }
    document.getElementById("burst-apply-target").textContent =
      "Router " + routerID + " · " + kind + " · " + target.name + " (" + target.routeros_id + ")";
    // Diff presentasi: nilai saat ini (mentah dari RouterOS) vs nilai baru
    // (kanonik hasil hitung server). Kebenaran kanonik diverifikasi server;
    // konflik 409 membawa diff terbaru dari server.
    var body = document.getElementById("burst-diff-body");
    body.innerHTML = "";
    var rows = [];
    if (kind === "queue") {
      var qf = lastResult.queue_fields || {};
      ["max-limit", "burst-limit", "burst-threshold", "burst-time", "limit-at", "priority"].forEach(function (k) {
        rows.push([k, (target.fields || {})[k] || "(kosong)", qf[k] || ""]);
      });
    } else {
      var cur = (target.fields || {})["rate-limit"] || "(kosong)";
      rows.push(["rate-limit", cur, lastResult.rate_limit]);
    }
    rows.forEach(function (r) {
      var tr = document.createElement("tr");
      tr.innerHTML = "<td>" + r[0] + "</td><td><code>" + r[1] + "</code></td><td><code>" + r[2] + "</code></td>";
      body.appendChild(tr);
    });
    document.getElementById("burst-diff-box").style.display = "";
    var form = document.getElementById("burst-apply-form");
    form.onsubmit = function (ev) {
      ev.preventDefault();
      var f = new FormData(form);
      var payload = {
        router_id: parseInt(routerID, 10),
        target_kind: kind,
        target_routeros_id: target.routeros_id,
        target_name: target.name,
        client_request_id: newRequestId(),
        expected_previous_fields: target.fields || {},
        input: formToInput(calcForm),
        result_id: lastResult.result_id,
        confirm_target_name: f.get("confirm_target_name"),
        admin_password: f.get("admin_password") || ""
      };
      apiJSON("/admin/burst/apply", { method: "POST", body: JSON.stringify(payload) })
        .then(function (r) {
          var pre = document.getElementById("burst-apply-result");
          pre.textContent = "HTTP " + r.status + "\n" + JSON.stringify(r.body, null, 2);
          if (r.status === 409) {
            var d = (r.body.diff || []);
            body.innerHTML = "";
            d.forEach(function (x) {
              var tr = document.createElement("tr");
              tr.innerHTML = "<td>" + x.field + "</td><td><code>" + x.before + "</code></td><td><code>" + x.after + "</code></td>";
              body.appendChild(tr);
            });
            document.getElementById("burst-diff-box").style.display = "";
          }
        });
    };
    modal.style.display = "";
  }

  // Restore dari journal lengkap.
  document.querySelectorAll(".burst-restore-form").forEach(function (form) {
    form.addEventListener("submit", function (ev) {
      ev.preventDefault();
      var f = new FormData(form);
      var jid = form.getAttribute("data-journal-id");
      var payload = {
        client_request_id: newRequestId(),
        confirm_target_name: f.get("confirm_target_name"),
        admin_password: ""
      };
      apiJSON("/admin/burst/restore/" + jid, { method: "POST", body: JSON.stringify(payload) })
        .then(function (r) {
          var st = form.querySelector(".burst-restore-status");
          st.textContent = "HTTP " + r.status + " " + (r.body.message || r.body.status || "");
        });
    });
  });
})();
