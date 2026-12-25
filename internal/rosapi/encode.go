// Package rosapi adalah klien RouterOS API binary tulisan sendiri (keputusan §8.3).
// Protokol: kata length-prefixed, kalimat diakhiri kata kosong, reply
// !re / !done / !trap / !fatal. Operasi dibatasi hanya yang dipakai Billas:
// hotspot user add/set/remove/print, PPP secret set/print, active remove,
// profile print/set rate-limit, simple queue print/set, telemetri print/ping
// read-only, export file dan file remove untuk backup router.
package rosapi

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// ErrTruncated dipakai decoder saat stream berakhir di tengah kata.
var ErrTruncated = errors.New("rosapi: stream terpotong di tengah kata")

// EncodeWord mengembalikan representasi length-prefixed 1 kata RouterOS.
// Aturan protokol (simetris dengan decodeLen di bawah; konvensi sama dengan
// implementasi klien RouterOS Go populer):
//
//	len < 0x80        -> 1 byte: len
//	len < 0x4000      -> 2 byte: len>>8 | 0x80, len & 0xFF
//	len < 0x200000    -> 3 byte: len>>16 | 0xC0, len>>8 & 0xFF, len & 0xFF
//	len < 0x10000000  -> 4 byte: len>>24 | 0xE0, len>>16, len>>8, len & 0xFF
//	else              -> byte 0xF0 lalu 4 byte panjang big-endian
func EncodeWord(s string) []byte {
	l := len(s)
	switch {
	case l < 0x80:
		return append([]byte{byte(l)}, s...)
	case l < 0x4000:
		b := []byte{byte(l>>8) | 0x80, byte(l & 0xFF)}
		return append(b, s...)
	case l < 0x200000:
		b := []byte{byte(l>>16) | 0xC0, byte((l >> 8) & 0xFF), byte(l & 0xFF)}
		return append(b, s...)
	case l < 0x10000000:
		b := []byte{byte(l>>24) | 0xE0, byte((l >> 16) & 0xFF), byte((l >> 8) & 0xFF), byte(l & 0xFF)}
		return append(b, s...)
	default:
		b := []byte{0xF0, 0, 0, 0, 0}
		binary.BigEndian.PutUint32(b[1:5], uint32(l))
		return append(b, s...)
	}
}

// AppendSentence menyusun kalimat lengkap: kata-kata lalu terminator kosong.
func AppendSentence(dst []byte, words []string) []byte {
	for _, w := range words {
		dst = append(dst, EncodeWord(w)...)
	}
	return append(dst, 0x00)
}

// EncodeSentence membangun kalimat lengkap sebagai buffer baru.
func EncodeSentence(words []string) []byte {
	return AppendSentence(nil, words)
}

// decodeLen membaca 1 header panjang dari reader dan mengembalikan panjang kata.
func decodeLen(r io.Reader) (int, error) {
	var b [1]byte
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return 0, err
	}
	c := b[0]
	switch {
	case c < 0x80:
		return int(c), nil
	case c < 0xC0:
		// (c & ~0xC0) << 8 | next
		var b2 [1]byte
		if _, err := io.ReadFull(r, b2[:]); err != nil {
			return 0, err
		}
		return (int(c&0x3F) << 8) | int(b2[0]), nil
	case c < 0xE0:
		var b2 [2]byte
		if _, err := io.ReadFull(r, b2[:]); err != nil {
			return 0, err
		}
		return (int(c&0x1F) << 16) | (int(b2[0]) << 8) | int(b2[1]), nil
	case c < 0xF0:
		var b2 [3]byte
		if _, err := io.ReadFull(r, b2[:]); err != nil {
			return 0, err
		}
		return (int(c&0x0F) << 24) | (int(b2[0]) << 16) | (int(b2[1]) << 8) | int(b2[2]), nil
	default:
		var b2 [4]byte
		if _, err := io.ReadFull(r, b2[:]); err != nil {
			return 0, err
		}
		return int(binary.BigEndian.Uint32(b2[:])), nil
	}
}

// ReadWord membaca 1 kata. Kata kosong (terminator) mengembalikan "" dan ok=true.
func ReadWord(r io.Reader) (string, error) {
	l, err := decodeLen(r)
	if err != nil {
		return "", err
	}
	if l == 0 {
		return "", nil
	}
	if l < 0 || l > maxWordLen {
		return "", fmt.Errorf("rosapi: panjang kata tidak wajar %d", l)
	}
	buf := make([]byte, l)
	if _, err := io.ReadFull(r, buf); err != nil {
		return "", ErrTruncated
	}
	return string(buf), nil
}

// maxWordLen menjaga memori: tidak ada kata RouterOS sah sebesar itu.
const maxWordLen = 16 << 20 // 16 MiB
