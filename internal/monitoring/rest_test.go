package monitoring

import (
        "context"
        "net/http"
        "net/http/httptest"
        "testing"
        "time"
)

// fakeREST REST server RouterOS mini: ppp/active dan ppp/secret.
func fakeREST(t *testing.T, activeJSON, secretJSON string) *httptest.Server {
        t.Helper()
        mux := http.NewServeMux()
        mux.HandleFunc("/rest/ppp/active", func(w http.ResponseWriter, r *http.Request) {
                if u, p, ok := r.BasicAuth(); !ok || u != "nodara-read" || p != "pass-uji" {
                        w.WriteHeader(http.StatusUnauthorized)
                        return
                }
                if r.URL.Query().Get(".proplist") == "" {
                        w.WriteHeader(http.StatusBadRequest)
                        return
                }
                w.Write([]byte(activeJSON))
        })
        mux.HandleFunc("/rest/ppp/secret", func(w http.ResponseWriter, r *http.Request) {
                w.Write([]byte(secretJSON))
        })
        srv := httptest.NewServer(mux)
        t.Cleanup(srv.Close)
        return srv
}

func urlHostPort(s string) (string, int) {
        var host string
        var port int
        i := len(s) - 1
        for i >= 0 && s[i] != ':' && s[i] != '/' {
                i--
        }
        if s[i] != ':' {
                return "", 0
        }
        rest := s[i+1:]
        p := 0
        for _, c := range rest {
                p = p*10 + int(c-'0')
        }
        port = p
        // host: antara // dan kolon
        j := index(s[:i], ':')
        host = s[j+3 : i]
        return host, port
}

func index(s string, c byte) int {
        for i := 0; i < len(s); i++ {
                if s[i] == c {
                        return i
                }
        }
        return -1
}

func newREST(srv *httptest.Server) *RESTClient {
        host, port := urlHostPort(srv.URL)
        if port == 0 {
                port = 80
        }
        return &RESTClient{Scheme: "http", Host: host, Port: port, User: "nodara-read", Password: "pass-uji", Timeout: 5 * time.Second}
}

func TestRESTSessionsOK(t *testing.T) {
        active := `[{"name":"budi","service":"pppoe","address":"10.10.10.5","caller-id":"AA:BB:CC:DD:EE:FF","uptime":"1w2d3h4m5s"},
                {"name":"","service":"pppoe","address":"","caller-id":"","uptime":""}]`
        secret := `[{"name":"budi","service":"pppoe","profile":"10M","disabled":"false","comment":"pelanggan","last-logged-out":""}]`
        srv := fakeREST(t, active, secret)
        cl := newREST(srv)
        sessions, err := cl.ListActiveSessions(context.Background())
        if err != nil {
                t.Fatalf("active: %v", err)
        }
        if len(sessions) != 1 || sessions[0].Name != "budi" {
                t.Fatalf("sessions salah: %+v", sessions)
        }
        uptime, err := ParseRouterOSUptime(sessions[0].Uptime)
        if err != nil || uptime != (7*24*3600+2*24*3600+3*3600+4*60+5) {
                t.Fatalf("uptime parse: %d %v", uptime, err)
        }
        secrets, err := cl.ListSecrets(context.Background())
        if err != nil {
                t.Fatalf("secret: %v", err)
        }
        if len(secrets) != 1 || secrets[0].Profile != "10M" {
                t.Fatalf("secrets salah: %+v", secrets)
        }
        dis, err := ParseRouterOSBool(secrets[0].Disabled)
        if err != nil || dis {
                t.Fatalf("disabled parse: %v %v", dis, err)
        }
}

func TestRESTPollingGagal(t *testing.T) {
        // JSON rusak = polling gagal (bukan daftar kosong sah).
        srv := fakeREST(t, `{rusak`, `[{"name":"x"}]`)
        cl := newREST(srv)
        if _, err := cl.ListActiveSessions(context.Background()); err == nil {
                t.Fatal("JSON rusak harus error")
        }
        // Status bukan 200 (basic auth salah) = polling gagal.
        cl2 := *cl
        cl2.Password = "salah"
        if _, err := (&cl2).ListActiveSessions(context.Background()); err == nil {
                t.Fatal("auth salah harus error")
        }
        // Daftar kosong yang sah tetap terparse.
        srv2 := fakeREST(t, `[]`, `[]`)
        cl3 := newREST(srv2)
        sessions, err := cl3.ListActiveSessions(context.Background())
        if err != nil || len(sessions) != 0 {
                t.Fatalf("daftar kosong sah: %v %v", sessions, err)
        }
}
