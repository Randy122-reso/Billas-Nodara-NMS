package httpapi

import (
	"database/sql"
	"net/http"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// errTolak alias kecil untuk flash redirect di handler nodara.
type errTolak struct{ Alasan string }

func (e *errTolak) Error() string { return e.Alasan }

// nodaraNodeView baris node + status agregat (dari node_status_state).
type nodaraNodeView struct {
	id         int64
	parentID   int64
	nodeType   string
	nama       string
	kodeTampil string
	wilayah    string
	lat        *float64
	lng        *float64
	status     string
	eligible   int
	online     int
	offline    int
	persen     int
	burst      bool
	kandidat   bool
	certainty  string
}

// nodaraNodes membaca daftar node + status (join node_status_state).
func (h *Handler) nodaraNodes(r *http.Request) []nodaraNodeView {
	rows, err := h.DB.Read.QueryContext(r.Context(), `SELECT n.id, COALESCE(n.parent_id,0), n.type, n.nama,
		COALESCE(n.kode_tampil,''), COALESCE(n.wilayah,''), n.lat, n.lng,
		COALESCE(s.status,'abu'), COALESCE(s.eligible,0), COALESCE(s.online,0), COALESCE(s.offline,0),
		COALESCE(s.persen_offline,0), COALESCE(s.burst,0), COALESCE(s.certainty,'dugaan')
		FROM network_nodes n LEFT JOIN node_status_state s ON s.node_id=n.id
		WHERE n.deleted_at IS NULL ORDER BY n.type, n.id`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []nodaraNodeView
	for rows.Next() {
		var n nodaraNodeView
		var burst int
		var lat, lng sql.NullFloat64
		if err := rows.Scan(&n.id, &n.parentID, &n.nodeType, &n.nama, &n.kodeTampil, &n.wilayah,
			&lat, &lng, &n.status, &n.eligible, &n.online, &n.offline, &n.persen, &burst, &n.certainty); err != nil {
			continue
		}
		n.burst = burst == 1
		if lat.Valid {
			v := lat.Float64
			n.lat = &v
		}
		if lng.Valid {
			v := lng.Float64
			n.lng = &v
		}
		out = append(out, n)
	}
	return out
}

// nodaraCustomerRows daftar pelanggan monitoring: presence ringkas.
// Tidak ada nomor HP dan tidak ada field uang (kontrak snapshot §12.11).
func (h *Handler) nodaraCustomerRows(r *http.Request, q string) []map[string]any {
	query := `SELECT c.id, c.full_name, COALESCE(c.pppoe_username,''), COALESCE(c.wilayah,''),
		COALESCE(p.online,0), COALESCE(p.ip_address,''), COALESCE(p.session_count,0),
		COALESCE(c.monitor_label,'')
		FROM customers c LEFT JOIN pppoe_presence p ON p.customer_id=c.id
		WHERE c.status IN ('active','isolated')`
	args := []any{}
	if q != "" {
		query += ` AND (c.full_name LIKE ? OR c.pppoe_username LIKE ?)`
		args = append(args, "%"+q+"%", "%"+q+"%")
	}
	query += ` ORDER BY c.id LIMIT 200`
	rows, err := h.DB.Read.QueryContext(r.Context(), query, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var id int64
		var nama, username, wilayah, ip, label string
		var online, sessions int
		if err := rows.Scan(&id, &nama, &username, &wilayah, &online, &ip, &sessions, &label); err != nil {
			continue
		}
		status := "offline"
		if online == 1 {
			status = "online"
		}
		out = append(out, map[string]any{
			"id": id, "nama": nama, "pppoe_username": username,
			"wilayah": wilayah, "online": online == 1, "status": status,
			"ip_address": ip, "session_count": sessions, "label": label,
		})
	}
	return out
}

// queryEvents event log dengan filter jenis.
func (h *Handler) queryEvents(r *http.Request, limit int) ([]map[string]any, error) {
	q := `SELECT id, COALESCE(router_id,0), COALESCE(node_id,0), COALESCE(customer_id,0),
		jenis, severity, pesan, terdampak, total, episode_key, created_at
		FROM nodara_events`
	args := []any{}
	if j := r.URL.Query().Get("jenis"); j != "" {
		q += ` WHERE jenis=?`
		args = append(args, j)
	}
	q += ` ORDER BY id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := h.DB.Read.QueryContext(r.Context(), q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var id, routerID, nodeID, custID, terdampak, total int64
		var jenis, severity, pesan, episode, created string
		if err := rows.Scan(&id, &routerID, &nodeID, &custID, &jenis, &severity, &pesan,
			&terdampak, &total, &episode, &created); err != nil {
			continue
		}
		out = append(out, map[string]any{
			"id": id, "router_id": routerID, "node_id": nodeID, "customer_id": custID,
			"jenis": jenis, "severity": severity, "pesan": pesan,
			"terdampak": terdampak, "total": total, "episode_key": episode, "created_at": created,
		})
	}
	return out, rows.Err()
}

// queryUnmapped secret belum termap (tanpa comment, tanpa data sensitif).
func (h *Handler) queryUnmapped(r *http.Request) []map[string]any {
	rows, err := h.DB.Read.QueryContext(r.Context(), `SELECT id, router_id, pppoe_username, online, ip_address
		FROM unmapped_secrets ORDER BY last_seen_at DESC LIMIT 100`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var id, routerID int64
		var username, ip string
		var online int
		if err := rows.Scan(&id, &routerID, &username, &online, &ip); err != nil {
			continue
		}
		out = append(out, map[string]any{
			"id": id, "router_id": routerID, "pppoe_username": username,
			"online": online == 1, "ip_address": ip,
		})
	}
	return out
}

var _ = support.NowStr
