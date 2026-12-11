package api

import (
	"net/http"
	"regexp"

	"github.com/hikiuzrx/saga/internal/node/api/request"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// RequestIDHeader carries the request id in and out.
const RequestIDHeader = "X-Request-Id"

var safeID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// RequestID keeps a well-formed incoming X-Request-Id or makes one, echoes it
// and puts the request info in the context.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(RequestIDHeader)
		if !safeID.MatchString(id) {
			id = uuid.New().String()
		}
		w.Header().Set(RequestIDHeader, id)
		next.ServeHTTP(w, r.WithContext(request.With(r.Context(), request.Describe(r, id))))
	})
}
