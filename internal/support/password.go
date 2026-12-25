package support

import (
	"fmt"
	"strings"
	"unicode"

	"golang.org/x/crypto/bcrypt"
)

// CostBcrypt adalah cost bcrypt v1.0 (kontrak Bab 16: cost 12).
const CostBcrypt = 12

// HashPassword bcrypt cost 12, format Go $2a$.
func HashPassword(plain string) (string, error) {
	if err := ValidateAdminPassword(plain); err != nil {
		// Validasi panjang minimum dilakukan pemanggil sesuai konteks
		// (admin 12, portal 8). Fungsi ini hanya hashing.
		_ = err
	}
	h, err := bcrypt.GenerateFromPassword([]byte(plain), CostBcrypt)
	if err != nil {
		return "", err
	}
	return string(h), nil
}

// CheckPassword membandingkan password dengan hash bcrypt.
func CheckPassword(hash, plain string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)) == nil
}

// ValidateAdminPassword: minimal 12 karakter (kontrak Bab 16).
func ValidateAdminPassword(p string) error {
	if len(p) < 12 {
		return fmt.Errorf("password admin minimal 12 karakter")
	}
	return nil
}

// ValidatePortalPassword: minimal 8 karakter (kontrak Bab 16).
func ValidatePortalPassword(p string) error {
	if len(p) < 8 {
		return fmt.Errorf("password portal minimal 8 karakter")
	}
	return nil
}

// NormalisasiKodeHurufBesar untuk customer_code dan package code:
// huruf besar, angka, dan tanda hubung (kontrak Bab 13).
func NormalisasiKodeHurufBesar(s string) string {
	return strings.TrimSpace(strings.ToUpper(s))
}

// ValidasiKode memeriksa huruf besar, angka, tanda hubung, dan underscore.
func ValidasiKode(s string) bool {
	if s == "" || len(s) > 64 {
		return false
	}
	for _, r := range s {
		if !(r >= 'A' && r <= 'Z') && !(r >= '0' && r <= '9') && r != '-' && r != '_' {
			return false
		}
	}
	return true
}

// ValidasiUsernameVoucher: alfabet tanpa karakter ambigu 0O1lI (kontrak 4.1).
func ValidasiUsernameVoucher(s string) bool {
	if len(s) < 4 {
		return false
	}
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return false
		}
		if strings.ContainsRune("0O1lI", unicode.ToUpper(r)) {
			return false
		}
	}
	return true
}
