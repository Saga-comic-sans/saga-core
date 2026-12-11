// Package request carries per-request facts (id, client, cookie policy) from
// the HTTP middleware to the module handlers.
package request

import (
	"context"
	"net"
	"net/http"
	"strings"
)

// CookieName is the session cookie.
const CookieName = "saga_session"

// Info describes one request.
type Info struct {
	ID        string
	IP        string
	UserAgent string
	Localhost bool // served from localhost: the session cookie may skip Secure
}

type key struct{}

// With returns ctx carrying i.
func With(ctx context.Context, i Info) context.Context { return context.WithValue(ctx, key{}, i) }

// From returns the request info of ctx (zero when absent).
func From(ctx context.Context) Info {
	i, _ := ctx.Value(key{}).(Info)
	return i
}

// Describe reads the client facts of r.
func Describe(r *http.Request, id string) Info {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		ip = r.RemoteAddr
	}
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return Info{
		ID: id, IP: ip, UserAgent: r.UserAgent(),
		Localhost: host == "localhost" || host == "127.0.0.1" || host == "::1" || strings.HasSuffix(host, ".localhost"),
	}
}

// SessionCookie returns the Set-Cookie value for token; an empty token
// expires the cookie.
func SessionCookie(ctx context.Context, token string) string {
	c := http.Cookie{
		Name: CookieName, Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode,
		Secure: !From(ctx).Localhost,
	}
	if token == "" {
		c.MaxAge = -1
	}
	return c.String()
}
