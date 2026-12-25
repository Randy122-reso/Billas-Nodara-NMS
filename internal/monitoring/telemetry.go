package monitoring

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/rosapi"
)

// InterfaceCounter counter interface RouterOS (kontrak §12.11).
type InterfaceCounter struct {
	Name     string
	RxByte   int64
	TxByte   int64
	Running  bool
	Disabled bool
}

// QueueCounter counter Simple Queue non-dinamis.
type QueueCounter struct {
	Name    string
	Target  string
	RxBytes int64
	TxBytes int64
	Bytes   int64
	Dynamic bool
}

// RouterResource ringkasan /system/resource/print.
type RouterResource struct {
	CPULoad     int
	FreeMemory  int64
	TotalMemory int64
	Uptime      string
	Version     string
	BoardName   string
}

// TelemetrySnapshot hasil 1 siklus baca telemetri (hanya baca).
type TelemetrySnapshot struct {
	Interfaces []InterfaceCounter
	Queues     []QueueCounter
	Resource   RouterResource
}

// PingResult hasil /ping RouterOS.
type PingResult struct {
	Sent      int64
	Received  int64
	LossPct   float64
	AvgMs     float64
	MinMs     float64
	MaxMs     float64
	RTTs      []float64
	Status    string
}

// BinaryConn koneksi API binary read-only untuk telemetri (user nodara-read).
// Hanya menjalankan perintah baca: /interface/print, /queue/simple/print,
// /system/resource/print, /ping, /export (backup memakai koneksi sendiri).
type BinaryConn struct {
	Client *rosapi.Client
	Host   string
	Port   int
}

// DialBinary membuka koneksi API binary dan login.
func DialBinary(ctx context.Context, host string, port int, user, pass string, useTLS, insecure bool, fingerprint string, timeout time.Duration) (*BinaryConn, error) {
	if timeout <= 0 {
		timeout = 6 * time.Second
	}
	c, err := rosapi.Dial(ctx, host, port, rosapi.Options{
		Timeout: timeout, TLS: useTLS, Insecure: insecure, Fingerprint256: fingerprint,
	})
	if err != nil {
		return nil, err
	}
	if err := c.Login(ctx, user, pass); err != nil {
		_ = c.Close()
		return nil, err
	}
	return &BinaryConn{Client: c, Host: host, Port: port}, nil
}

// Close menutup koneksi.
func (b *BinaryConn) Close() error {
	if b == nil || b.Client == nil {
		return nil
	}
	return b.Client.Close()
}

// Alive memeriksa koneksi masih hidup dengan perintah ringan tanpa membaca
// data pelanggan (dipakai sebelum reuse koneksi persisten).
func (b *BinaryConn) Alive(ctx context.Context) bool {
	if b == nil || b.Client == nil {
		return false
	}
	// /system/identity/print adalah perintah baca paling ringan.
	_, err := b.Client.Print(ctx, "/system/identity", nil, []string{"name"})
	return err == nil
}

// Snapshot membaca interface (nama pppoe-* atau wan), queue non-dinamis, dan
// resource. Hanya 3 perintah print, tidak pernah membaca ppp/active atau secret.
func (b *BinaryConn) Snapshot(ctx context.Context, wanInterface string) (TelemetrySnapshot, error) {
	var out TelemetrySnapshot
	if b == nil || b.Client == nil {
		return out, fmt.Errorf("koneksi telemetri belum terbuka")
	}
	ifaces, err := b.Client.Print(ctx, "/interface", nil,
		[]string{"name", "rx-byte", "tx-byte", "running", "disabled"})
	if err != nil {
		return out, err
	}
	for _, r := range ifaces {
		name := r["name"]
		if !strings.HasPrefix(name, "pppoe-") && (wanInterface == "" || name != wanInterface) {
			continue
		}
		if name == "" {
			continue
		}
		rx, _ := strconv.ParseInt(strings.TrimSpace(r["rx-byte"]), 10, 64)
		tx, _ := strconv.ParseInt(strings.TrimSpace(r["tx-byte"]), 10, 64)
		running, _ := ParseRouterOSBool(r["running"])
		disabled, _ := ParseRouterOSBool(r["disabled"])
		out.Interfaces = append(out.Interfaces, InterfaceCounter{
			Name: name, RxByte: rx, TxByte: tx, Running: running, Disabled: disabled,
		})
	}
	queues, err := b.Client.Print(ctx, "/queue/simple", nil,
		[]string{"name", "target", "bytes", "dynamic", "disabled"})
	if err != nil {
		return out, err
	}
	for _, r := range queues {
		dyn, _ := ParseRouterOSBool(r["dynamic"])
		if dyn {
			continue
		}
		dis, _ := ParseRouterOSBool(r["disabled"])
		if dis {
			continue
		}
		// RouterOS: bytes=rx/tx; fallback ke bytes-rx/bytes-tx.
		var total, rxB, txB int64
		if raw := strings.TrimSpace(r["bytes"]); raw != "" {
			parts := strings.Split(raw, "/")
			for i, p := range parts {
				n, _ := strconv.ParseInt(strings.TrimSpace(p), 10, 64)
				total += n
				if i == 0 {
					rxB = n
				} else if i == 1 {
					txB = n
				} else {
					txB += n
				}
			}
		}
		if rxB == 0 && txB == 0 {
			rxB, _ = strconv.ParseInt(strings.TrimSpace(r["bytes-rx"]), 10, 64)
			txB, _ = strconv.ParseInt(strings.TrimSpace(r["bytes-tx"]), 10, 64)
			total = rxB + txB
		}
		out.Queues = append(out.Queues, QueueCounter{
			Name: r["name"], Target: r["target"], RxBytes: rxB, TxBytes: txB, Bytes: total, Dynamic: dyn,
		})
	}
	res, err := b.Client.Print(ctx, "/system/resource", nil,
		[]string{"cpu-load", "free-memory", "total-memory", "uptime", "version", "board-name"})
	if err != nil {
		return out, err
	}
	if len(res) > 0 {
		r := res[0]
		cpu, _ := strconv.Atoi(strings.TrimSpace(r["cpu-load"]))
		free, _ := strconv.ParseInt(strings.TrimSpace(r["free-memory"]), 10, 64)
		total, _ := strconv.ParseInt(strings.TrimSpace(r["total-memory"]), 10, 64)
		out.Resource = RouterResource{
			CPULoad: cpu, FreeMemory: free, TotalMemory: total,
			Uptime: r["uptime"], Version: r["version"], BoardName: r["board-name"],
		}
	}
	return out, nil
}

// Ping menjalankan /ping dari router ke target dengan count 1..5. Target
// sudah divalidasi pemanggil (IP atau hostname) dan tidak pernah lewat shell.
func (b *BinaryConn) Ping(ctx context.Context, target string, count int) (PingResult, error) {
	var out PingResult
	if b == nil || b.Client == nil {
		return out, fmt.Errorf("koneksi telemetri belum terbuka")
	}
	if count < 1 {
		count = 1
	}
	if count > 5 {
		count = 5
	}
	rows, err := b.Client.Execute(ctx, []string{
		"/ping", "=address=" + target, "=count=" + strconv.Itoa(count),
	})
	if err != nil {
		return out, err
	}
	for _, r := range rows {
		if v := r["sent"]; v != "" {
			out.Sent, _ = strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		}
		if v := r["received"]; v != "" {
			out.Received, _ = strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		}
		if v := r["packet-loss"]; v != "" {
			out.LossPct, _ = strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(v), "%"), 64)
		}
		if v := r["avg-rtt"]; v != "" {
			out.AvgMs = parseRouterTimeMs(v)
		}
		if v := r["min-rtt"]; v != "" {
			out.MinMs = parseRouterTimeMs(v)
		}
		if v := r["max-rtt"]; v != "" {
			out.MaxMs = parseRouterTimeMs(v)
		}
		if v := r["time"]; v != "" {
			ms := parseRouterTimeMs(v)
			out.RTTs = append(out.RTTs, ms)
			if out.MinMs == 0 || ms < out.MinMs {
				out.MinMs = ms
			}
			if ms > out.MaxMs {
				out.MaxMs = ms
			}
		}
		out.Status = r["status"]
	}
	if out.Sent == 0 && len(out.RTTs) > 0 {
		out.Sent = int64(len(out.RTTs))
	}
	if out.Received == 0 && len(out.RTTs) > 0 {
		out.Received = int64(len(out.RTTs))
	}
	if out.Sent == 0 {
		out.Sent = int64(count)
	}
	if out.AvgMs == 0 && len(out.RTTs) > 0 {
		var sum float64
		for _, v := range out.RTTs {
			sum += v
		}
		out.AvgMs = sum / float64(len(out.RTTs))
	}
	if out.LossPct == 0 && out.Sent > 0 && out.Received < out.Sent {
		out.LossPct = float64(out.Sent-out.Received) * 100 / float64(out.Sent)
	}
	return out, nil
}

func parseRouterTimeMs(s string) float64 {
	s = strings.TrimSpace(s)
	switch {
	case strings.HasSuffix(s, "ms"):
		v, _ := strconv.ParseFloat(strings.TrimSuffix(s, "ms"), 64)
		return v
	case strings.HasSuffix(s, "us"):
		v, _ := strconv.ParseFloat(strings.TrimSuffix(s, "us"), 64)
		return v / 1000
	case strings.HasSuffix(s, "s"):
		v, _ := strconv.ParseFloat(strings.TrimSuffix(s, "s"), 64)
		return v * 1000
	}
	v, _ := strconv.ParseFloat(s, 64)
	return v
}
