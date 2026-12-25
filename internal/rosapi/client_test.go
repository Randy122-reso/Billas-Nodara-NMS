package rosapi

import (
	"bytes"
	"context"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

// fakeServer server API RouterOS mini untuk test: login plain, print query,
// add dengan ret, set, remove, trap.
type fakeServer struct {
	ln       net.Listener
	LoginOK  bool
	Requests [][]string
}

func newFakeServer(t *testing.T, loginOK bool) *fakeServer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	f := &fakeServer{ln: ln, LoginOK: loginOK}
	go f.serve()
	t.Cleanup(func() { ln.Close() })
	return f
}

func (f *fakeServer) addr() string { return f.ln.Addr().String() }

func (f *fakeServer) hostPort() (string, int) {
	s := f.ln.Addr().String()
	i := strings.LastIndex(s, ":")
	host := strings.Trim(s[:i], "[]")
	port := 0
	for _, c := range s[i+1:] {
		port = port*10 + int(c-'0')
	}
	return host, port
}

func readSentence(c net.Conn) ([]string, error) {
	var out []string
	for {
		w, err := ReadWord(c)
		if err != nil {
			return nil, err
		}
		if w == "" {
			return out, nil
		}
		out = append(out, w)
	}
}

func writeSentence(c net.Conn, words ...string) error {
	_, err := c.Write(EncodeSentence(words))
	return err
}

func (f *fakeServer) serve() {
	for {
		conn, err := f.ln.Accept()
		if err != nil {
			return
		}
		go f.handle(conn)
	}
}

func (f *fakeServer) handle(c net.Conn) {
	defer c.Close()
	for {
		sent, err := readSentence(c)
		if err != nil {
			return
		}
		if len(sent) == 0 {
			continue
		}
		f.Requests = append(f.Requests, sent)
		switch {
		case sent[0] == "/login":
			hasGood := false
			for _, w := range sent {
				if w == "=name=admin" {
					hasGood = f.LoginOK
				}
			}
			if f.LoginOK && hasGood {
				_ = writeSentence(c, "!done")
			} else {
				_ = writeSentence(c, "!trap", "=message=bad user name or password (6)")
			}
		case strings.HasPrefix(sent[0], "/ppp/secret/print"):
			_ = writeSentence(c, "!re", "=.id=*1", "=name=budi", "=disabled=false")
			_ = writeSentence(c, "!re", "=.id=*2", "=name=dedi", "=disabled=true")
			_ = writeSentence(c, "!done")
		case strings.HasPrefix(sent[0], "/ip/hotspot/user/add"):
			_ = writeSentence(c, "!done", "=ret=*5A")
		case strings.HasPrefix(sent[0], "/ppp/secret/set"):
			_ = writeSentence(c, "!done")
		case strings.HasPrefix(sent[0], "/ip/hotspot/user/remove"):
			_ = writeSentence(c, "!done")
		case strings.HasPrefix(sent[0], "/trapme"):
			_ = writeSentence(c, "!trap", "=message=thing not found (6)")
		default:
			_ = writeSentence(c, "!done")
		}
	}
}

func TestEncodeWordLengths(t *testing.T) {
	cases := []struct {
		in    string
		start []byte
	}{
		{"", []byte{0x00}},
		{"a", []byte{0x01, 'a'}},
		{strings.Repeat("x", 127), []byte{0x7F}},
		{strings.Repeat("x", 128), []byte{0x80, 0x80}},
		{strings.Repeat("x", 0x4000), []byte{0xC0, 0x40, 0x00}},
		{strings.Repeat("x", 0x200000), []byte{0xE0, 0x20, 0x00, 0x00}},
	}
	for i, c := range cases {
		got := EncodeWord(c.in)
		if !bytes.HasPrefix(got, c.start) {
			t.Errorf("case %d: header salah: got % x want % x", i, got[:len(c.start)], c.start)
		}
		// round-trip
		rd := bytes.NewReader(got)
		w, err := ReadWord(rd)
		if err != nil || w != c.in {
			t.Errorf("case %d: round-trip gagal: %q %v", i, w, err)
		}
	}
}

func TestEncodeSentenceTerminator(t *testing.T) {
	buf := EncodeSentence([]string{"a", "bc"})
	want := []byte{0x01, 'a', 0x02, 'b', 'c', 0x00}
	if !bytes.Equal(buf, want) {
		t.Errorf("kalimat salah: got % x want % x", buf, want)
	}
}

func dialLogin(t *testing.T, f *fakeServer, user, pass string) *Client {
	t.Helper()
	host, port := f.hostPort()
	c, err := Dial(context.Background(), host, port, Options{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { c.Close() })
	if err := c.Login(context.Background(), user, pass); err != nil {
		t.Fatalf("login: %v", err)
	}
	return c
}

func TestLoginOK(t *testing.T) {
	f := newFakeServer(t, true)
	dialLogin(t, f, "admin", "secret")
	if len(f.Requests) == 0 || f.Requests[0][0] != "/login" {
		t.Fatalf("kalimat login tidak terkirim")
	}
}

func TestLoginBad(t *testing.T) {
	f := newFakeServer(t, false)
	host, port := f.hostPort()
	c, err := Dial(context.Background(), host, port, Options{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer c.Close()
	err = c.Login(context.Background(), "admin", "wrong")
	if err == nil || !strings.Contains(err.Error(), "bad user name") {
		t.Fatalf("harus gagal dengan pesan trap utuh, dapat: %v", err)
	}
}

func TestPrintQueryAndProplist(t *testing.T) {
	f := newFakeServer(t, true)
	c := dialLogin(t, f, "admin", "secret")
	rows, err := c.Print(context.Background(), "/ppp/secret",
		map[string]string{"name": "budi"}, []string{".id", "name"})
	if err != nil {
		t.Fatalf("print: %v", err)
	}
	if len(rows) != 2 || rows[0]["name"] != "budi" || rows[1][".id"] != "*2" {
		t.Fatalf("rows salah: %v", rows)
	}
	// proplist terkirim
	last := f.Requests[len(f.Requests)-1]
	found := false
	for _, w := range last {
		if w == "=.proplist=.id,name" {
			found = true
		}
	}
	if !found {
		t.Errorf(".proplist tidak terkirim: %v", last)
	}
}

func TestAddReturnsID(t *testing.T) {
	f := newFakeServer(t, true)
	c := dialLogin(t, f, "admin", "secret")
	id, err := c.Add(context.Background(), "/ip/hotspot/user",
		map[string]string{"name": "vc001", "password": "p", "profile": "default"})
	if err != nil || id != "*5A" {
		t.Fatalf("add: id=%q err=%v", id, err)
	}
}

func TestSetAndRemove(t *testing.T) {
	f := newFakeServer(t, true)
	c := dialLogin(t, f, "admin", "secret")
	if err := c.Set(context.Background(), "/ppp/secret", "*1", map[string]string{"disabled": "yes"}); err != nil {
		t.Fatalf("set: %v", err)
	}
	if err := c.Remove(context.Background(), "/ip/hotspot/user", "*5A"); err != nil {
		t.Fatalf("remove: %v", err)
	}
}

func TestTrapError(t *testing.T) {
	f := newFakeServer(t, true)
	c := dialLogin(t, f, "admin", "secret")
	_, err := c.Execute(context.Background(), []string{"/trapme"})
	if err == nil || !strings.Contains(err.Error(), "thing not found") {
		t.Fatalf("trap harus jadi error dengan pesan utuh, dapat: %v", err)
	}
}

func TestParseUptime(t *testing.T) {
	cases := map[string]int64{
		"1w2d3h4m5s": (7*24*3600 + 2*24*3600 + 3*3600 + 4*60 + 5),
		"5s":         5,
		"10m":        600,
		"1d":         86400,
	}
	for in, want := range cases {
		got, err := ParseRouterOSUptime(in)
		if err != nil || got != want {
			t.Errorf("uptime %q: got %d err %v, want %d", in, got, err, want)
		}
	}
	if _, err := ParseRouterOSUptime("3x"); err == nil {
		t.Error("uptime invalid harus error")
	}
	if _, err := ParseRouterOSUptime(""); err == nil {
		t.Error("uptime kosong harus error")
	}
}

func TestParseBool(t *testing.T) {
	for _, s := range []string{"true", "yes", "True", "YES"} {
		if v, err := ParseRouterOSBool(s); err != nil || !v {
			t.Errorf("%q harus true, dapat %v %v", s, v, err)
		}
	}
	for _, s := range []string{"false", "no", "No"} {
		if v, err := ParseRouterOSBool(s); err != nil || v {
			t.Errorf("%q harus false, dapat %v %v", s, v, err)
		}
	}
	if _, err := ParseRouterOSBool("mungkin"); err == nil {
		t.Error("boolean asing harus error")
	}
}

func TestReadWordTruncated(t *testing.T) {
	rd := bytes.NewReader([]byte{0x05, 'a'})
	if _, err := ReadWord(rd); err != ErrTruncated {
		t.Errorf("harus ErrTruncated, dapat %v", err)
	}
	// EOF bersih di header
	rd2 := bytes.NewReader(nil)
	if _, err := ReadWord(rd2); err != io.EOF {
		t.Errorf("harus io.EOF, dapat %v", err)
	}
}
