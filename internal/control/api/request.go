package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
)

const maxBodyBytes = 1 << 20

// ReadJSON decodes one JSON object into a request struct. On failure it writes
// the response and the handler must return immediately.
func ReadJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	return readLimitedJSON(w, r, dst, maxBodyBytes)
}
func readLimitedJSON(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) bool {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		writeError(w, 415, "unsupported_media_type", "Expected application/json.")
		return false
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBytes))
	var limit *http.MaxBytesError
	if errors.As(err, &limit) {
		writeError(w, 413, "body_too_large", "Request exceeds the size limit.")
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err != nil || !bytes.HasPrefix(bytes.TrimSpace(body), []byte("{")) || dec.Decode(dst) != nil || dec.Decode(new(any)) != io.EOF {
		writeError(w, 400, "invalid_json", "Expected one JSON object with valid fields.")
		return false
	}
	return true
}
