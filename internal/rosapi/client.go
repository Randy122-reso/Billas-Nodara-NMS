package rosapi

import (
	"bufio"
	"context"
	"crypto/md5"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

// Options koneksi per router. Semua timeout eksplisit (Bab 16).
type Options struct {
	Timeout        time.Duration // dial + per operasi
	TLS            bool          // port 8729
	Insecure       bool          // hanya sah bila diatur eksplisit di router/config
	Fingerprint256 string        // hex SHA-256 DER sertifikat; jika terisi dipakai pengganti CA
}

// Reply 1 baris hasil print.
type Reply struct {
	Type string // "!re", "!done", "!trap", "!fatal"
	Data map[string]string
}

// Client koneksi API binary aktif. 1 koneksi per operasi atau pemakaian
// berurutan pada 1 pemilik (tidak dibagi antar goroutine tanpa penandaan).
type Client struct {
	conn net.Conn
	rd   *bufio.Reader
	wr   *bufio.Writer
	opt  Options
}

// Dial membuka koneksi (TCP 8728 atau TLS 8729) dengan timeout.
func Dial(ctx context.Context, host string, port int, opt Options) (*Client, error) {
	if opt.Timeout <= 0 {
		opt.Timeout = 10 * time.Second
	}
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	d := net.Dialer{Timeout: opt.Timeout}
	nc, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("rosapi dial %s: %w", host, err)
	}
	c := &Client{conn: nc, opt: opt}
	if opt.TLS {
		cfg := &tls.Config{}
		switch {
		case opt.Fingerprint256 != "":
			// Fingerprint pin menggantikan CA (kontrak apply §12.9):
			// sertifikat dibaca, dicek SHA-256 DER + masa berlaku.
			cfg.InsecureSkipVerify = true
			cfg.VerifyPeerCertificate = func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
				if len(rawCerts) == 0 {
					return errors.New("rosapi: server tidak mengirim sertifikat")
				}
				leaf, err := x509.ParseCertificate(rawCerts[0])
				if err != nil {
					return fmt.Errorf("rosapi: parse sertifikat: %w", err)
				}
				sum := sha256.Sum256(rawCerts[0])
				if !strings.EqualFold(hex.EncodeToString(sum[:]), opt.Fingerprint256) {
					return errors.New("rosapi: fingerprint sertifikat tidak cocok")
				}
				if time.Now().Before(leaf.NotBefore) || time.Now().After(leaf.NotAfter) {
					return errors.New("rosapi: sertifikat di luar masa berlaku")
				}
				return nil
			}
		case opt.Insecure:
			cfg.InsecureSkipVerify = true
		default:
			cfg.ServerName = host
		}
		tc := tls.Client(nc, cfg)
		if err := tc.HandshakeContext(ctx); err != nil {
			nc.Close()
			return nil, fmt.Errorf("rosapi tls handshake %s: %w", host, err)
		}
		c.conn = tc
	}
	deadline := time.Now().Add(opt.Timeout)
	_ = c.conn.SetDeadline(deadline)
	c.rd = bufio.NewReader(c.conn)
	c.wr = bufio.NewWriter(c.conn)
	return c, nil
}

// Close menutup koneksi.
func (c *Client) Close() error { return c.conn.Close() }

// Send menulis kalimat.
func (c *Client) Send(words []string) error {
	_, err := c.wr.Write(EncodeSentence(words))
	if err != nil {
		return err
	}
	return c.wr.Flush()
}

// ReadSentence membaca 1 kalimat reply: daftar kata.
func (c *Client) ReadSentence() ([]string, error) {
	var out []string
	for {
		w, err := ReadWord(c.rd)
		if err != nil {
			return nil, err
		}
		if w == "" {
			return out, nil
		}
		out = append(out, w)
	}
}

// Run mengirim kalimat dan mengumpulkan reply sampai !done / !trap / !fatal.
// !trap dijadikan error dengan pesan router utuh (untuk log; pemanggil
// memutuskan masking). !fatal menutup koneksi.
func (c *Client) Run(ctx context.Context, words []string) ([]Reply, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(c.opt.Timeout)
	_ = c.conn.SetDeadline(deadline)
	if err := c.Send(words); err != nil {
		return nil, err
	}
	var rows []Reply
	for {
		sent, err := c.ReadSentence()
		if err != nil {
			return nil, err
		}
		if len(sent) == 0 {
			return nil, errors.New("rosapi: kalimat reply kosong")
		}
		r := Reply{Type: sent[0], Data: map[string]string{}}
		for _, w := range sent[1:] {
			kv := strings.TrimPrefix(w, "=")
			i := strings.Index(kv, "=")
			if i <= 0 {
				continue
			}
			r.Data[kv[:i]] = kv[i+1:]
		}
		switch r.Type {
		case "!re", "!done":
			rows = append(rows, r)
			if r.Type == "!done" {
				return rows, nil
			}
		case "!trap":
			return rows, &TrapError{Message: r.Data["message"]}
		case "!fatal":
			_ = c.Close()
			return rows, &TrapError{Message: r.Data["message"], Fatal: true}
		default:
			// abaikan kalimat tak dikenal, lanjut baca
		}
	}
}

// TrapError mengubah !trap RouterOS menjadi error Go.
type TrapError struct {
	Message string
	Fatal   bool
}

func (e *TrapError) Error() string {
	if e.Fatal {
		return "rosapi fatal: " + e.Message
	}
	return "rosapi trap: " + e.Message
}

// Login melakukan autentikasi. RouterOS v7: plain login 1 kalimat.
// Router lama menjawab trap berisi =status=... challenge: fallback MD5.
func (c *Client) Login(ctx context.Context, user, pass string) error {
	rows, err := c.Run(ctx, []string{"/login", "=name=" + user, "=password=" + pass})
	if err == nil && len(rows) > 0 {
		return nil // !done tanpa trap: plain login sukses
	}
	var te *TrapError
	if !errors.As(err, &te) || !strings.Contains(strings.ToLower(te.Message), "challenge") {
		if err != nil {
			return err
		}
		return errors.New("rosapi: login tidak selesai")
	}
	// Fallback challenge lama: /login tanpa password -> !done ret=<chal>
	if err := c.Send([]string{"/login"}); err != nil {
		return err
	}
	sent, err := c.ReadSentence()
	if err != nil {
		return err
	}
	chal := ""
	for _, w := range sent {
		if strings.HasPrefix(w, "=ret=") {
			chal = strings.TrimPrefix(w, "=ret=")
		}
	}
	if chal == "" {
		return errors.New("rosapi: challenge kosong")
	}
	// md5(0x00 + password + challenge)
	h := md5.New()
	h.Write([]byte{0})
	h.Write([]byte(pass))
	raw, err := hex.DecodeString(chal)
	if err != nil {
		return fmt.Errorf("rosapi: challenge tidak hex: %w", err)
	}
	h.Write(raw)
	resp := hex.EncodeToString(h.Sum(nil))
	rows, err = c.Run(ctx, []string{"/login", "=name=" + user, "=response=00" + resp})
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return errors.New("rosapi: login tanpa jawaban")
	}
	return nil
}

// QueryArgs menyusun kata query `?key=value` (persamaan RouterOS).
func QueryArgs(queries map[string]string) []string {
	var out []string
	for k, v := range queries {
		out = append(out, "?"+k+"="+v)
	}
	return out
}

// ProplistArgs menyusun kata `=.proplist=a,b,c` jika daftar tidak kosong.
func ProplistArgs(fields []string) []string {
	if len(fields) == 0 {
		return nil
	}
	return []string{"=.proplist=" + strings.Join(fields, ",")}
}

// Print menjalankan `<command>/print` dengan query opsional dan .proplist.
func (c *Client) Print(ctx context.Context, command string, queries map[string]string, proplist []string) ([]map[string]string, error) {
	words := append([]string{command + "/print"}, QueryArgs(queries)...)
	words = append(words, ProplistArgs(proplist)...)
	rows, err := c.Run(ctx, words)
	if err != nil {
		return nil, err
	}
	var out []map[string]string
	for _, r := range rows {
		if r.Type == "!re" {
			out = append(out, r.Data)
		}
	}
	return out, nil
}

// Set menjalankan `<command>/set` berdasarkan .id dengan pasangan key=value.
func (c *Client) Set(ctx context.Context, command, id string, fields map[string]string) error {
	words := append([]string{command + "/set", "=.id=" + id}, fieldArgs(fields)...)
	_, err := c.Run(ctx, words)
	return err
}

// Add menjalankan `<command>/add` dan mengembalikan .id baru bila ada.
func (c *Client) Add(ctx context.Context, command string, fields map[string]string) (string, error) {
	words := append([]string{command + "/add"}, fieldArgs(fields)...)
	rows, err := c.Run(ctx, words)
	if err != nil {
		return "", err
	}
	for _, r := range rows {
		if id, ok := r.Data["ret"]; ok {
			return id, nil
		}
	}
	return "", nil
}

// Remove menjalankan `<command>/remove` berdasarkan .id.
func (c *Client) Remove(ctx context.Context, command, id string) error {
	_, err := c.Run(ctx, []string{command + "/remove", "=.id=" + id})
	return err
}

// Execute menjalankan kalimat apa pun yang sudah disusun (untuk export/ping).
func (c *Client) Execute(ctx context.Context, words []string) ([]map[string]string, error) {
	rows, err := c.Run(ctx, words)
	if err != nil {
		return nil, err
	}
	var out []map[string]string
	for _, r := range rows {
		if r.Type == "!re" {
			out = append(out, r.Data)
		}
	}
	return out, nil
}

func fieldArgs(fields map[string]string) []string {
	out := make([]string, 0, len(fields))
	for k, v := range fields {
		out = append(out, "="+k+"="+v)
	}
	return out
}

// ParseRouterOSUptime menguraikan format RouterOS seperti `1w2d3h4m5s` ke detik.
func ParseRouterOSUptime(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, errors.New("uptime kosong")
	}
	var total int64
	num := ""
	for _, ch := range s {
		switch {
		case ch >= '0' && ch <= '9':
			num += string(ch)
		case ch == 'w':
			n, err := strconv.ParseInt(num, 10, 64)
			if err != nil {
				return 0, fmt.Errorf("uptime invalid %q", s)
			}
			total += n * 7 * 24 * 3600
			num = ""
		case ch == 'd':
			n, err := strconv.ParseInt(num, 10, 64)
			if err != nil {
				return 0, fmt.Errorf("uptime invalid %q", s)
			}
			total += n * 24 * 3600
			num = ""
		case ch == 'h':
			n, err := strconv.ParseInt(num, 10, 64)
			if err != nil {
				return 0, fmt.Errorf("uptime invalid %q", s)
			}
			total += n * 3600
			num = ""
		case ch == 'm':
			n, err := strconv.ParseInt(num, 10, 64)
			if err != nil {
				return 0, fmt.Errorf("uptime invalid %q", s)
			}
			total += n * 60
			num = ""
		case ch == 's':
			n, err := strconv.ParseInt(num, 10, 64)
			if err != nil {
				return 0, fmt.Errorf("uptime invalid %q", s)
			}
			total += n
			num = ""
		default:
			return 0, fmt.Errorf("uptime invalid %q", s)
		}
	}
	if num != "" {
		return 0, fmt.Errorf("uptime invalid %q", s)
	}
	return total, nil
}

// ParseRouterOSBool menerima true/false/yes/no (kontrak §12.11: semua field
// RouterOS datang sebagai string, parser wajib menerima 4 bentuk ini).
func ParseRouterOSBool(s string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "true", "yes":
		return true, nil
	case "false", "no":
		return false, nil
	}
	return false, fmt.Errorf("boolean tidak dikenal: %q", s)
}
