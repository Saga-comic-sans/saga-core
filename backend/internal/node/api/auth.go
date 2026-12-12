package api

import (
	"context"
	"net/http"

	"github.com/hikiuzrx/saga/internal/node/api/request"
	"github.com/hikiuzrx/saga/internal/node/domain"
)

type Authenticator interface {
	Authenticate(ctx context.Context, token string) (domain.Actor, error)
}

var public = map[string]bool{
	"POST " + BasePath + "/auth/sign-in": true,
	"POST " + BasePath + "/auth/join":    true,
	"GET " + BasePath + "/healthz":       true,
	"GET " + BasePath + "/setup":         true,
	"POST " + BasePath + "/setup":        true,
}

func Auth(auth Authenticator) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if public[r.Method+" "+r.URL.Path] {
				next.ServeHTTP(w, r)
				return
			}
			c, err := r.Cookie(request.CookieName)
			if err != nil {
				WriteError(w, r, domain.ErrUnauthenticated)
				return
			}
			actor, err := auth.Authenticate(r.Context(), c.Value)
			if err != nil {
				WriteError(w, r, err)
				return
			}
			next.ServeHTTP(w, r.WithContext(domain.WithActor(r.Context(), actor)))
		})
	}
}
