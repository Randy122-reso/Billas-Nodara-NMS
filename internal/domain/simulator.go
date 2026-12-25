package domain

import (
	"context"
	"crypto/sha512"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// Aksi audit Modul 6 dan Modul 7 (Lampiran A.3).
const (
	ActSimulatorDispatch = "simulator.dispatch"
	ActAPITesterSend     = "api_tester.send"
)

// SimulatorService Modul 6: webhook sintetis untuk order, invoice, atau akun
// persisten. Mode `sign` menghasilkan signature asli sehingga lulus verifikasi;
// mode `bypass` memakai header X-Billas-Simulated: 1 tanpa signature.
// Dispatch wajib masuk pipeline webhook yang sama — bukan jalur pintas (§4.6).
type SimulatorService struct{ Core }

// SimTarget target dispatch.
type SimTarget struct {
	Type string // order | invoice | payment_account
	ID   int64
}

// SimulatedWebhook hasil pembangunan webhook sintetis.
type SimulatedWebhook struct {
	Provider        string
	Headers         http.Header
	RawBody         []byte
	SignatureMasked string
}

// Dispatch membangun webhook, menjalankan pipeline yang sama, menyimpan run
// masked, dan mencatat audit. Event adalah paid|pending|failed|expired.
func (s *SimulatorService) Dispatch(ctx context.Context, provider string, target SimTarget, event, mode string, amountOverride *int64, actorID int64, ip string) (map[string]any, error) {
	if mode != "sign" && mode != "bypass" {
		return nil, &ErrDitolak{Alasan: "mode harus sign atau bypass"}
	}
	if provider == "qris_static" {
		return nil, &ErrDitolak{Alasan: "qris_static tidak menerima webhook; gunakan rekonsiliasi manual"}
	}
	if target.Type != "order" && target.Type != "invoice" && target.Type != "payment_account" {
		return nil, &ErrDitolak{Alasan: "target_type harus order, invoice, atau payment_account"}
	}
	if event != "paid" && event != "pending" && event != "failed" && event != "expired" {
		return nil, &ErrDitolak{Alasan: "event harus paid, pending, failed, atau expired"}
	}

	// Resolusi merchant_ref dan amount dari transaksi target.
	merchantRef, amount, err := s.resolveTarget(ctx, target)
	if err != nil {
		return nil, err
	}
	if amountOverride != nil {
		amount = *amountOverride
	}

	// Bangun webhook sintetis per provider.
	var sim *SimulatedWebhook
	var ev *WebhookEvent
	switch provider {
	case "tripay", "midtrans", "xendit", "duitku":
		sim, ev, err = s.build(provider, merchantRef, amount, event, mode)
	default:
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	// Pipeline yang sama dengan handler webhook publik.
	var duplicate bool
	var procErr error
	if mode == "sign" {
		if ev, procErr = s.S.Webhook.Verify(provider, sim.Headers, sim.RawBody); procErr != nil {
			// Signature tidak valid (konfigurasi env berubah dsb): catat gagal.
			return s.recordRun(ctx, provider, target, event, mode, sim, procErr.Error(), actorID, ip)
		}
	} else {
		// Bypass: header penanda, event dibangun langsung tanpa verifikasi signature.
		sim.Headers.Set("X-Billas-Simulated", "1")
	}
	duplicate, procErr = s.S.Webhook.Process(ctx, ev, sim.RawBody)

	outcome := "processed"
	if procErr != nil {
		if errorsAsTolak(procErr) {
			outcome = "rejected"
		} else {
			outcome = "error"
		}
	}
	respMasked := fmt.Sprintf(`{"duplicate":%v,"outcome":%q,"event_key":%q}`, duplicate, outcome, ev.EventKey)

	return s.recordRun(ctx, provider, target, event, mode, sim, respMasked, actorID, ip)
}

// resolveTarget mencari merchant_ref dan amount dari transaksi target.
func (s *SimulatorService) resolveTarget(ctx context.Context, target SimTarget) (string, int64, error) {
	var merchantRef string
	var amount int64
	var err error
	switch target.Type {
	case "order":
		err = s.DB.Read.QueryRowContext(ctx, `SELECT merchant_ref, amount FROM payment_transactions
			WHERE order_id=? ORDER BY id DESC LIMIT 1`, target.ID).Scan(&merchantRef, &amount)
	case "invoice":
		err = s.DB.Read.QueryRowContext(ctx, `SELECT merchant_ref, amount FROM payment_transactions
			WHERE invoice_id=? ORDER BY id DESC LIMIT 1`, target.ID).Scan(&merchantRef, &amount)
	case "payment_account":
		err = s.DB.Read.QueryRowContext(ctx, `SELECT merchant_ref, amount FROM payment_transactions
			WHERE customer_id=? ORDER BY id DESC LIMIT 1`, target.ID).Scan(&merchantRef, &amount)
	}
	if err == sql.ErrNoRows {
		return "", 0, &ErrDitolak{Alasan: "tidak ada transaksi untuk target itu; buat transaksi dulu lewat alur pembayaran"}
	}
	if err != nil {
		return "", 0, err
	}
	return merchantRef, amount, nil
}

// build membuat raw body + headers per provider yang lulus verifikasi saat
// mode sign (tabel §12.2), atau event langsung saat bypass.
func (s *SimulatorService) build(provider, merchantRef string, amount int64, event, mode string) (*SimulatedWebhook, *WebhookEvent, error) {
	ref, _ := support.RandomHex(8)
	now := support.NowStr()
	h := http.Header{}
	sim := &SimulatedWebhook{Provider: provider, Headers: h}

	if mode == "bypass" {
		// Event langsung; signature tidak dipakai.
		ev := &WebhookEvent{
			Provider:      provider,
			EventKey:      provider + ":sim-" + ref + ":" + event + ":" + fmt.Sprint(amount),
			ProviderRef:   "sim-" + ref,
			MerchantRef:   merchantRef,
			AmountIDR:     amount,
			Status:        event,
			PaymentMethod: "simulated",
			PaidAt:        now,
		}
		b, _ := json.Marshal(map[string]any{"simulated": true, "merchant_ref": merchantRef, "amount": amount, "event": event})
		sim.RawBody = b
		sim.SignatureMasked = "(bypass)"
		return sim, ev, nil
	}

	switch provider {
	case "tripay":
		if s.Env.TripayPrivateKey == "" {
			return nil, nil, &ErrDitolak{Alasan: "Tripay belum dikonfigurasi (TRIPAY_PRIVATE_KEY kosong)"}
		}
		body := map[string]any{
			"reference": "sim-" + ref, "merchant_ref": merchantRef,
			"status": simStatusTripay(event), "total_amount": amount,
			"payment_method": "simulated",
		}
		if event == "paid" {
			body["paid_at"] = now
		}
		raw, _ := json.Marshal(body)
		sig := support.HMACSHA256Hex([]byte(s.Env.TripayPrivateKey), raw)
		h.Set("X-Callback-Signature", sig)
		sim.RawBody = raw
		sim.SignatureMasked = maskSecret(sig)
		return sim, nil, nil

	case "midtrans":
		secret := s.Env.MidtransSignatureSecret
		if secret == "" {
			secret = s.Env.MidtransServerKey
		}
		if secret == "" {
			return nil, nil, &ErrDitolak{Alasan: "Midtrans belum dikonfigurasi (server key kosong)"}
		}
		sc := "200"
		status := "settlement"
		if event == "pending" {
			sc, status = "201", "pending"
		} else if event == "expired" {
			sc, status = "202", "expire"
		} else if event == "failed" {
			sc, status = "203", "deny"
		}
		gross := strconv.FormatInt(amount, 10)
		orderID := merchantRef
		mac := sha512.Sum512([]byte(orderID + sc + gross + secret))
		body := map[string]any{
			"signature_key": hex.EncodeToString(mac[:]), "order_id": orderID,
			"status_code": sc, "gross_amount": gross, "transaction_status": status,
			"payment_type": "simulated", "transaction_time": now, "transaction_id": "sim-" + ref,
		}
		raw, _ := json.Marshal(body)
		sig := body["signature_key"].(string)
		sim.RawBody = raw
		sim.SignatureMasked = maskSecret(sig)
		return sim, nil, nil

	case "xendit":
		if s.Env.XenditWebhookToken == "" {
			return nil, nil, &ErrDitolak{Alasan: "Xendit belum dikonfigurasi (XENDIT_WEBHOOK_TOKEN kosong)"}
		}
		body := map[string]any{
			"id": "sim-" + ref, "status": event, "amount": amount,
			"reference_id": merchantRef, "payment_method": "simulated",
		}
		if event == "paid" {
			body["paid_at"] = now
		}
		raw, _ := json.Marshal(body)
		h.Set("x-callback-token", s.Env.XenditWebhookToken)
		sim.RawBody = raw
		sim.SignatureMasked = maskSecret(s.Env.XenditWebhookToken)
		return sim, nil, nil

	case "duitku":
		if s.Env.DuitkuAPIKey == "" {
			return nil, nil, &ErrDitolak{Alasan: "Duitku belum dikonfigurasi (DUITKU_API_KEY kosong)"}
		}
		rc := "00"
		if event == "pending" {
			rc = "01"
		} else if event == "failed" || event == "expired" {
			rc = "02"
		}
		fields := map[string]string{
			"merchantCode":     s.Env.DuitkuMerchantCode,
			"amount":           strconv.FormatInt(amount, 10),
			"merchantOrderId":  merchantRef,
			"reference":        "sim-" + ref,
			"paymentCode":      "simulated",
			"resultCode":       rc,
			"publisherOrderId": "pub-" + ref,
		}
		signed := fields["merchantCode"] + fields["amount"] + fields["merchantOrderId"] +
			fields["reference"] + fields["paymentCode"] + fields["resultCode"] + fields["publisherOrderId"]
		sig := support.HMACSHA256Hex([]byte(s.Env.DuitkuAPIKey), []byte(signed))
		form := fields["merchantCode"] + "&amount=" + fields["amount"] + "&merchantOrderId=" +
			url.QueryEscape(fields["merchantOrderId"]) + "&reference=" + fields["reference"] +
			"&paymentCode=" + fields["paymentCode"] + "&resultCode=" + rc +
			"&publisherOrderId=" + fields["publisherOrderId"] + "&signature=" + sig
		sim.RawBody = []byte(form)
		sim.SignatureMasked = maskSecret(sig)
		return sim, nil, nil
	}
	return nil, nil, ErrNotFound
}

func simStatusTripay(event string) string {
	switch event {
	case "paid":
		return "PAID"
	case "pending":
		return "UNPAID"
	case "expired":
		return "EXPIRED"
	}
	return "FAILED"
}

// recordRun menyimpan simulator_runs dengan signature ter-mask dan audit.
func (s *SimulatorService) recordRun(ctx context.Context, provider string, target SimTarget, event, mode string, sim *SimulatedWebhook, responseMasked string, actorID int64, ip string) (map[string]any, error) {
	reqMasked := fmt.Sprintf(`{"provider":%q,"target_type":%q,"target_id":%d,"event":%q,"mode":%q}`,
		provider, target.Type, target.ID, event, mode)
	status := "recorded"
	if !jsonValid(responseMasked) {
		status = "failed"
	}
	res, err := s.DB.Write.ExecContext(ctx, `INSERT INTO simulator_runs
		(admin_user_id,provider,target_type,target_id,event,mode,status,request_masked,response_masked,signature_masked,created_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
		actorID, provider, target.Type, target.ID, event, mode, status,
		reqMasked, responseMasked, sim.SignatureMasked, support.NowStr())
	if err != nil {
		return nil, err
	}
	runID, _ := res.LastInsertId()
	_ = s.S.Audit.Write(ctx, nil, "admin", actorID, ActSimulatorDispatch, "simulator_run", runID,
		fmt.Sprintf(`{"provider":%q,"target_type":%q,"event":%q,"mode":%q}`, provider, target.Type, event, mode), ip)
	return map[string]any{"run_id": runID, "response": responseMasked}, nil
}

// ListRuns 20 run terakhir, signature sudah ter-mask di database.
func (s *SimulatorService) ListRuns(ctx context.Context, limit int) ([]map[string]any, error) {
	rows, err := s.DB.Read.QueryContext(ctx, `SELECT id, admin_user_id, provider, target_type, target_id,
		event, mode, status, request_masked, response_masked, signature_masked, created_at
		FROM simulator_runs ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var id, adminID, targetID int64
		var provider, targetType, event, mode, status, req, resp, sig, created string
		if err := rows.Scan(&id, &adminID, &provider, &targetType, &targetID, &event, &mode,
			&status, &req, &resp, &sig, &created); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"id": id, "admin_user_id": adminID, "provider": provider,
			"target_type": targetType, "target_id": targetID,
			"event": event, "mode": mode, "status": status,
			"request_masked": req, "response_masked": resp, "signature_masked": sig,
			"created_at": created,
		})
	}
	return out, rows.Err()
}

func maskSecret(s string) string {
	if len(s) <= 8 {
		return "***"
	}
	return s[:4] + "***" + s[len(s)-4:]
}

func jsonValid(s string) bool {
	var v any
	return json.Unmarshal([]byte(s), &v) == nil
}

func errorsAsTolak(err error) bool {
	_, ok := err.(*ErrDitolak)
	return ok
}
