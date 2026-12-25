package qris

import (
	"encoding/base64"
	"errors"

	qrcode "github.com/skip2/go-qrcode"
)

// PosterData adalah data tampil poster QRIS (kontrak §12.7): brand, logo,
// merchant, NMID ter-mask sesuai flag, base, kode unik, payable, qr_data_uri.
// Poster tidak mengubah QR, tidak membawa payload penuh ke template,
// tidak hardcode NMID atau merchant.
type PosterData struct {
	Show       bool   // FEATURE_QRIS_DYNAMIC_POSTER
	Brand      string // QRIS_DYNAMIC_POSTER_BRAND, default R.NET WIFI
	LogoURL    string // QRIS_DYNAMIC_POSTER_LOGO, misal /assets/rnet.svg
	Merchant   string // Tag 59 dari payload
	NMIDMasked string // Tag 51 sub 02 ter-mask, hanya jika flag tampil
	Base       int64  // base amount (tagihan)
	UniqueCode int64  // kode unik / kode tetap
	Payable    int64  // nominal terkunci
	QRDataURI  string // data:image/png;base64,... untuk <img>
}

// ErrPoster tidak menghentikan pembayaran: flag poster OFF berarti
// QR polos tampil sebagai fallback (kontrak 4.8).
var ErrPosterDisabled = errors.New("poster dinonaktifkan, tampilkan QR polos")

// NewPosterData menyiapkan data poster dari payload statis merchant.
// amountPayable = base + kode. Fungsi ini tidak pernah mengubah payload.
func NewPosterData(payload string, brand, logoURL string, showNMID, showBase, showUnique, posterEnabled bool, base, uniqueCode, payable int64) (*PosterData, error) {
	if !posterEnabled {
		return nil, ErrPosterDisabled
	}
	list, err := ParseTLV(payload)
	if err != nil {
		return nil, err
	}
	if err := VerifyCRC(payload); err != nil {
		return nil, err
	}
	nmid := MaskNMID(DecodeNMID(list))
	if !showNMID {
		nmid = ""
	}
	uri, err := QRDataURI(payload)
	if err != nil {
		return nil, err
	}
	p := &PosterData{
		Show:       true,
		Brand:      brand,
		LogoURL:    logoURL,
		Merchant:   DecodeMerchant(list),
		NMIDMasked: nmid,
		Base:       base,
		UniqueCode: uniqueCode,
		Payable:    payable,
		QRDataURI:  uri,
	}
	if !showBase {
		p.Base = 0
	}
	if !showUnique {
		p.UniqueCode = 0
	}
	return p, nil
}

// QRDataURI merender payload menjadi PNG QR dan membungkusnya data URI.
// img-src data: diizinkan CSP khusus untuk ini (kontrak 16.2).
func QRDataURI(payload string) (string, error) {
	png, err := qrcode.Encode(payload, qrcode.Medium, 512)
	if err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(png), nil
}
