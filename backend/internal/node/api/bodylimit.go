package api

import (
	"net/http"
	"strings"
)

// Body size limits: JSON bodies and file uploads (multipart).
const (
	MaxBodyBytes   = 1 << 20
	MaxUploadBytes = 20 << 20
)

// BodyLimit caps request bodies: 20 MiB for multipart uploads, 1 MiB otherwise.
func BodyLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limit := int64(MaxBodyBytes)
		if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
			limit = MaxUploadBytes
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		next.ServeHTTP(w, r)
	})
}
