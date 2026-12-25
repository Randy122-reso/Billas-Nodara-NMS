package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
)

// readBodyJSON membaca dan mem-parse body JSON dengan batas ukuran.
func readBodyJSON(r *http.Request, maxBytes int64, v any) error {
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxBytes+1))
	if err != nil {
		return err
	}
	if int64(len(raw)) > maxBytes {
		return errors.New("body terlalu besar")
	}
	return json.Unmarshal(raw, v)
}

// writeJSONAny menulis objek apa pun sebagai JSON dengan status.
func writeJSONAny(w http.ResponseWriter, status int, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal", "Gagal menyusun JSON")
		return
	}
	writeJSON(w, status, string(b))
}

// formInt64 membaca query/form integer.
func formInt64(r *http.Request, key string) int64 {
	n, _ := strconv.ParseInt(r.FormValue(key), 10, 64)
	return n
}
