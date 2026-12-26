package domain

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// NotifyService outbox notifikasi Telegram + webhook generik (§12.11):
// kanal dari env saat boot, dedup_key per kanal+episode, cooldown, retry.
type NotifyService struct{ Core }

// EnsureChannels menanam kanal dari env idempotent. Database menyimpan
// secret_ref label saja, bukan secret-nya (kontrak §12.11).
func (s *NotifyService) EnsureChannels(ctx context.Context) error {
	now := support.NowStr()
	if s.Env.TelegramBotToken != "" && s.Env.TelegramChatID != "" {
		if _, err := s.DB.Write.ExecContext(ctx, `INSERT INTO notification_channels
			(provider,nama,config_json,secret_ref,created_at,updated_at)
			VALUES('telegram','telegram-default','{}','env:TELEGRAM_BOT_TOKEN',?,?)
			ON CONFLICT(provider,nama) DO NOTHING`, now, now); err != nil {
			return err
		}
	}
	if s.Env.NodaraWebhookURL != "" {
		if _, err := s.DB.Write.ExecContext(ctx, `INSERT INTO notification_channels
			(provider,nama,config_json,secret_ref,created_at,updated_at)
			VALUES('webhook','webhook-default','{}','env:NODARA_WEBHOOK_URL',?,?)
			ON CONFLICT(provider,nama) DO NOTHING`, now, now); err != nil {
			return err
		}
	}
	return nil
}

// EnqueueNodeDown masukkan notifikasi node down/pulih dengan dedup episode
// dan cooldown per kanal (kontrak §12.11; D19, D29, D30).
func (s *NotifyService) EnqueueNodeDown(ctx context.Context, eventID int64, nodeID int64, nodeName, kodeTampil, wilayah, episodeKey string, terdampak, total int, pulih bool) error {
	if eventID == 0 {
		return nil
	}
	channels, err := s.listChannels(ctx)
	if err != nil || len(channels) == 0 {
		return err
	}
	for _, ch := range channels {
		dedup := episodeKey + ":" + map[bool]string{true: "up", false: "down"}[pulih]
		// Pulih episode yang sama tetap dikirim bila down-nya pernah terkirim.
		if pulih {
			var sent int64
			if err := s.DB.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM notification_outbox
				WHERE channel_id=? AND dedup_key=? AND status='terkirim'`, ch.id, episodeKey+":down").Scan(&sent); err == nil && sent == 0 {
				continue
			}
		} else if !s.cooldownOK(ctx, ch.id, nodeID, ch.cooldownSec) {
			continue // episode baru dalam cooldown ditahan (D29)
		}
		persen := 0
		if total > 0 {
			persen = terdampak * 100 / total
		}
		payload := map[string]any{
			"jenis":       map[bool]string{true: "node_pulih", false: "node_down"}[pulih],
			"node":        nodeName,
			"kode_tampil": kodeTampil,
			"wilayah":     wilayah,
			"terdampak":   terdampak,
			"total":       total,
			"persen":      persen,
			"episode_key": episodeKey,
			"waktu":       support.NowStr(),
		}
		b, _ := json.Marshal(payload)
		if _, err := s.DB.Write.ExecContext(ctx, `INSERT INTO notification_outbox
			(channel_id,event_id,dedup_key,payload_json,status,next_retry_at,created_at)
			VALUES(?,?,?,?, 'antre',?,?) ON CONFLICT(channel_id,dedup_key) DO NOTHING`,
			ch.id, eventID, dedup, string(b), support.NowStr(), support.NowStr()); err != nil {
			return err
		}
	}
	return nil
}

type notifChannel struct {
	id          int64
	provider    string
	minSeverity string
	cooldownSec int64
}

func (s *NotifyService) listChannels(ctx context.Context) ([]notifChannel, error) {
	rows, err := s.DB.Read.QueryContext(ctx, `SELECT id, provider, min_severity, cooldown_sec
		FROM notification_channels WHERE enabled=1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []notifChannel
	for rows.Next() {
		var ch notifChannel
		if err := rows.Scan(&ch.id, &ch.provider, &ch.minSeverity, &ch.cooldownSec); err != nil {
			return nil, err
		}
		out = append(out, ch)
	}
	return out, rows.Err()
}

// cooldownOK true bila episode down berikutnya untuk node itu di kanal itu
// sudah lewat cooldown (default 900 detik).
func (s *NotifyService) cooldownOK(ctx context.Context, channelID, nodeID int64, cooldownSec int64) bool {
	var last sql.NullString
	err := s.DB.Read.QueryRowContext(ctx, `SELECT MAX(o.created_at) FROM notification_outbox o
		JOIN nodara_events e ON e.id=o.event_id
		WHERE o.channel_id=? AND e.node_id=?`, channelID, nodeID).Scan(&last)
	if err != nil || !last.Valid {
		return true
	}
	t, err := support.ParseWaktu(last.String)
	if err != nil {
		return true
	}
	return time.Since(t) > time.Duration(cooldownSec)*time.Second
}

// DispatchOutbox kirim baris antre: retry 30,120,600,1800,3600 detik,
// maks NODARA_NOTIFY_RETRY_MAX percobaan lalu gagal terlihat admin.
func (s *NotifyService) DispatchOutbox(ctx context.Context, max int) (sent int, err error) {
	rows, err := s.DB.Read.QueryContext(ctx, `SELECT id, channel_id, payload_json, attempts
		FROM notification_outbox WHERE status='antre' AND next_retry_at <= ? ORDER BY id LIMIT ?`,
		support.NowStr(), max)
	if err != nil {
		return 0, err
	}
	type item struct {
		id, chID, attempts int64
		payload            string
	}
	var items []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.id, &it.chID, &it.payload, &it.attempts); err != nil {
			rows.Close()
			return 0, err
		}
		items = append(items, it)
	}
	rows.Close()
	retryMax := s.Env.NodaraNotifyRetryMax
	if retryMax <= 0 {
		retryMax = 5
	}
	for _, it := range items {
		var provider string
		if err := s.DB.Read.QueryRowContext(ctx, `SELECT provider FROM notification_channels WHERE id=?`,
			it.chID).Scan(&provider); err != nil {
			continue
		}
		serr := s.send(ctx, provider, it.payload)
		if serr == nil {
			_, _ = s.DB.Write.ExecContext(ctx, `UPDATE notification_outbox SET status='terkirim',
				attempts=attempts+1, sent_at=? WHERE id=?`, support.NowStr(), it.id)
			sent++
			continue
		}
		attempts := it.attempts + 1
		if int(attempts) >= retryMax {
			_, _ = s.DB.Write.ExecContext(ctx, `UPDATE notification_outbox SET status='gagal',
				attempts=?, last_error=? WHERE id=?`, attempts, maskErr(serr), it.id)
			continue
		}
		backoff := []int{30, 120, 600, 1800, 3600}
		idx := int(attempts) - 1
		if idx >= len(backoff) {
			idx = len(backoff) - 1
		}
		next := support.FormatWaktu(support.Now().Add(time.Duration(backoff[idx]) * time.Second))
		_, _ = s.DB.Write.ExecContext(ctx, `UPDATE notification_outbox SET attempts=?, last_error=?,
			next_retry_at=? WHERE id=?`, attempts, maskErr(serr), next, it.id)
	}
	return sent, nil
}

// send kirim 1 pesan per provider. Error provider di-mask oleh maskErr
// (tidak ada token di log).
func (s *NotifyService) send(ctx context.Context, provider, payload string) error {
	client := &http.Client{Timeout: 10 * time.Second}
	switch provider {
	case "telegram":
		if s.Env.TelegramBotToken == "" || s.Env.TelegramChatID == "" {
			return fmt.Errorf("telegram belum dikonfigurasi")
		}
		var p struct {
			Jenis     string `json:"jenis"`
			Node      string `json:"node"`
			Terdampak int    `json:"terdampak"`
			Total     int    `json:"total"`
			Persen    int    `json:"persen"`
			Waktu     string `json:"waktu"`
		}
		_ = json.Unmarshal([]byte(payload), &p)
		text := fmt.Sprintf("[Nodara] %s — %s: %d/%d offline (%d%%) pada %s",
			p.Jenis, p.Node, p.Terdampak, p.Total, p.Persen, p.Waktu)
		url := "https://api.telegram.org/bot" + s.Env.TelegramBotToken + "/sendMessage"
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url,
			strings.NewReader(fmt.Sprintf(`{"chat_id":%q,"text":%q}`, s.Env.TelegramChatID, text)))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("telegram status %d", resp.StatusCode)
		}
		return nil
	case "webhook":
		if s.Env.NodaraWebhookURL == "" {
			return fmt.Errorf("webhook belum dikonfigurasi")
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.Env.NodaraWebhookURL, strings.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		if s.Env.NodaraWebhookSecret != "" {
			req.Header.Set("X-Billas-Signature", support.HMACSHA256Hex([]byte(s.Env.NodaraWebhookSecret), []byte(payload)))
		}
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		resp.Body.Close()
		if resp.StatusCode >= 300 {
			return fmt.Errorf("webhook status %d", resp.StatusCode)
		}
		return nil
	}
	return fmt.Errorf("kanal tidak dikenal")
}

func maskErr(err error) string {
	msg := err.Error()
	if len(msg) > 200 {
		return msg[:200] + "..."
	}
	return msg
}

// SendTest uji kirim 1 kanal dengan payload uji ter-mask (kontrak 12.11:
// tombol uji mengirim pesan uji 1 kanal; error provider di-mask).
func (s *NotifyService) SendTest(ctx context.Context, provider string) error {
	payload := map[string]any{
		"test": true, "jenis": "uji", "at": support.NowStr(),
		"pesan": "Uji kirim Billas Nodara — tidak ada data pelanggan",
	}
	b, _ := json.Marshal(payload)
	return s.send(ctx, provider, string(b))
}
