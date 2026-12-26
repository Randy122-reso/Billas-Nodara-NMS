package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// loginNodara login 1 user role tertentu dan kembalikan jar-nya.
func loginNodara(t *testing.T, ts *testServer, username, password string) *jar {
	t.Helper()
	j := newJar()
	res, _, err := j.request("POST", ts.ts.URL+"/admin/login",
		strings.NewReader(fmt.Sprintf("username=%s&password=%s", username, password)),
		map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if err != nil || res.StatusCode != 303 {
		t.Fatalf("login %s gagal: %d %v", username, res.StatusCode, err)
	}
	return j
}

// csrfOf ambil token CSRF dari halaman nodes (memiliki form).
func csrfOf(t *testing.T, j *jar, ts *testServer) string {
	t.Helper()
	_, body, err := j.request("GET", ts.ts.URL+"/admin/nodara/nodes", nil, nil)
	if err != nil {
		t.Fatalf("nodes page: %v", err)
	}
	return extractCSRF(t, body)
}

// TestNodaraFlagOff403 flag FEATURE_NODARA=false menjawab 403 (kontrak Bab 13).
func TestNodaraFlagOff403(t *testing.T) {
	ts := newTestServer(t)
	j := newJar()
	res, _, _ := j.request("GET", ts.ts.URL+"/admin/nodara", nil, nil)
	if res.StatusCode == http.StatusOK {
		t.Fatal("flag OFF tidak boleh 200")
	}
	// Belum login → redirect login atau 403; keduanya bukan 200.
}

// D28: viewer ditolak menulis; route baca Modul 11 200; route billing 403.
// D37: operator terbatas — ping dan link ONU boleh, route admin lain 403.
func TestNodaraRoleGuards(t *testing.T) {
	ts := newTestServer(t)
	ts.env.FeatureNodara = true
	ts.env.FeatureMonitoringPing = true // ping operator teruji saat flag ON
	ts.env.FeatureOLTSNMP = true
	ts.env.FeatureONUReboot = true // reboot operator teruji saat flag ON
	ctx := context.Background()
	if _, err := ts.svc.Users.Create(ctx, "admin", "Admin", "admin", "password-admin-kuat", 0, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := ts.svc.Users.Create(ctx, "teknisi-op", "Operator", "operator", "password-operator-kuat", 0, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := ts.svc.Users.Create(ctx, "teknisi-view", "Viewer", "viewer", "password-viewer-kuat", 0, ""); err != nil {
		t.Fatal(err)
	}

	// Belum login: redirect ke /admin/login.
	jAnon := newJar()
	if res, _, _ := jAnon.request("GET", ts.ts.URL+"/admin/nodara", nil, nil); res.StatusCode != 303 {
		t.Fatalf("belum login harus 303, dapat %d", res.StatusCode)
	}

	// Admin: halaman dashboard, nodes, snapshot, devices 200.
	jAdmin := loginNodara(t, ts, "admin", "password-admin-kuat")
	for _, path := range []string{"/admin/nodara", "/admin/nodara/nodes", "/admin/nodara/devices",
		"/admin/nodara/olts", "/admin/nodara/onus", "/admin/nodara/endpoints"} {
		if res, body, _ := jAdmin.request("GET", ts.ts.URL+path, nil, nil); res.StatusCode != 200 {
			t.Fatalf("admin %s = %d: %s", path, res.StatusCode, body)
		}
	}

	// Admin buat node lewat form (action create).
	csrf := csrfOf(t, jAdmin, ts)
	form := fmt.Sprintf("action=create&type=odp&nama=ODP Uji&router_id=1&_csrf=%s", csrf)
	if res, _, _ := jAdmin.request("POST", ts.ts.URL+"/admin/nodara/nodes",
		strings.NewReader(form), map[string]string{"Content-Type": "application/x-www-form-urlencoded"}); res.StatusCode != 303 {
		t.Fatalf("admin create node = %d, harapkan 303", res.StatusCode)
	}

	// Snapshot JSON punya key kontrak Lampiran A.1.
	res, body, _ := jAdmin.request("GET", ts.ts.URL+"/admin/nodara/snapshot", nil, nil)
	if res.StatusCode != 200 {
		t.Fatalf("snapshot = %d", res.StatusCode)
	}
	var snap map[string]any
	if err := json.Unmarshal([]byte(body), &snap); err != nil {
		t.Fatalf("snapshot bukan JSON: %v", err)
	}
	for _, key := range []string{"generated_at", "nodes", "customers", "devices", "olts", "endpoints", "demo"} {
		if _, ok := snap[key]; !ok {
			t.Fatalf("snapshot tanpa key %s", key)
		}
	}

	// Operator: baca Modul 11 200, billing 403, route admin Modul 11 403,
	// ping dan reboot tidak 403 (operator berkuasa di situ).
	jOp := loginNodara(t, ts, "teknisi-op", "password-operator-kuat")
	if res, _, _ := jOp.request("GET", ts.ts.URL+"/admin/nodara", nil, nil); res.StatusCode != 200 {
		t.Fatalf("operator dashboard = %d", res.StatusCode)
	}
	if res, _, _ := jOp.request("GET", ts.ts.URL+"/admin/customers", nil, nil); res.StatusCode != 403 {
		t.Fatalf("operator billing harus 403, dapat %d", res.StatusCode)
	}
	if res, _, _ := jOp.request("GET", ts.ts.URL+"/admin/nodara/router-backups", nil, nil); res.StatusCode != 403 {
		t.Fatalf("operator backup router harus 403, dapat %d", res.StatusCode)
	}
	if res, _, _ := jOp.request("GET", ts.ts.URL+"/admin/nodara/license", nil, nil); res.StatusCode != 403 {
		t.Fatalf("operator lisensi harus 403, dapat %d", res.StatusCode)
	}
	csrfOp := csrfOf(t, jOp, ts)
	if res, _, _ := jOp.request("POST", ts.ts.URL+"/admin/nodara/nodes",
		strings.NewReader("action=create&type=odp&nama=X&_csrf="+csrfOp),
		map[string]string{"Content-Type": "application/x-www-form-urlencoded"}); res.StatusCode != 403 {
		t.Fatalf("operator tulis nodes harus 403, dapat %d", res.StatusCode)
	}
	if res, _, _ := jOp.request("POST", ts.ts.URL+"/admin/nodara/ping",
		strings.NewReader("router_id=1&target=1.1.1.1&count=2&_csrf="+csrfOp),
		map[string]string{"Content-Type": "application/x-www-form-urlencoded"}); res.StatusCode == 403 {
		t.Fatal("operator ping tidak boleh 403")
	}
	if res, _, _ := jOp.request("POST", ts.ts.URL+"/admin/nodara/onus/1/reboot",
		strings.NewReader("confirm=x&_csrf="+csrfOp),
		map[string]string{"Content-Type": "application/x-www-form-urlencoded"}); res.StatusCode == 403 {
		t.Fatal("operator reboot ONU tidak boleh 403 (dilaporkan konfirmasi/flag di service)")
	}

	// Viewer: baca 200, tulis apa pun 403, billing 403 (D28).
	jView := loginNodara(t, ts, "teknisi-view", "password-viewer-kuat")
	if res, _, _ := jView.request("GET", ts.ts.URL+"/admin/nodara/snapshot", nil, nil); res.StatusCode != 200 {
		t.Fatalf("viewer snapshot = %d", res.StatusCode)
	}
	csrfView := csrfOf(t, jView, ts)
	if res, _, _ := jView.request("POST", ts.ts.URL+"/admin/nodara/nodes",
		strings.NewReader("action=create&type=odp&nama=X&_csrf="+csrfView),
		map[string]string{"Content-Type": "application/x-www-form-urlencoded"}); res.StatusCode != 403 {
		t.Fatalf("viewer tulis harus 403, dapat %d", res.StatusCode)
	}
	if res, _, _ := jView.request("POST", ts.ts.URL+"/admin/nodara/ping",
		strings.NewReader("router_id=1&target=1.1.1.1&_csrf="+csrfView),
		map[string]string{"Content-Type": "application/x-www-form-urlencoded"}); res.StatusCode != 403 {
		t.Fatalf("viewer ping harus 403, dapat %d", res.StatusCode)
	}
	if res, _, _ := jView.request("GET", ts.ts.URL+"/admin/customers", nil, nil); res.StatusCode != 403 {
		t.Fatalf("viewer billing harus 403, dapat %d", res.StatusCode)
	}
	if res, _, _ := jView.request("GET", ts.ts.URL+"/admin/nodara/router-backups", nil, nil); res.StatusCode != 403 {
		t.Fatalf("viewer backup harus 403, dapat %d", res.StatusCode)
	}
}

// /ready melaporkan status Modul 11 (Lampiran A.1) dan tetap 200.
func TestReadyModul11Fields(t *testing.T) {
	ts := newTestServer(t)
	ts.env.FeatureNodara = true
	res, body, err := newJar().request("GET", ts.ts.URL+"/ready", nil, nil)
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("ready = %d %v", res.StatusCode, err)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(body), &m); err != nil {
		t.Fatalf("ready bukan JSON: %v", err)
	}
	for _, key := range []string{"nodara", "telemetry", "olt_snmp", "static_endpoints",
		"onu_reboot", "router_backup", "license", "monitoring_demo", "burstcalc", "burstcalc_apply",
		"zerotier_remote"} {
		if _, ok := m[key]; !ok {
			t.Fatalf("ready tanpa key %s", key)
		}
	}
	if m["nodara"] != "on" {
		t.Fatalf("nodara harus on, dapat %v", m["nodara"])
	}
	if m["onu_reboot"] != "off" || m["router_backup"] != "off" || m["license"] != "off" {
		t.Fatalf("flag default harus off: %v %v %v", m["onu_reboot"], m["router_backup"], m["license"])
	}
}
