package domain

import (
	"encoding/json"
	"sync"
	"time"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// Jenis delta SSE tertutup (kontrak §12.11). Backup router dan lisensi tidak
// pernah dikirim lewat SSE.
var sseDeltaTypes = map[string]bool{
	"presence": true, "node_status": true, "event": true,
	"telemetry": true, "olt": true, "onu": true, "endpoint": true,
}

// SSEEvent satu event siap kirim ke browser.
type SSEEvent struct {
	Event string
	Data  string
}

// SSEClient adalah langganan 1 koneksi SSE.
type SSEClient struct {
	hub        *SSEHub
	id         int64
	sessionKey string
	ch         chan SSEEvent
	closed     bool
	mu         sync.Mutex
}

// Events channel event untuk handler HTTP.
func (c *SSEClient) Events() <-chan SSEEvent { return c.ch }

// SSEHub mengatur klien SSE: maks total dan per session, delta non-blocking,
// klien lambat menerima resync atau dibuang. Kolektor tidak pernah menunggu.
type SSEHub struct {
	mu         sync.Mutex
	max        int
	perSession int
	seq        int64
	clients    map[*SSEClient]struct{}
	counts     map[string]int
}

func newSSEHub(max int) *SSEHub {
	if max <= 0 {
		max = 20
	}
	return &SSEHub{
		max: max, perSession: 5,
		clients: map[*SSEClient]struct{}{},
		counts:  map[string]int{},
	}
}

// MaxClients jumlah maksimum koneksi total.
func (h *SSEHub) MaxClients() int { return h.max }

// DefaultSSEHub membuat hub baru (dipakai test).
func DefaultSSEHub(max int) *SSEHub { return newSSEHub(max) }

// Subscribe mendaftarkan klien; false bila batas total atau per session penuh.
func (h *SSEHub) Subscribe(sessionKey string) (*SSEClient, bool) {
	if h == nil {
		return nil, false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.clients) >= h.max || h.counts[sessionKey] >= h.perSession {
		return nil, false
	}
	h.seq++
	c := &SSEClient{hub: h, id: h.seq, sessionKey: sessionKey, ch: make(chan SSEEvent, 32)}
	h.clients[c] = struct{}{}
	h.counts[sessionKey]++
	return c, true
}

// Unsubscribe melepas klien dan menutup channel.
func (h *SSEHub) Unsubscribe(c *SSEClient) {
	if h == nil || c == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.removeLocked(c)
}

func (h *SSEHub) removeLocked(c *SSEClient) {
	if _, ok := h.clients[c]; !ok {
		return
	}
	delete(h.clients, c)
	h.counts[c.sessionKey]--
	if h.counts[c.sessionKey] <= 0 {
		delete(h.counts, c.sessionKey)
	}
	c.mu.Lock()
	if !c.closed {
		c.closed = true
		close(c.ch)
	}
	c.mu.Unlock()
}

// Broadcast mengirim delta ke semua klien tanpa menunggu. Klien yang antreannya
// penuh mendapat resync; bila masih penuh klien dibuang.
func (h *SSEHub) Broadcast(typ string, fields map[string]any) {
	if h == nil || !sseDeltaTypes[typ] {
		return
	}
	data := map[string]any{"type": typ, "at": support.NowStr()}
	for k, v := range fields {
		data[k] = v
	}
	b, err := json.Marshal(data)
	if err != nil {
		return
	}
	ev := SSEEvent{Event: "delta", Data: string(b)}
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients {
		c.mu.Lock()
		if c.closed {
			c.mu.Unlock()
			continue
		}
		select {
		case c.ch <- ev:
		default:
			// Klien tertinggal: kosongkan antrean delta lama dan kirim resync.
			for {
				select {
				case <-c.ch:
				default:
					goto drained
				}
			}
		drained:
			select {
			case c.ch <- SSEEvent{Event: "resync", Data: "{}"}:
			default:
				// Masih penuh: buang klien lambat.
				c.mu.Unlock()
				h.removeLocked(c)
				continue
			}
		}
		c.mu.Unlock()
	}
}

// BroadcastEvent mengirim event log ringkas ke SSE (delta type event).
func (h *SSEHub) BroadcastEvent(eventID int64, jenis, severity string, nodeID, customerID int64) {
	fields := map[string]any{
		"event_id": eventID, "jenis": jenis, "severity": severity,
	}
	if nodeID > 0 {
		fields["node_id"] = nodeID
	}
	if customerID > 0 {
		fields["customer_id"] = customerID
	}
	h.Broadcast("event", fields)
}

// ClientCount jumlah klien aktif (untuk test/observability).
func (h *SSEHub) ClientCount() int {
	if h == nil {
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.clients)
}

var _ = time.Second
