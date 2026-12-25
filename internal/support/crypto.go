package support

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// aadBillas adalah AAD tetap AES-256-GCM (kontrak Bab 16).
const aadBillas = "billas-secret-v1"

// ErrFormatSecretFormat ditolak saat dekripsi format tidak dikenal.
var ErrFormatSecret = errors.New("format secret tidak dikenal")

// Encrypt AES-256-GCM (kontrak Bab 16): hasil "v1:" + base64 standar dari
// nonce 12 byte acak diikuti ciphertext dan tag. Kunci 32 byte dari base64.
func Encrypt(key32 []byte, plaintext string) (string, error) {
	if len(key32) != 32 {
		return "", fmt.Errorf("kunci enkripsi harus 32 byte, dapat %d", len(key32))
	}
	block, err := aes.NewCipher(key32)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nil, nonce, []byte(plaintext), []byte(aadBillas))
	return "v1:" + base64.StdEncoding.EncodeToString(append(nonce, sealed...)), nil
}

// Decrypt membuka format "v1:...". Format lain ditolak.
func Decrypt(key32 []byte, sealed string) (string, error) {
	if len(key32) != 32 {
		return "", fmt.Errorf("kunci enkripsi harus 32 byte, dapat %d", len(key32))
	}
	if !strings.HasPrefix(sealed, "v1:") {
		return "", ErrFormatSecret
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(sealed, "v1:"))
	if err != nil {
		return "", ErrFormatSecret
	}
	block, err := aes.NewCipher(key32)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", ErrFormatSecret
	}
	nonce, body := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, body, []byte(aadBillas))
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// KeyFromBase64 membaca kunci base64 32 byte dari env ENCRYPTION_KEY.
func KeyFromBase64(s string) ([]byte, error) {
	k, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("ENCRYPTION_KEY bukan base64 valid")
	}
	if len(k) != 32 {
		return nil, fmt.Errorf("ENCRYPTION_KEY harus 32 byte setelah didekode (base64 dari 32 byte acak)")
	}
	return k, nil
}

// RandomToken mengembalikan token acak n byte sebagai base64url tanpa padding.
// Kontrak session: token 32 byte crypto/rand base64url.
func RandomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// RandomHex mengembalikan n byte acak sebagai hex (2n karakter).
func RandomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// SHA256Hex hash SHA-256 hex (untuk token session dan CSRF di database).
func SHA256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// HMACSHA256Hex HMAC-SHA256 hex dari pesan dengan kunci.
func HMACSHA256Hex(key, message []byte) string {
	mac := hmac.New(sha256.New, key)
	mac.Write(message)
	return hex.EncodeToString(mac.Sum(nil))
}

// HMACSHA256Bytes HMAC-SHA256 biner.
func HMACSHA256Bytes(key, message []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write(message)
	return mac.Sum(nil)
}

// ConstantTimeEqualHex perbandingan hex constant-time (signature webhook).
func ConstantTimeEqualHex(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// CSRFTokenDerive menurunkan token CSRF dari token session:
// HMAC-SHA256(sessionToken, "billas-csrf-v1"). Database hanya menyimpan
// hash-nya (kontrak Bab 16) sehingga token tetap bisa dirender dari cookie.
func CSRFTokenDerive(sessionToken string) string {
	return HMACSHA256Hex([]byte(sessionToken), []byte("billas-csrf-v1"))
}
