package domain

import (
	"context"
	"crypto/sha512"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// WebhookService pipeline webhook multi-provider (14.5, §12.1-12.2):
// raw body dulu -> signature constant-time -> parse -> idempotency -> dispatch.
// Amount mismatch tidak pernah auto-lunas (12.5 #6).
type WebhookService struct{ Core }

// WebhookEvent hasil verifikasi + normalisasi (kontrak §12.1).
type WebhookEvent struct {
	Provider      string
	EventKey      string
	ProviderRef   string
	MerchantRef   string
	AmountIDR     int64
	Status        string // paid | pending | failed | expired
	PaymentMethod string
	PaidAt        string
}

// MaxBodyWebhook batas body 256 KiB (kontrak Bab 16).
const MaxBodyWebhook = 256 * 1024

// Verify memverifikasi signature per provider (tabel §12.2).
// Raw body diteruskan apa adanya, tidak di-parse sebelum verifikasi.
func (s *WebhookService) Verify(provider string, headers http.Header, rawBody []byte) (*WebhookEvent, error) {
	switch provider {
	case "tripay":
		return s.verifyTripay(headers, rawBody)
	case "midtrans":
		return s.verifyMidtrans(headers, rawBody)
	case "xendit":
		return s.verifyXendit(headers, rawBody)
	case "duitku":
		return s.verifyDuitku(headers, rawBody)
	case "qris_static":
		// QRIS statis tidak punya webhook (kontrak §12.2): bukti pembayaran
		// adalah claim dan konfirmasi manual.
		return nil, &ErrDitolak{Alasan: "qris_static tidak menerima webhook; gunakan rekonsiliasi manual"}
	}
	return nil, ErrNotFound
}

// verifyTripay: header X-Callback-Signature = HMAC-SHA256 hex dari raw body
// memakai TRIPAY_PRIVATE_KEY.
func (s *WebhookService) verifyTripay(headers http.Header, raw []byte) (*WebhookEvent, error) {
	if s.Env.TripayPrivateKey == "" {
		return nil, &ErrDitolak{Alasan: "Tripay belum dikonfigurasi"}
	}
	given := headers.Get("X-Callback-Signature")
	if given == "" {
		return nil, &ErrDitolak{Alasan: "signature tidak ada"}
	}
	want := support.HMACSHA256Hex([]byte(s.Env.TripayPrivateKey), raw)
	if !support.ConstantTimeEqualHex(want, given) {
		return nil, errInvalidSignature()
	}
	var body struct {
		Reference   string `json:"reference"`
		MerchantRef string `json:"merchant_ref"`
		Status      string `json:"status"`
		Amount      any    `json:"total_amount"`
		Method      string `json:"payment_method"`
		PaidAt      string `json:"paid_at"`
	}
	if err := jsonUnmarshalStrictish(raw, &body); err != nil {
		return nil, &ErrDitolak{Alasan: "body webhook tidak bisa dibaca"}
	}
	amount, err := parseAmountIDR(body.Amount)
	if err != nil {
		return nil, err
	}
	return &WebhookEvent{
		Provider:      "tripay",
		EventKey:      "tripay:" + body.Reference + ":" + body.Status + ":" + fmt.Sprint(amount),
		ProviderRef:   body.Reference,
		MerchantRef:   body.MerchantRef,
		AmountIDR:     amount,
		Status:        mapStatus(body.Status),
		PaymentMethod: body.Method,
		PaidAt:        body.PaidAt,
	}, nil
}

// verifyMidtrans: field signature_key = SHA512 hex dari
// order_id + status_code + gross_amount + secret (12.2).
func (s *WebhookService) verifyMidtrans(headers http.Header, raw []byte) (*WebhookEvent, error) {
	secret := s.Env.MidtransSignatureSecret
	if secret == "" {
		secret = s.Env.MidtransServerKey
	}
	if secret == "" {
		return nil, &ErrDitolak{Alasan: "Midtrans belum dikonfigurasi"}
	}
	var body struct {
		SignatureKey      string `json:"signature_key"`
		OrderID           string `json:"order_id"`
		StatusCode        string `json:"status_code"`
		GrossAmount       string `json:"gross_amount"`
		TransactionStatus string `json:"transaction_status"`
		PaymentType       string `json:"payment_type"`
		TransactionTime   string `json:"transaction_time"`
		TransactionID     string `json:"transaction_id"`
	}
	if err := jsonUnmarshalStrictish(raw, &body); err != nil {
		return nil, &ErrDitolak{Alasan: "body webhook tidak bisa dibaca"}
	}
	if body.SignatureKey == "" {
		return nil, errInvalidSignature()
	}
	mac := sha512.Sum512([]byte(body.OrderID + body.StatusCode + body.GrossAmount + secret))
	if !support.ConstantTimeEqualHex(hex.EncodeToString(mac[:]), body.SignatureKey) {
		return nil, errInvalidSignature()
	}
	amount, err := parseAmountIDR(body.GrossAmount)
	if err != nil {
		return nil, err
	}
	return &WebhookEvent{
		Provider:      "midtrans",
		EventKey:      "midtrans:" + body.TransactionID + ":" + body.TransactionStatus + ":" + fmt.Sprint(amount),
		ProviderRef:   body.TransactionID,
		MerchantRef:   body.OrderID,
		AmountIDR:     amount,
		Status:        mapStatus(body.TransactionStatus),
		PaymentMethod: body.PaymentType,
		PaidAt:        body.TransactionTime,
	}, nil
}

// verifyXendit: header x-callback-token sama persis dengan
// XENDIT_WEBHOOK_TOKEN, constant-time (12.2).
func (s *WebhookService) verifyXendit(headers http.Header, raw []byte) (*WebhookEvent, error) {
	if s.Env.XenditWebhookToken == "" {
		return nil, &ErrDitolak{Alasan: "Xendit belum dikonfigurasi"}
	}
	if !support.ConstantTimeEqualHex(s.Env.XenditWebhookToken, headers.Get("x-callback-token")) {
		return nil, errInvalidSignature()
	}
	var body struct {
		ID            string `json:"id"`
		Status        string `json:"status"`
		Amount        any    `json:"amount"`
		ReferenceID   string `json:"reference_id"`
		PaymentMethod string `json:"payment_method"`
		PaidAt        string `json:"paid_at"`
	}
	if err := jsonUnmarshalStrictish(raw, &body); err != nil {
		return nil, &ErrDitolak{Alasan: "body webhook tidak bisa dibaca"}
	}
	amount, err := parseAmountIDR(body.Amount)
	if err != nil {
		return nil, err
	}
	return &WebhookEvent{
		Provider:      "xendit",
		EventKey:      "xendit:" + body.ID + ":" + body.Status + ":" + fmt.Sprint(amount),
		ProviderRef:   body.ID,
		MerchantRef:   body.ReferenceID,
		AmountIDR:     amount,
		Status:        mapStatus(body.Status),
		PaymentMethod: body.PaymentMethod,
		PaidAt:        body.PaidAt,
	}, nil
}

// verifyDuitku: form field signature = HMAC-SHA256 hex memakai DUITKU_API_KEY,
// signatureVersion=2: merchantCode + amount + merchantOrderId + reference +
// paymentCode + resultCode + publisherOrderId (12.2).
func (s *WebhookService) verifyDuitku(headers http.Header, raw []byte) (*WebhookEvent, error) {
	if s.Env.DuitkuAPIKey == "" {
		return nil, &ErrDitolak{Alasan: "Duitku belum dikonfigurasi"}
	}
	vals := parseFormValues(raw)
	merchantCode := vals.Get("merchantCode")
	amount := vals.Get("amount")
	merchantOrderID := vals.Get("merchantOrderId")
	reference := vals.Get("reference")
	paymentCode := vals.Get("paymentCode")
	resultCode := vals.Get("resultCode")
	publisherOrderID := vals.Get("publisherOrderId")
	given := vals.Get("signature")
	if given == "" {
		return nil, errInvalidSignature()
	}
	signedStr := merchantCode + amount + merchantOrderID + reference + paymentCode + resultCode + publisherOrderID
	want := support.HMACSHA256Hex([]byte(s.Env.DuitkuAPIKey), []byte(signedStr))
	if !support.ConstantTimeEqualHex(want, given) {
		return nil, errInvalidSignature()
	}
	amountIDR, err := parseAmountIDR(amount)
	if err != nil {
		return nil, err
	}
	status := "pending"
	switch resultCode {
	case "00":
		status = "paid"
	case "01":
		status = "pending"
	default:
		status = "failed"
	}
	return &WebhookEvent{
		Provider:      "duitku",
		EventKey:      "duitku:" + reference + ":" + resultCode + ":" + fmt.Sprint(amountIDR),
		ProviderRef:   reference,
		MerchantRef:   merchantOrderID,
		AmountIDR:     amountIDR,
		Status:        status,
		PaymentMethod: paymentCode,
		PaidAt:        nowIfPaid(status),
	}, nil
}

// errInvalidSignature ( sebagai ErrDitolak) -> handler menjawab
// 401 {"status":"invalid_signature"} (Lampiran A.1).
func errInvalidSignature() error {
	return &ErrDitolak{Alasan: "invalid_signature"}
}

// Process menyimpan webhook_events (idempotency provider+event_key) dan
// mendispatch efek bisnis. Event sama datang 2 kali: efek 1 kali.
func (s *WebhookService) Process(ctx context.Context, ev *WebhookEvent, rawBody []byte) (duplicate bool, err error) {
	tx, err := s.DB.Write.Begin()
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	// Idempotency (12.5 #5): kunci di webhook_events(provider, event_key).
	var existingID int64
	var existingStatus string
	err = tx.QueryRowContext(ctx, `SELECT id, status FROM webhook_events
		WHERE provider=? AND event_key=?`, ev.Provider, ev.EventKey).Scan(&existingID, &existingStatus)
	if err == nil {
		// Event sama datang 2 kali.
		if _, err := tx.ExecContext(ctx, `UPDATE webhook_events SET status='duplicate' WHERE id=?`, existingID); err != nil {
			return false, err
		}
		if err := tx.Commit(); err != nil {
			return false, err
		}
		return true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}

	now := support.NowStr()
	res, err := tx.ExecContext(ctx, `INSERT INTO webhook_events
		(provider,event_key,provider_ref,merchant_ref,amount,status,signature_valid,raw_body_hash,payload_masked,created_at)
		VALUES(?,?,?,?,?, 'received', 1, ?, ?, ?)`,
		ev.Provider, ev.EventKey, nullStr(ev.ProviderRef), nullStr(ev.MerchantRef), ev.AmountIDR,
		support.SHA256Hex(string(rawBody)), maskBody(rawBody), now)
	if err != nil {
		return false, err
	}
	eventID, _ := res.LastInsertId()

	if ev.MerchantRef == "" {
		if _, err := tx.ExecContext(ctx, `UPDATE webhook_events SET status='unmatched' WHERE id=?`, eventID); err != nil {
			return false, err
		}
		if err := s.S.Audit.Write(ctx, tx, "provider", 0, ActWebhookUnmatched, "webhook_event", eventID,
			fmt.Sprintf(`{"provider":%q,"event_key":%q}`, ev.Provider, ev.EventKey), ""); err != nil {
			return false, err
		}
		if err := tx.Commit(); err != nil {
			return false, err
		}
		return false, nil
	}

	// Cari transaksi target: order, invoice, atau akun persisten.
	var orderID, invoiceID, custID sql.NullInt64
	var txAmount int64
	var txStatus string
	err = tx.QueryRowContext(ctx, `SELECT order_id, invoice_id, customer_id, amount, status
		FROM payment_transactions WHERE merchant_ref=?`, ev.MerchantRef).
		Scan(&orderID, &invoiceID, &custID, &txAmount, &txStatus)
	if errors.Is(err, sql.ErrNoRows) {
		if _, err := tx.ExecContext(ctx, `UPDATE webhook_events SET status='unmatched' WHERE id=?`, eventID); err != nil {
			return false, err
		}
		if err := s.S.Audit.Write(ctx, tx, "provider", 0, ActWebhookUnmatched, "webhook_event", eventID,
			fmt.Sprintf(`{"merchant_ref":%q}`, ev.MerchantRef), ""); err != nil {
			return false, err
		}
		if err := tx.Commit(); err != nil {
			return false, err
		}
		return false, nil
	}
	if err != nil {
		return false, err
	}

	if ev.Status == "paid" && ev.AmountIDR != txAmount {
		// Amount mismatch tidak auto-lunas (12.5 #6): status mismatch,
		// invoice tetap unpaid, garansi tidak naik.
		if _, err := tx.ExecContext(ctx, `UPDATE webhook_events SET status='mismatch' WHERE id=?`, eventID); err != nil {
			return false, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE payment_transactions SET status='mismatch', updated_at=? WHERE merchant_ref=?`,
			now, ev.MerchantRef); err != nil {
			return false, err
		}
		if err := s.S.Audit.Write(ctx, tx, "provider", 0, ActWebhookMismatch, "payment_transaction", 0,
			fmt.Sprintf(`{"merchant_ref":%q,"diharapkan":%d,"diterima":%d}`, ev.MerchantRef, txAmount, ev.AmountIDR), ""); err != nil {
			return false, err
		}
		if err := tx.Commit(); err != nil {
			return false, err
		}
		return false, nil
	}

	if ev.Status == "paid" && orderID.Valid {
		// Order hotspot/captive lunas -> voucher idempotent + enqueue hotspot_create.
		if _, err := tx.ExecContext(ctx, `UPDATE orders SET status='paid', paid_at=?, updated_at=? WHERE id=?`,
			support.NowStr(), now, orderID.Int64); err != nil {
			return false, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE payment_transactions SET status='paid', paid_at=?, payment_method=?, updated_at=? WHERE merchant_ref=?`,
			support.NowStr(), ev.PaymentMethod, now, ev.MerchantRef); err != nil {
			return false, err
		}
		if err := s.S.Audit.Write(ctx, tx, "provider", 0, ActOrderPaid, "order", orderID.Int64,
			fmt.Sprintf(`{"merchant_ref":%q}`, ev.MerchantRef), ""); err != nil {
			return false, err
		}
		if err := s.createVoucherAndEnqueueTx(ctx, tx, orderID.Int64); err != nil {
			return false, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE webhook_events SET status='processed', processed_at=? WHERE id=?`,
			now, eventID); err != nil {
			return false, err
		}
		if err := s.S.Audit.Write(ctx, tx, "provider", 0, ActWebhookProcessed, "webhook_event", eventID,
			fmt.Sprintf(`{"merchant_ref":%q}`, ev.MerchantRef), ""); err != nil {
			return false, err
		}
		if err := tx.Commit(); err != nil {
			return false, err
		}
		return false, nil
	}

	if ev.Status == "paid" && invoiceID.Valid {
		// Invoice PPPoE lunas via gateway (markPaid monoton dalam transaksi yang sama).
		if err := s.S.Invoices.MarkPaid(ctx, tx, invoiceID.Int64, ev.AmountIDR, ev.Provider, ev.ProviderRef, "provider", 0, ""); err != nil {
			return false, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE payment_transactions SET status='paid', paid_at=?, payment_method=?, updated_at=? WHERE merchant_ref=?`,
			support.NowStr(), ev.PaymentMethod, now, ev.MerchantRef); err != nil {
			return false, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE webhook_events SET status='processed', processed_at=? WHERE id=?`,
			now, eventID); err != nil {
			return false, err
		}
		if err := s.S.Audit.Write(ctx, tx, "provider", 0, ActWebhookProcessed, "webhook_event", eventID,
			fmt.Sprintf(`{"merchant_ref":%q,"invoice_id":%d}`, ev.MerchantRef, invoiceID.Int64), ""); err != nil {
			return false, err
		}
		if err := tx.Commit(); err != nil {
			return false, err
		}
		return false, nil
	}

	if ev.Status == "paid" && custID.Valid {
		// Pembayaran akun persisten: alokasi saldo §12.4.
		if err := s.S.PaymentAccts.allocatePersistent(ctx, tx, custID.Int64, ev.AmountIDR, ev.Provider, ev.ProviderRef); err != nil {
			return false, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE webhook_events SET status='processed', processed_at=? WHERE id=?`,
			now, eventID); err != nil {
			return false, err
		}
		if err := tx.Commit(); err != nil {
			return false, err
		}
		return false, nil
	}

	// Status lain: pending/failed/expired hanya diterima, tidak mengubah uang.
	if _, err := tx.ExecContext(ctx, `UPDATE webhook_events SET status='ignored' WHERE id=?`, eventID); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return false, nil
}

// createVoucherAndEnqueueTx membuat voucher idempotent + enqueue hotspot_create
// di dalam transaksi webhook (push MikroTik tidak pernah ditunggu handler).
func (s *WebhookService) createVoucherAndEnqueueTx(ctx context.Context, tx *sql.Tx, orderID int64) error {
	var pkgID int64
	var routerID sql.NullInt64
	err := tx.QueryRowContext(ctx, `SELECT package_id, router_id FROM orders WHERE id=?`, orderID).Scan(&pkgID, &routerID)
	if err != nil {
		return err
	}
	pkg, err := s.S.Packages.GetByID(ctx, pkgID)
	if err != nil {
		return err
	}
	// Voucher idempotent per order: password sama.
	var existing string
	err = tx.QueryRowContext(ctx, `SELECT username FROM vouchers WHERE order_id=?`, orderID).Scan(&existing)
	if err == nil {
		return nil // sudah ada, webhook dobel tidak membuat voucher kedua
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	username := "V" + mustVoucherCode(8)
	password, err := voucherCode(8)
	if err != nil {
		return err
	}
	enc, err := support.Encrypt(s.EncryptKey, password)
	if err != nil {
		return err
	}
	expires := support.FormatWaktu(support.Now().AddDate(0, 0, int(pkg.DurationDays.Int64)))
	source := "hotspot"
	res, err := tx.ExecContext(ctx, `INSERT INTO vouchers
		(order_id,package_id,router_id,username,password_encrypted,source,profile_name,expires_at,status,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?, 'active',?,?)`,
		orderID, pkgID, routerID, username, enc, source, pkg.ProfileName, expires,
		support.NowStr(), support.NowStr())
	if err != nil {
		return err
	}
	voucherID, _ := res.LastInsertId()
	if err := s.S.Audit.Write(ctx, tx, "system", 0, ActVoucherCreated, "voucher", voucherID,
		fmt.Sprintf(`{"order_id":%d}`, orderID), ""); err != nil {
		return err
	}
	if routerID.Valid {
		payload := fmt.Sprintf(`{"order_id":%d,"username":%q,"profile":%q,"duration_days":%d}`,
			orderID, username, pkg.ProfileName, pkg.DurationDays.Int64)
		return s.S.Retry.enqueueTx(ctx, tx, "hotspot_create", routerID.Int64, payload,
			fmt.Sprintf("hotspot_create:order:%d", orderID))
	}
	return nil
}

func mapStatus(providerStatus string) string {
	switch strings.ToLower(providerStatus) {
	case "paid", "settlement", "success", "capture", "pa":
		return "paid"
	case "pending", "expire", "expired":
		if strings.EqualFold(providerStatus, "expire") || strings.EqualFold(providerStatus, "expired") {
			return "expired"
		}
		return "pending"
	case "failed", "deny", "cancel", "failure", "error":
		return "failed"
	}
	return "pending"
}

func nowIfPaid(status string) string {
	if status == "paid" {
		return support.NowStr()
	}
	return ""
}

// parseAmountIDR parse ketat (12.1): nominal string desimal dengan bagian
// desimal != 0 ditolak sebagai mismatch.
func parseAmountIDR(v any) (int64, error) {
	switch x := v.(type) {
	case float64:
		if x != float64(int64(x)) {
			return 0, &ErrDitolak{Alasan: "nominal desimal tidak sah"}
		}
		return int64(x), nil
	case string:
		// "150015" atau "150015.00" (desimal nol diizinkan).
		s := strings.TrimSpace(x)
		if i := strings.IndexByte(s, '.'); i >= 0 {
			frac := s[i+1:]
			for _, c := range frac {
				if c != '0' {
					return 0, &ErrDitolak{Alasan: "nominal desimal tidak sah"}
				}
			}
			s = s[:i]
		}
		var n int64
		if s == "" {
			return 0, &ErrDitolak{Alasan: "nominal kosong"}
		}
		for _, c := range s {
			if c < '0' || c > '9' {
				return 0, &ErrDitolak{Alasan: "nominal tidak numerik"}
			}
			n = n*10 + int64(c-'0')
		}
		return n, nil
	case int64:
		return x, nil
	case int:
		return int64(x), nil
	case nil:
		return 0, &ErrDitolak{Alasan: "nominal tidak ada"}
	}
	return 0, &ErrDitolak{Alasan: "nominal tidak dikenal"}
}

// maskBody menyimpan payload masked: nilai panjang dipotong, secret tidak ada
// di webhook provider (signature di header, bukan body).
func maskBody(raw []byte) string {
	s := string(raw)
	if len(s) > 2000 {
		s = s[:2000] + "...(dipotong)"
	}
	return s
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}
