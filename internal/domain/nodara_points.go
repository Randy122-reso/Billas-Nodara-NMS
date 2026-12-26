package domain

import (
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// NodaraNodeService: CRUD node topologi, mentitik, waris wilayah, suffix,
// kode tampil ODP, assign pelanggan, jendela perawatan, geocode, import/export
// CSV (kontrak §12.11).
type NodaraNodeService struct{ Core }

// Error khusus yang dipetakan ke status HTTP kontrak §14.13.
type ErrKonflik struct{ Alasan string }

func (e *ErrKonflik) Error() string { return e.Alasan }

type ErrTerlaluBesar struct{ Alasan string }

func (e *ErrTerlaluBesar) Error() string { return e.Alasan }

// NodaraNode satu baris network_nodes beserta status terakhir.
type NodaraNode struct {
	ID            int64
	RouterID      int64
	ParentID      int64
	OLTDeviceID   int64
	Type          string
	Nama          string
	Wilayah       string
	WilayahManual bool
	Lat           *float64
	Lng           *float64
	Suffix        string
	UrutWilayah   int
	KodeTampil    string
	KapasitasPort *int
	Catatan       string
	CreatedAt     string
	UpdatedAt     string
}

// NodeForm input buat/ubah node (form action create/update).
type NodeForm struct {
	ID            int64
	RouterID      int64
	ParentID      int64
	OLTDeviceID   int64
	Type          string
	Nama          string
	Wilayah       string
	WilayahManual bool
	Koordinat     string // teks paste: lat,lng / lat lng / URL peta
	Lat           *float64
	Lng           *float64
	KapasitasPort *int
	Catatan       string
}

// PointResult hasil menyimpan titik.
type PointResult struct {
	Lat     float64 `json:"lat"`
	Lng     float64 `json:"lng"`
	Wilayah string  `json:"wilayah"`
	Suffix  string  `json:"suffix,omitempty"`
	Kode    string  `json:"kode_tampil,omitempty"`
	Urut    int     `json:"urut_wilayah,omitempty"`
	Sumber  string  `json:"sumber_wilayah,omitempty"`
}

// validNodeTypes hierarki tertutup olt -> pon -> odc -> odp.
var validNodeTypes = map[string]bool{"olt": true, "pon": true, "odc": true, "odp": true}

func parentTypeAllowed(childType, parentType string) bool {
	if parentType == "" {
		return childType == "olt"
	}
	switch childType {
	case "pon":
		return parentType == "olt"
	case "odc":
		return parentType == "pon"
	case "odp":
		return parentType == "odc" || parentType == "pon"
	}
	return false
}

// GetNode membaca 1 node.
func (s *NodaraNodeService) GetNode(ctx context.Context, id int64) (*NodaraNode, error) {
	var n NodaraNode
	var parent, olt sql.NullInt64
	var lat, lng sql.NullFloat64
	var manual int
	var urut sql.NullInt64
	var kap sql.NullInt64
	err := s.DB.Read.QueryRowContext(ctx, `SELECT id, router_id, parent_id, olt_device_id, type, nama,
		wilayah, wilayah_manual, lat, lng, suffix, urut_wilayah, kode_tampil, kapasitas_port,
		catatan, COALESCE(created_at,''), COALESCE(updated_at,'')
		FROM network_nodes WHERE id=? AND deleted_at IS NULL`, id).
		Scan(&n.ID, &n.RouterID, &parent, &olt, &n.Type, &n.Nama, &n.Wilayah, &manual,
			&lat, &lng, &n.Suffix, &urut, &n.KodeTampil, &kap, &n.Catatan, &n.CreatedAt, &n.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, &ErrDitolak{Alasan: "node tidak ditemukan"}
	}
	if err != nil {
		return nil, err
	}
	n.ParentID = parent.Int64
	n.OLTDeviceID = olt.Int64
	n.WilayahManual = manual == 1
	if lat.Valid {
		v := lat.Float64
		n.Lat = &v
	}
	if lng.Valid {
		v := lng.Float64
		n.Lng = &v
	}
	if urut.Valid {
		n.UrutWilayah = int(urut.Int64)
	}
	if kap.Valid {
		v := int(kap.Int64)
		n.KapasitasPort = &v
	}
	return &n, nil
}

// ListNodes daftar node non-deleted.
func (s *NodaraNodeService) ListNodes(ctx context.Context) ([]NodaraNode, error) {
	rows, err := s.DB.Read.QueryContext(ctx, `SELECT id, router_id, parent_id, olt_device_id, type, nama,
		wilayah, wilayah_manual, lat, lng, suffix, urut_wilayah, kode_tampil, kapasitas_port,
		catatan, COALESCE(created_at,''), COALESCE(updated_at,'')
		FROM network_nodes WHERE deleted_at IS NULL ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []NodaraNode
	for rows.Next() {
		var n NodaraNode
		var parent, olt, urut, kap sql.NullInt64
		var lat, lng sql.NullFloat64
		var manual int
		if err := rows.Scan(&n.ID, &n.RouterID, &parent, &olt, &n.Type, &n.Nama,
			&n.Wilayah, &manual, &lat, &lng, &n.Suffix, &urut, &n.KodeTampil, &kap,
			&n.Catatan, &n.CreatedAt, &n.UpdatedAt); err != nil {
			return nil, err
		}
		n.ParentID = parent.Int64
		n.OLTDeviceID = olt.Int64
		n.WilayahManual = manual == 1
		if lat.Valid {
			v := lat.Float64
			n.Lat = &v
		}
		if lng.Valid {
			v := lng.Float64
			n.Lng = &v
		}
		if urut.Valid {
			n.UrutWilayah = int(urut.Int64)
		}
		if kap.Valid {
			v := int(kap.Int64)
			n.KapasitasPort = &v
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// CreateNode action create: validasi hierarki, router, koordinat, waris
// wilayah, suffix, kode tampil ODP dalam 1 transaksi.
func (s *NodaraNodeService) CreateNode(ctx context.Context, f NodeForm, actorID int64, ip string) (int64, error) {
	if !validNodeTypes[f.Type] {
		return 0, &ErrValidasi{Field: "type", Pesan: "tipe node harus olt, pon, odc, atau odp"}
	}
	if strings.TrimSpace(f.Nama) == "" {
		return 0, &ErrValidasi{Field: "nama", Pesan: "nama node wajib diisi"}
	}
	if f.RouterID <= 0 {
		return 0, &ErrValidasi{Field: "router_id", Pesan: "router wajib dipilih"}
	}
	var routerExists int
	if err := s.DB.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM routers WHERE id=?`, f.RouterID).Scan(&routerExists); err != nil || routerExists == 0 {
		return 0, &ErrValidasi{Field: "router_id", Pesan: "router tidak ditemukan"}
	}
	if err := s.validParent(ctx, f.Type, f.RouterID, f.ParentID, 0); err != nil {
		return 0, err
	}
	lat, lng, hasPoint, err := parseNodePoint(f)
	if err != nil {
		return 0, err
	}
	wilayah := strings.TrimSpace(f.Wilayah)
	wilayahManual := f.WilayahManual && wilayah != ""
	sumberWilayah := ""
	if hasPoint && !wilayahManual {
		if wilayah == "" {
			saran, src := s.suggestWilayahLocal(ctx, *lat, *lng)
			if saran != "" {
				wilayah = saran
				sumberWilayah = src
			}
		}
	}

	tx, err := s.DB.Write.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	suffix := ""
	urut := 0
	kode := ""
	if hasPoint {
		suffix, err = suffixUntukTx(ctx, tx, "node", f.RouterID, f.Type, wilayah, *lat, *lng, 0, s.Env.NodaraSuffixRadiusM)
		if err != nil {
			return 0, err
		}
	}
	if f.Type == "odp" {
		urut, err = nextUrutWilayahTx(ctx, tx, f.RouterID, wilayah)
		if err != nil {
			return 0, err
		}
		if wilayah == "" {
			kode = ""
		} else {
			kode = KodeTampilODP(wilayah, urut, suffix)
		}
	}
	now := support.NowStr()
	var latV, lngV any
	if hasPoint {
		latV, lngV = *lat, *lng
	}
	var urutV any
	if f.Type == "odp" {
		urutV = urut
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO network_nodes
		(router_id,parent_id,olt_device_id,type,nama,wilayah,wilayah_manual,lat,lng,suffix,urut_wilayah,
		 kode_tampil,kapasitas_port,catatan,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		f.RouterID, nullID(f.ParentID), nullID(f.OLTDeviceID), f.Type, strings.TrimSpace(f.Nama),
		wilayah, boolInt(wilayahManual), latV, lngV, suffix, urutV, kode, kapasitasVal(f.KapasitasPort),
		strings.TrimSpace(f.Catatan), now, now)
	if err != nil {
		return 0, mapErr(err)
	}
	id, _ := res.LastInsertId()
	meta := fmt.Sprintf(`{"type":%q,"nama":%q,"router_id":%d}`, f.Type, strings.TrimSpace(f.Nama), f.RouterID)
	if err := s.S.Audit.Write(ctx, tx, "admin", actorID, ActNodaraNodeCreated, "network_node", id, meta, ip); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	_ = sumberWilayah
	s.S.Nodara.RefreshEngine(ctx)
	s.S.Nodara.InvalidateSnapshot()
	return id, nil
}

// UpdateNode action update: ubah atribut node; titik/wilayah baru menghitung
// suffix baru tanpa menggeser suffix lama node lain.
func (s *NodaraNodeService) UpdateNode(ctx context.Context, f NodeForm, actorID int64, ip string) error {
	if f.ID <= 0 {
		return &ErrValidasi{Field: "id", Pesan: "id node wajib diisi"}
	}
	cur, err := s.GetNode(ctx, f.ID)
	if err != nil {
		return err
	}
	if strings.TrimSpace(f.Nama) == "" {
		return &ErrValidasi{Field: "nama", Pesan: "nama node wajib diisi"}
	}
	if f.RouterID <= 0 {
		f.RouterID = cur.RouterID
	}
	if f.RouterID != cur.RouterID {
		return &ErrDitolak{Alasan: "router node tidak boleh dipindah"}
	}
	if err := s.validParent(ctx, cur.Type, cur.RouterID, f.ParentID, f.ID); err != nil {
		return err
	}
	lat, lng, hasPoint, err := parseNodePoint(f)
	if err != nil {
		return err
	}
	// Bila koordinat tidak diisi di form update dan tidak ada paste, pakai
	// koordinat lama.
	if !hasPoint && cur.Lat != nil && cur.Lng != nil && strings.TrimSpace(f.Koordinat) == "" {
		lat, lng, hasPoint = cur.Lat, cur.Lng, true
	}
	wilayah := strings.TrimSpace(f.Wilayah)
	if wilayah == "" {
		wilayah = cur.Wilayah
	}
	wilayahManual := f.WilayahManual && wilayah != ""
	if hasPoint && !wilayahManual && strings.TrimSpace(f.Wilayah) == "" {
		if cur.WilayahManual {
			wilayah = cur.Wilayah
			wilayahManual = true
		} else if saran, _ := s.suggestWilayahLocal(ctx, *lat, *lng); saran != "" {
			wilayah = saran
		}
	}

	tx, err := s.DB.Write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	suffix := cur.Suffix
	urut := cur.UrutWilayah
	kode := cur.KodeTampil
	pointChanged := hasPoint && (cur.Lat == nil || cur.Lng == nil || *cur.Lat != *lat || *cur.Lng != *lng ||
		cur.Wilayah != wilayah || cur.Type != f.Type)
	if pointChanged && hasPoint {
		suffix, err = suffixUntukTx(ctx, tx, "node", cur.RouterID, cur.Type, wilayah, *lat, *lng, cur.ID, s.Env.NodaraSuffixRadiusM)
		if err != nil {
			return err
		}
	}
	if f.Type == "" {
		f.Type = cur.Type
	}
	if cur.Type == "odp" {
		if urut == 0 && wilayah != "" {
			urut, err = nextUrutWilayahTx(ctx, tx, cur.RouterID, wilayah)
			if err != nil {
				return err
			}
		}
		if wilayah != "" {
			kode = KodeTampilODP(wilayah, urut, suffix)
		} else {
			kode = ""
		}
	}
	now := support.NowStr()
	var latV, lngV any
	if hasPoint {
		latV, lngV = *lat, *lng
	}
	var urutV any
	if urut > 0 {
		urutV = urut
	}
	if _, err := tx.ExecContext(ctx, `UPDATE network_nodes SET parent_id=?, olt_device_id=?, nama=?, wilayah=?,
		wilayah_manual=?, lat=?, lng=?, suffix=?, urut_wilayah=?, kode_tampil=?, kapasitas_port=?,
		catatan=?, updated_at=? WHERE id=? AND deleted_at IS NULL`,
		nullID(f.ParentID), nullID(f.OLTDeviceID), strings.TrimSpace(f.Nama), wilayah,
		boolInt(wilayahManual), latV, lngV, suffix, urutV, kode, kapasitasVal(f.KapasitasPort),
		strings.TrimSpace(f.Catatan), now, cur.ID); err != nil {
		return mapErr(err)
	}
	meta := fmt.Sprintf(`{"type":%q,"nama":%q}`, cur.Type, strings.TrimSpace(f.Nama))
	if err := s.S.Audit.Write(ctx, tx, "admin", actorID, ActNodaraNodeUpdated, "network_node", cur.ID, meta, ip); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.S.Nodara.RefreshEngine(ctx)
	s.S.Nodara.InvalidateSnapshot()
	return nil
}

// DeleteNode soft delete hanya jika node kosong (tanpa anak dan pelanggan).
func (s *NodaraNodeService) DeleteNode(ctx context.Context, id, actorID int64, ip string) error {
	n, err := s.GetNode(ctx, id)
	if err != nil {
		return err
	}
	var children int
	if err := s.DB.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM network_nodes WHERE parent_id=? AND deleted_at IS NULL`, id).Scan(&children); err != nil {
		return err
	}
	if children > 0 {
		return &ErrKonflik{Alasan: "node masih punya anak; pindahkan atau hapus anak dulu"}
	}
	var cust int
	if err := s.DB.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM customers WHERE odp_id=?`, id).Scan(&cust); err != nil {
		return err
	}
	if cust > 0 {
		return &ErrKonflik{Alasan: "node masih berisi pelanggan; lepas assign pelanggan dulu"}
	}
	var ep int
	_ = s.DB.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM monitored_endpoints WHERE odp_id=? AND deleted_at IS NULL`, id).Scan(&ep)
	if ep > 0 {
		return &ErrKonflik{Alasan: "node masih dipakai endpoint statis"}
	}
	now := support.NowStr()
	tx, err := s.DB.Write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `UPDATE network_nodes SET deleted_at=?, updated_at=? WHERE id=? AND deleted_at IS NULL`, now, now, id); err != nil {
		return err
	}
	_, _ = tx.ExecContext(ctx, `DELETE FROM node_status_state WHERE node_id=?`, id)
	meta := fmt.Sprintf(`{"type":%q,"nama":%q}`, n.Type, n.Nama)
	if err := s.S.Audit.Write(ctx, tx, "admin", actorID, ActNodaraNodeDeleted, "network_node", id, meta, ip); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.S.Nodara.RefreshEngine(ctx)
	s.S.Nodara.InvalidateSnapshot()
	return nil
}

func (s *NodaraNodeService) validParent(ctx context.Context, childType string, routerID, parentID, selfID int64) error {
	if parentID == 0 {
		if childType != "olt" {
			return &ErrValidasi{Field: "parent_id", Pesan: "node " + childType + " wajib punya induk sesuai hierarki olt -> pon -> odc -> odp"}
		}
		return nil
	}
	if parentID == selfID {
		return &ErrValidasi{Field: "parent_id", Pesan: "node tidak boleh menjadi induk dirinya sendiri"}
	}
	var pType string
	var pRouter int64
	err := s.DB.Read.QueryRowContext(ctx, `SELECT type, router_id FROM network_nodes WHERE id=? AND deleted_at IS NULL`, parentID).
		Scan(&pType, &pRouter)
	if errors.Is(err, sql.ErrNoRows) {
		return &ErrValidasi{Field: "parent_id", Pesan: "induk tidak ditemukan"}
	}
	if err != nil {
		return err
	}
	if pRouter != routerID {
		return &ErrDitolak{Alasan: "node dan induk harus satu router"}
	}
	if !parentTypeAllowed(childType, pType) {
		return &ErrValidasi{Field: "parent_id", Pesan: fmt.Sprintf("hierarki tidak sah: %s di bawah %s", childType, pType)}
	}
	// Tolak siklus: telusuri rantai induk.
	cur := parentID
	for depth := 0; cur != 0 && depth < 1000; depth++ {
		if cur == selfID {
			return &ErrValidasi{Field: "parent_id", Pesan: "siklus induk ditolak"}
		}
		var next sql.NullInt64
		if err := s.DB.Read.QueryRowContext(ctx, `SELECT parent_id FROM network_nodes WHERE id=?`, cur).Scan(&next); err != nil {
			break
		}
		cur = next.Int64
	}
	return nil
}

func parseNodePoint(f NodeForm) (*float64, *float64, bool, error) {
	if strings.TrimSpace(f.Koordinat) != "" {
		lat, lng, err := ParseKoordinat(f.Koordinat)
		if err != nil {
			return nil, nil, false, &ErrValidasi{Field: "koordinat", Pesan: err.Error()}
		}
		return &lat, &lng, true, nil
	}
	if f.Lat != nil && f.Lng != nil {
		lat, lng, err := validasiKoordinat(*f.Lat, *f.Lng)
		if err != nil {
			return nil, nil, false, &ErrValidasi{Field: "koordinat", Pesan: err.Error()}
		}
		return &lat, &lng, true, nil
	}
	return nil, nil, false, nil
}

func kapasitasVal(p *int) any {
	if p == nil || *p <= 0 {
		return nil
	}
	return *p
}

func mapErr(err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	if strings.Contains(msg, "UNIQUE constraint failed: network_nodes.router_id, network_nodes.kode_tampil") {
		return &ErrKonflik{Alasan: "kode tampil node bentrok"}
	}
	if strings.Contains(msg, "UNIQUE constraint failed: customers.pppoe_username") {
		return &ErrKonflik{Alasan: "username PPPoE sudah dipakai"}
	}
	return err
}

// nextUrutWilayahTx nomor berikutnya yang belum pernah dipakai wilayah+router
// (tidak pernah dihitung ulang dari jumlah baris; termasuk node soft-deleted).
func nextUrutWilayahTx(ctx context.Context, tx *sql.Tx, routerID int64, wilayah string) (int, error) {
	var max int
	rows, err := tx.QueryContext(ctx, `SELECT COALESCE(MAX(urut_wilayah),0) FROM network_nodes
		WHERE router_id=? AND wilayah=? AND type='odp'`, routerID, wilayah)
	if err != nil {
		return 0, err
	}
	if rows.Next() {
		_ = rows.Scan(&max)
	}
	rows.Close()
	return max + 1, nil
}

// suffixUntukTx mencari suffix kosong,A..Z,AA untuk titik sejenis+wilayah+router
// dalam radius meter. suffix lama tidak pernah digeser/dipakai ulang.
func suffixUntukTx(ctx context.Context, tx *sql.Tx, kind string, routerID int64, nodeType, wilayah string, lat, lng float64, excludeID int64, radiusM int) (string, error) {
	if radiusM <= 0 {
		radiusM = 30
	}
	used := map[string]bool{}
	switch kind {
	case "node":
		rows, err := tx.QueryContext(ctx, `SELECT id, COALESCE(suffix,''), lat, lng FROM network_nodes
			WHERE router_id=? AND type=? AND wilayah=? AND lat IS NOT NULL AND lng IS NOT NULL AND deleted_at IS NULL`,
			routerID, nodeType, wilayah)
		if err != nil {
			return "", err
		}
		for rows.Next() {
			var id int64
			var sfx string
			var la, ln float64
			if err := rows.Scan(&id, &sfx, &la, &ln); err != nil {
				rows.Close()
				return "", err
			}
			if id == excludeID {
				continue
			}
			if HaversineMeters(lat, lng, la, ln) <= float64(radiusM) {
				used[strings.ToUpper(sfx)] = true
			}
		}
		rows.Close()
	case "customer":
		rows, err := tx.QueryContext(ctx, `SELECT id, COALESCE(suffix,''), lat, lng FROM customers
			WHERE router_id=? AND wilayah=? AND lat IS NOT NULL AND lng IS NOT NULL`, routerID, wilayah)
		if err != nil {
			return "", err
		}
		for rows.Next() {
			var id int64
			var sfx string
			var la, ln float64
			if err := rows.Scan(&id, &sfx, &la, &ln); err != nil {
				rows.Close()
				return "", err
			}
			if id == excludeID {
				continue
			}
			if HaversineMeters(lat, lng, la, ln) <= float64(radiusM) {
				used[strings.ToUpper(sfx)] = true
			}
		}
		rows.Close()
	}
	for n := 0; n < 100000; n++ {
		sfx := SuffixFor(n)
		if !used[strings.ToUpper(sfx)] {
			return sfx, nil
		}
	}
	return "", fmt.Errorf("suffix penuh")
}

// PointCustomer menyimpan titik pelanggan, waris wilayah, koreksi manual.
func (s *NodaraNodeService) PointCustomer(ctx context.Context, customerID int64, koordinat string, latIn, lngIn *float64, wilayah string, wilayahManual bool, accuracyM float64, confirmGPS bool, actorID int64, ip string) (*PointResult, error) {
	if accuracyM > 50 && !confirmGPS {
		return nil, &ErrValidasi{Field: "gps_confirm", Pesan: "akurasi GPS di atas 50 meter; konfirmasi eksplisit diperlukan"}
	}
	var lat, lng float64
	if strings.TrimSpace(koordinat) != "" {
		var err error
		lat, lng, err = ParseKoordinat(koordinat)
		if err != nil {
			return nil, &ErrValidasi{Field: "koordinat", Pesan: err.Error()}
		}
	} else if latIn != nil && lngIn != nil {
		var err error
		lat, lng, err = validasiKoordinat(*latIn, *lngIn)
		if err != nil {
			return nil, &ErrValidasi{Field: "koordinat", Pesan: err.Error()}
		}
	} else {
		return nil, &ErrValidasi{Field: "koordinat", Pesan: "koordinat wajib diisi pada field koordinat"}
	}
	var routerID int64
	var curWilayah string
	var curManual int
	err := s.DB.Read.QueryRowContext(ctx, `SELECT COALESCE(router_id,0), COALESCE(wilayah,''), COALESCE(wilayah_manual,0) FROM customers WHERE id=?`, customerID).
		Scan(&routerID, &curWilayah, &curManual)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, &ErrDitolak{Alasan: "customer tidak ditemukan"}
	}
	if err != nil {
		return nil, err
	}
	wilayah = strings.TrimSpace(wilayah)
	manual := wilayahManual && wilayah != ""
	sumber := ""
	if !manual {
		if wilayah == "" && curManual == 1 && curWilayah != "" {
			wilayah = curWilayah
			manual = true
			sumber = "manual"
		} else if wilayah == "" {
			saran, src := s.suggestWilayahLocal(ctx, lat, lng)
			if saran != "" {
				wilayah = saran
				sumber = src
			}
		}
	} else {
		sumber = "manual"
	}
	tx, err := s.DB.Write.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	sfx := ""
	if routerID > 0 && wilayah != "" {
		sfx, err = suffixUntukTx(ctx, tx, "customer", routerID, "", wilayah, lat, lng, customerID, s.Env.NodaraSuffixRadiusM)
		if err != nil {
			return nil, err
		}
	}
	now := support.NowStr()
	if _, err := tx.ExecContext(ctx, `UPDATE customers SET lat=?, lng=?, wilayah=?, wilayah_manual=?, suffix=?, updated_at=? WHERE id=?`,
		lat, lng, wilayah, boolInt(manual), sfx, now, customerID); err != nil {
		return nil, err
	}
	meta := fmt.Sprintf(`{"lat":%.6f,"lng":%.6f,"wilayah":%q,"manual":%v}`, lat, lng, wilayah, manual)
	if err := s.S.Audit.Write(ctx, tx, "admin", actorID, ActNodaraPointSaved, "customer", customerID, meta, ip); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	s.S.Nodara.InvalidateSnapshot()
	return &PointResult{Lat: lat, Lng: lng, Wilayah: wilayah, Suffix: sfx, Sumber: sumber}, nil
}

// AssignCustomer assign/lepas pelanggan ke ODP + ikut_hitung.
func (s *NodaraNodeService) AssignCustomer(ctx context.Context, customerID, odpID int64, ikutHitung *bool, actorID int64, ip string) error {
	var custRouter sql.NullInt64
	err := s.DB.Read.QueryRowContext(ctx, `SELECT router_id FROM customers WHERE id=?`, customerID).Scan(&custRouter)
	if errors.Is(err, sql.ErrNoRows) {
		return &ErrDitolak{Alasan: "customer tidak ditemukan"}
	}
	if err != nil {
		return err
	}
	tx, err := s.DB.Write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	action := ActNodaraUnassigned
	if odpID > 0 {
		var nodeRouter int64
		var nodeType string
		err := tx.QueryRowContext(ctx, `SELECT router_id, type FROM network_nodes WHERE id=? AND deleted_at IS NULL`, odpID).Scan(&nodeRouter, &nodeType)
		if errors.Is(err, sql.ErrNoRows) {
			return &ErrDitolak{Alasan: "ODP tidak ditemukan"}
		}
		if err != nil {
			return err
		}
		if nodeType != "odp" {
			return &ErrDitolak{Alasan: "assign hanya ke node bertipe ODP"}
		}
		if !custRouter.Valid || custRouter.Int64 != nodeRouter {
			return &ErrKonflik{Alasan: "pelanggan dan ODP harus satu router"}
		}
		action = ActNodaraAssigned
	}
	if ikutHitung != nil {
		if _, err := tx.ExecContext(ctx, `UPDATE customers SET odp_id=?, ikut_hitung=?, updated_at=? WHERE id=?`,
			nullID(odpID), boolInt(*ikutHitung), support.NowStr(), customerID); err != nil {
			return err
		}
	} else {
		if _, err := tx.ExecContext(ctx, `UPDATE customers SET odp_id=?, updated_at=? WHERE id=?`,
			nullID(odpID), support.NowStr(), customerID); err != nil {
			return err
		}
	}
	meta := fmt.Sprintf(`{"customer_id":%d,"odp_id":%d}`, customerID, odpID)
	if err := s.S.Audit.Write(ctx, tx, "admin", actorID, action, "customer", customerID, meta, ip); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.S.Nodara.RefreshEngine(ctx)
	s.S.Nodara.InvalidateSnapshot()
	return nil
}

// AssignBulk 1 transaksi all-or-nothing; beda router menolak seluruh assign
// dengan daftar pelanggan bermasalah.
func (s *NodaraNodeService) AssignBulk(ctx context.Context, odpID int64, customerIDs []int64, ikutHitung *bool, actorID int64, ip string) error {
	if len(customerIDs) == 0 {
		return &ErrValidasi{Field: "customer_ids", Pesan: "pilih minimal 1 pelanggan"}
	}
	tx, err := s.DB.Write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var nodeRouter int64
	var nodeType string
	err = tx.QueryRowContext(ctx, `SELECT router_id, type FROM network_nodes WHERE id=? AND deleted_at IS NULL`, odpID).Scan(&nodeRouter, &nodeType)
	if errors.Is(err, sql.ErrNoRows) {
		return &ErrDitolak{Alasan: "ODP tidak ditemukan"}
	}
	if err != nil {
		return err
	}
	if nodeType != "odp" {
		return &ErrDitolak{Alasan: "assign hanya ke node bertipe ODP"}
	}
	type bad struct {
		ID     int64  `json:"id"`
		Alasan string `json:"alasan"`
	}
	var problems []bad
	for _, cid := range customerIDs {
		var cr sql.NullInt64
		err := tx.QueryRowContext(ctx, `SELECT router_id FROM customers WHERE id=?`, cid).Scan(&cr)
		if errors.Is(err, sql.ErrNoRows) {
			problems = append(problems, bad{ID: cid, Alasan: "tidak ditemukan"})
			continue
		}
		if err != nil {
			return err
		}
		if !cr.Valid || cr.Int64 != nodeRouter {
			problems = append(problems, bad{ID: cid, Alasan: "beda router dengan ODP"})
		}
	}
	if len(problems) > 0 {
		b, _ := json.Marshal(problems)
		return &ErrKonflik{Alasan: "assign dibatalkan seluruhnya; pelanggan bermasalah: " + string(b)}
	}
	now := support.NowStr()
	for _, cid := range customerIDs {
		if ikutHitung != nil {
			if _, err := tx.ExecContext(ctx, `UPDATE customers SET odp_id=?, ikut_hitung=?, updated_at=? WHERE id=?`,
				odpID, boolInt(*ikutHitung), now, cid); err != nil {
				return err
			}
		} else {
			if _, err := tx.ExecContext(ctx, `UPDATE customers SET odp_id=?, updated_at=? WHERE id=?`, odpID, now, cid); err != nil {
				return err
			}
		}
	}
	meta := fmt.Sprintf(`{"odp_id":%d,"jumlah":%d}`, odpID, len(customerIDs))
	if err := s.S.Audit.Write(ctx, tx, "admin", actorID, ActNodaraAssigned, "network_node", odpID, meta, ip); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.S.Nodara.RefreshEngine(ctx)
	s.S.Nodara.InvalidateSnapshot()
	return nil
}

// UpdateMonitor ubah monitor_label dan monitor_note pelanggan.
func (s *NodaraNodeService) UpdateMonitor(ctx context.Context, customerID int64, label, note string, actorID int64, ip string) error {
	var exists int
	if err := s.DB.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM customers WHERE id=?`, customerID).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return &ErrDitolak{Alasan: "customer tidak ditemukan"}
	}
	if len(label) > 120 {
		label = label[:120]
	}
	if len(note) > 500 {
		note = note[:500]
	}
	tx, err := s.DB.Write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `UPDATE customers SET monitor_label=?, monitor_note=?, updated_at=? WHERE id=?`,
		strings.TrimSpace(label), strings.TrimSpace(note), support.NowStr(), customerID); err != nil {
		return err
	}
	if err := s.S.Audit.Write(ctx, tx, "admin", actorID, ActNodaraCustomerMonitor, "customer", customerID,
		fmt.Sprintf(`{"label":%q}`, strings.TrimSpace(label)), ip); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.S.Nodara.InvalidateSnapshot()
	return nil
}

// MaintenanceWindow satu baris maintenance_windows.
type MaintenanceWindow struct {
	ID        int64  `json:"id"`
	NodeID    int64  `json:"node_id"`
	MulaiAt   string `json:"mulai_at"`
	SelesaiAt string `json:"selesai_at"`
	Alasan    string `json:"alasan"`
}

// CreateMaintenance buat jendela perawatan node.
func (s *NodaraNodeService) CreateMaintenance(ctx context.Context, nodeID int64, mulai, selesai, alasan string, actorID int64, ip string) (int64, error) {
	if nodeID <= 0 {
		return 0, &ErrValidasi{Field: "node_id", Pesan: "node wajib dipilih"}
	}
	if _, err := s.GetNode(ctx, nodeID); err != nil {
		return 0, err
	}
	mt, err1 := parseWaktuForm(mulai)
	st, err2 := parseWaktuForm(selesai)
	if err1 != nil || err2 != nil {
		return 0, &ErrValidasi{Field: "mulai_at", Pesan: "waktu mulai/selesai tidak valid (YYYY-MM-DD HH:MM:SS)"}
	}
	if !st.After(mt) {
		return 0, &ErrValidasi{Field: "selesai_at", Pesan: "waktu selesai harus setelah waktu mulai"}
	}
	tx, err := s.DB.Write.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `INSERT INTO maintenance_windows(node_id, mulai_at, selesai_at, alasan, created_by, created_at)
		VALUES(?,?,?,?,?,?)`, nodeID, support.FormatWaktu(mt), support.FormatWaktu(st), strings.TrimSpace(alasan), nullID(actorID), support.NowStr())
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	if err := s.S.Audit.Write(ctx, tx, "admin", actorID, ActNodaraMaintenanceCreate, "network_node", nodeID,
		fmt.Sprintf(`{"maintenance_id":%d}`, id), ip); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	s.S.Nodara.InvalidateSnapshot()
	return id, nil
}

// DeleteMaintenance hapus jendela perawatan.
func (s *NodaraNodeService) DeleteMaintenance(ctx context.Context, id int64) error {
	res, err := s.DB.Write.ExecContext(ctx, `DELETE FROM maintenance_windows WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return &ErrDitolak{Alasan: "jendela perawatan tidak ditemukan"}
	}
	s.S.Nodara.InvalidateSnapshot()
	return nil
}

func parseWaktuForm(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, fmt.Errorf("kosong")
	}
	if t, err := support.ParseWaktu(s); err == nil {
		return t, nil
	}
	for _, layout := range []string{"2006-01-02T15:04", "2006-01-02T15:04:05", "2006-01-02 15:04"} {
		if t, err := time.ParseInLocation(layout, s, support.Jakarta); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("format waktu salah")
}

// -----------------------------------------------------------------------------
// Waris wilayah & geocode (candidate dari cache memori/DB, Nominatim <=1/s)
// -----------------------------------------------------------------------------

// suggestWilayahLocal mencari titik berwilayah terdekat dalam radius waris,
// lalu geocode_cache. Tidak pernah memanggil jaringan (dipakai saat simpan).
func (s *NodaraNodeService) suggestWilayahLocal(ctx context.Context, lat, lng float64) (string, string) {
	radius := float64(s.Env.NodaraInheritRadiusM)
	if radius <= 0 {
		radius = 300
	}
	best := ""
	bestDist := radius + 1
	check := func(w string, la, ln float64) {
		if strings.TrimSpace(w) == "" {
			return
		}
		d := HaversineMeters(lat, lng, la, ln)
		if d <= radius && d < bestDist {
			bestDist = d
			best = w
		}
	}
	if rows, err := s.DB.Read.QueryContext(ctx, `SELECT wilayah, lat, lng FROM network_nodes
		WHERE deleted_at IS NULL AND wilayah<>'' AND lat IS NOT NULL AND lng IS NOT NULL`); err == nil {
		for rows.Next() {
			var w string
			var la, ln float64
			if rows.Scan(&w, &la, &ln) == nil {
				check(w, la, ln)
			}
		}
		rows.Close()
	}
	if rows, err := s.DB.Read.QueryContext(ctx, `SELECT wilayah, lat, lng FROM customers
		WHERE wilayah<>'' AND lat IS NOT NULL AND lng IS NOT NULL`); err == nil {
		for rows.Next() {
			var w string
			var la, ln float64
			if rows.Scan(&w, &la, &ln) == nil {
				check(w, la, ln)
			}
		}
		rows.Close()
	}
	if rows, err := s.DB.Read.QueryContext(ctx, `SELECT wilayah, lat, lng FROM monitored_endpoints
		WHERE deleted_at IS NULL AND wilayah<>'' AND lat IS NOT NULL AND lng IS NOT NULL`); err == nil {
		for rows.Next() {
			var w string
			var la, ln float64
			if rows.Scan(&w, &la, &ln) == nil {
				check(w, la, ln)
			}
		}
		rows.Close()
	}
	if best != "" {
		return best, "inherit"
	}
	if w, ok := s.geocodeCacheLookup(ctx, lat, lng); ok {
		return w, "cache"
	}
	return "", ""
}

func roundCoord(v float64) float64 {
	return float64(int64(v*10000+func() float64 {
		if v < 0 {
			return -0.5
		}
		return 0.5
	}())) / 10000
}

func (s *NodaraNodeService) geocodeCacheLookup(ctx context.Context, lat, lng float64) (string, bool) {
	la, ln := roundCoord(lat), roundCoord(lng)
	var hasil string
	err := s.DB.Read.QueryRowContext(ctx, `SELECT hasil_json FROM geocode_cache
		WHERE provider='nominatim' AND lat_bulat=? AND lng_bulat=? ORDER BY id DESC LIMIT 1`, la, ln).Scan(&hasil)
	if err != nil {
		return "", false
	}
	var h struct {
		Wilayah string `json:"wilayah"`
	}
	if json.Unmarshal([]byte(hasil), &h) == nil && h.Wilayah != "" {
		return h.Wilayah, true
	}
	return "", false
}

var (
	geocodeMu       sync.Mutex
	geocodeLastCall time.Time
)

var geocodeHTTPClient = &http.Client{Timeout: 5 * time.Second}

// SuggestWilayah menghasilkan saran wilayah untuk koordinat: waris radius,
// cache geocode, lalu Nominatim maksimal 1 panggilan per detik global.
// Kegagalan provider mengembalikan ErrProvider dengan pesan wilayah bisa
// diisi manual (dipetakan 502 oleh handler).
func (s *NodaraNodeService) SuggestWilayah(ctx context.Context, lat, lng float64) (string, string, error) {
	if _, _, err := validasiKoordinat(lat, lng); err != nil {
		return "", "", &ErrValidasi{Field: "koordinat", Pesan: err.Error()}
	}
	if w, src := s.suggestWilayahLocal(ctx, lat, lng); w != "" {
		return w, src, nil
	}
	enabled := s.Env.NodaraGeoEnabled && s.S.Settings.BoolKey(ctx, "nodara.geocode_enabled", s.Env.NodaraGeoEnabled)
	if !enabled {
		return "", "", &ErrProvider{Alasan: "geocode nonaktif — wilayah bisa diisi manual"}
	}
	// Batas 1 panggilan provider per detik global.
	geocodeMu.Lock()
	if wait := time.Second - time.Since(geocodeLastCall); wait > 0 {
		geocodeMu.Unlock()
		select {
		case <-ctx.Done():
			return "", "", &ErrProvider{Alasan: "geocode dibatalkan — wilayah bisa diisi manual"}
		case <-time.After(wait):
		}
		geocodeMu.Lock()
	}
	geocodeLastCall = time.Now()
	geocodeMu.Unlock()

	timeout := time.Duration(s.Env.NodaraGeocodeTimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	cl := &http.Client{Timeout: timeout}
	ua := s.Env.NodaraGeocodeUserAgent
	if strings.TrimSpace(ua) == "" {
		ua = "Billas-Nodara/1.0"
	}
	u := "https://nominatim.openstreetmap.org/reverse?format=jsonv2&zoom=14&lat=" +
		url.QueryEscape(strconv.FormatFloat(lat, 'f', 6, 64)) + "&lon=" + url.QueryEscape(strconv.FormatFloat(lng, 'f', 6, 64))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", "", &ErrProvider{Alasan: "geocode gagal — wilayah bisa diisi manual"}
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept-Language", "id")
	resp, err := cl.Do(req)
	if err != nil {
		return "", "", &ErrProvider{Alasan: "geocode gagal — wilayah bisa diisi manual"}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", &ErrProvider{Alasan: "geocode gagal — wilayah bisa diisi manual"}
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var body struct {
		Address map[string]string `json:"address"`
		Display string            `json:"display_name"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return "", "", &ErrProvider{Alasan: "geocode gagal — wilayah bisa diisi manual"}
	}
	wilayah := ""
	for _, k := range []string{"village", "suburb", "hamlet", "neighbourhood", "town", "city_district", "city", "municipality", "county", "state"} {
		if v := strings.TrimSpace(body.Address[k]); v != "" {
			wilayah = v
			break
		}
	}
	if wilayah == "" {
		return "", "", &ErrProvider{Alasan: "geocode tidak menemukan wilayah — wilayah bisa diisi manual"}
	}
	hasil, _ := json.Marshal(map[string]any{"wilayah": wilayah, "display": body.Display})
	la, ln := roundCoord(lat), roundCoord(lng)
	_, _ = s.DB.Write.ExecContext(ctx, `INSERT INTO geocode_cache(lat_bulat,lng_bulat,provider,hasil_json,created_at)
		VALUES(?,?,'nominatim',?,?) ON CONFLICT(provider,lat_bulat,lng_bulat) DO UPDATE SET
		hasil_json=excluded.hasil_json, created_at=excluded.created_at`, la, ln, string(hasil), support.NowStr())
	return wilayah, "nominatim", nil
}

// ErrProvider kegagalan provider eksternal (dipetakan 502).
type ErrProvider struct{ Alasan string }

func (e *ErrProvider) Error() string { return e.Alasan }

// ErrValidasi error validasi dengan nama field (dipetakan 422).
type ErrValidasi struct {
	Field string
	Pesan string
}

func (e *ErrValidasi) Error() string { return e.Pesan }

// -----------------------------------------------------------------------------
// Export/Import CSV titik
// -----------------------------------------------------------------------------

const (
	MaxImportBytes = 1 << 20
	MaxImportRows  = 5000
)

// ExportPointsCSV ekspor titik node dan pelanggan, formula injection
// dinetralkan dengan apostrof.
func (s *NodaraNodeService) ExportPointsCSV(ctx context.Context) ([]byte, error) {
	var b strings.Builder
	w := csv.NewWriter(&b)
	_ = w.Write([]string{"tipe", "id", "nama", "wilayah", "lat", "lng", "odp_id", "router_id", "suffix", "kode_tampil"})
	rows, err := s.DB.Read.QueryContext(ctx, `SELECT id, nama, COALESCE(wilayah,''), lat, lng, COALESCE(router_id,0), suffix, kode_tampil
		FROM network_nodes WHERE deleted_at IS NULL ORDER BY id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, routerID int64
		var nama, wilayah, suffix, kode string
		var lat, lng sql.NullFloat64
		if err := rows.Scan(&id, &nama, &wilayah, &lat, &lng, &routerID, &suffix, &kode); err != nil {
			rows.Close()
			return nil, err
		}
		_ = w.Write([]string{"node", strconv.FormatInt(id, 10), csvAman(nama), csvAman(wilayah),
			fmtCoord(lat), fmtCoord(lng), "", strconv.FormatInt(routerID, 10), suffix, csvAman(kode)})
	}
	rows.Close()
	rows, err = s.DB.Read.QueryContext(ctx, `SELECT id, full_name, COALESCE(wilayah,''), lat, lng, COALESCE(odp_id,0), COALESCE(router_id,0), suffix
		FROM customers ORDER BY id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, odpID, routerID int64
		var nama, wilayah, suffix string
		var lat, lng sql.NullFloat64
		if err := rows.Scan(&id, &nama, &wilayah, &lat, &lng, &odpID, &routerID, &suffix); err != nil {
			rows.Close()
			return nil, err
		}
		odp := ""
		if odpID > 0 {
			odp = strconv.FormatInt(odpID, 10)
		}
		_ = w.Write([]string{"customer", strconv.FormatInt(id, 10), csvAman(nama), csvAman(wilayah),
			fmtCoord(lat), fmtCoord(lng), odp, strconv.FormatInt(routerID, 10), suffix, ""})
	}
	rows.Close()
	w.Flush()
	return []byte("\uFEFF" + b.String()), w.Error()
}

func fmtCoord(v sql.NullFloat64) string {
	if !v.Valid {
		return ""
	}
	return strconv.FormatFloat(v.Float64, 'f', 6, 64)
}

func csvAman(v string) string {
	if v == "" {
		return ""
	}
	if v[0] == '=' || v[0] == '+' || v[0] == '-' || v[0] == '@' {
		return "'" + v
	}
	return v
}

// ImportRow hasil pratinjau 1 baris CSV.
type ImportRow struct {
	Baris  int    `json:"baris"`
	Tipe   string `json:"tipe"`
	ID     int64  `json:"id"`
	Nama   string `json:"nama"`
	Lat    string `json:"lat"`
	Lng    string `json:"lng"`
	OK     bool   `json:"ok"`
	Alasan string `json:"alasan"`
}

// ImportResult laporan import.
type ImportResult struct {
	Total      int         `json:"total"`
	Valid      int         `json:"valid"`
	Gagal      int         `json:"gagal"`
	Diterapkan int         `json:"diterapkan,omitempty"`
	Rows       []ImportRow `json:"rows"`
}

func (s *NodaraNodeService) parseImport(ctx context.Context, data []byte) ([]ImportRow, error) {
	if len(data) > MaxImportBytes {
		return nil, &ErrTerlaluBesar{Alasan: "file import melebihi 1 MiB"}
	}
	if len(data) >= 3 && string(data[:3]) == "\uFEFF" {
		data = data[3:]
	}
	rd := csv.NewReader(strings.NewReader(string(data)))
	rd.FieldsPerRecord = -1
	rd.LazyQuotes = true
	records, err := rd.ReadAll()
	if err != nil {
		return nil, &ErrValidasi{Field: "csv", Pesan: "CSV tidak bisa dibaca: " + err.Error()}
	}
	if len(records) > MaxImportRows+1 {
		return nil, &ErrTerlaluBesar{Alasan: "baris import melebihi 5.000 baris"}
	}
	if len(records) == 0 {
		return nil, &ErrValidasi{Field: "csv", Pesan: "CSV kosong"}
	}
	head := map[string]int{}
	for i, h := range records[0] {
		head[strings.ToLower(strings.TrimSpace(h))] = i
	}
	for _, need := range []string{"tipe", "id", "lat", "lng"} {
		if _, ok := head[need]; !ok {
			return nil, &ErrValidasi{Field: "csv", Pesan: "kolom wajib tidak ada: " + need + " (tipe,id,lat,lng,wilayah)"}
		}
	}
	get := func(rec []string, col string) string {
		idx, ok := head[col]
		if !ok || idx >= len(rec) {
			return ""
		}
		v := strings.TrimSpace(rec[idx])
		if strings.HasPrefix(v, "'") && len(v) > 1 && strings.ContainsAny(v[1:2], "=+-@") {
			v = v[1:]
		}
		return v
	}
	var out []ImportRow
	for i, rec := range records[1:] {
		baris := i + 2
		if len(rec) == 0 || strings.TrimSpace(strings.Join(rec, "")) == "" {
			continue
		}
		row := ImportRow{Baris: baris, Tipe: strings.ToLower(get(rec, "tipe")), Nama: get(rec, "nama")}
		id, err := strconv.ParseInt(get(rec, "id"), 10, 64)
		if err != nil || id <= 0 {
			row.Alasan = "id tidak valid"
			out = append(out, row)
			continue
		}
		row.ID = id
		latS, lngS := get(rec, "lat"), get(rec, "lng")
		lat, e1 := strconv.ParseFloat(latS, 64)
		lng, e2 := strconv.ParseFloat(lngS, 64)
		if e1 != nil || e2 != nil {
			row.Alasan = "koordinat tidak valid pada field koordinat"
			out = append(out, row)
			continue
		}
		if _, _, err := validasiKoordinat(lat, lng); err != nil {
			row.Alasan = err.Error()
			out = append(out, row)
			continue
		}
		row.Lat, row.Lng = latS, lngS
		switch row.Tipe {
		case "node":
			var exists int
			if err := s.DB.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM network_nodes WHERE id=? AND deleted_at IS NULL`, id).Scan(&exists); err != nil || exists == 0 {
				row.Alasan = "node tidak ditemukan"
			}
		case "customer":
			var exists int
			if err := s.DB.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM customers WHERE id=?`, id).Scan(&exists); err != nil || exists == 0 {
				row.Alasan = "customer tidak ditemukan"
			}
		default:
			row.Alasan = "tipe harus node atau customer"
		}
		if row.Alasan == "" {
			row.OK = true
		}
		out = append(out, row)
	}
	if len(out) > MaxImportRows {
		return nil, &ErrTerlaluBesar{Alasan: "baris import melebihi 5.000 baris"}
	}
	return out, nil
}

// PreviewImport pratinjau CSV tanpa menulis database.
func (s *NodaraNodeService) PreviewImport(ctx context.Context, data []byte) (*ImportResult, error) {
	rows, err := s.parseImport(ctx, data)
	if err != nil {
		return nil, err
	}
	res := &ImportResult{Total: len(rows), Rows: rows}
	for _, r := range rows {
		if r.OK {
			res.Valid++
		} else {
			res.Gagal++
		}
	}
	return res, nil
}

// ApplyImport menerapkan baris valid (pratinjau dulu, lalu tulis yang benar).
func (s *NodaraNodeService) ApplyImport(ctx context.Context, data []byte, actorID int64, ip string) (*ImportResult, error) {
	rows, err := s.parseImport(ctx, data)
	if err != nil {
		return nil, err
	}
	// Ambil kolom wilayah opsional (manual) dari CSV.
	rd := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(data), "\uFEFF")))
	rd.FieldsPerRecord = -1
	rd.LazyQuotes = true
	records, _ := rd.ReadAll()
	wilayahCol := -1
	tipeCol, idCol := 0, 1
	if len(records) > 0 {
		for i, h := range records[0] {
			switch strings.ToLower(strings.TrimSpace(h)) {
			case "wilayah":
				wilayahCol = i
			case "tipe":
				tipeCol = i
			case "id":
				idCol = i
			}
		}
	}
	res := &ImportResult{Total: len(rows)}
	for idx, r := range rows {
		if !r.OK {
			res.Gagal++
			res.Rows = append(res.Rows, r)
			continue
		}
		lat, _ := strconv.ParseFloat(r.Lat, 64)
		lng, _ := strconv.ParseFloat(r.Lng, 64)
		manualW := ""
		manual := false
		if wilayahCol >= 0 && idx+1 < len(records) {
			rec := records[idx+1]
			if wilayahCol < len(rec) {
				manualW = strings.TrimSpace(rec[wilayahCol])
				manual = manualW != ""
			}
		}
		_, _ = tipeCol, idCol
		var perr error
		if r.Tipe == "node" {
			perr = s.pointNodeImport(ctx, r.ID, lat, lng, manualW, manual)
		} else {
			_, perr = s.PointCustomer(ctx, r.ID, fmt.Sprintf("%.6f,%.6f", lat, lng), nil, nil, manualW, manual, 0, false, actorID, ip)
		}
		if perr != nil {
			r.OK = false
			r.Alasan = perr.Error()
			res.Gagal++
		} else {
			res.Valid++
			res.Diterapkan++
		}
		res.Rows = append(res.Rows, r)
	}
	meta := fmt.Sprintf(`{"total":%d,"diterapkan":%d}`, res.Total, res.Diterapkan)
	_ = s.S.Audit.Write(ctx, nil, "admin", actorID, ActNodaraImportApplied, "network_node", 0, meta, ip)
	return res, nil
}

func (s *NodaraNodeService) pointNodeImport(ctx context.Context, nodeID int64, lat, lng float64, wilayah string, manual bool) error {
	cur, err := s.GetNode(ctx, nodeID)
	if err != nil {
		return err
	}
	f := NodeForm{
		ID: nodeID, RouterID: cur.RouterID, ParentID: cur.ParentID, OLTDeviceID: cur.OLTDeviceID,
		Type: cur.Type, Nama: cur.Nama, Wilayah: wilayah, WilayahManual: manual,
		Lat: &lat, Lng: &lng, KapasitasPort: cur.KapasitasPort, Catatan: cur.Catatan,
	}
	return s.UpdateNode(ctx, f, 0, "")
}
