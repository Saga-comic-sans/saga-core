package request

import (
	"context"
	"net"
	"net/http"
	"strings"
)

const CookieName = "saga_session"

type Info struct {
	ID        string
	IP        string
	UserAgent string
	Localhost bool
	PlainHTTP bool
}

type key struct{}

func With(ctx context.Context, i Info) context.Context { return context.WithValue(ctx, key{}, i) }

func From(ctx context.Context) Info {
	i, _ := ctx.Value(key{}).(Info)
	return i
}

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
		PlainHTTP: strings.EqualFold(strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0]), "http"),
	}
}

func SessionCookie(ctx context.Context, token string) string {
	c := http.Cookie{
		Name: CookieName, Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode,
		Secure: secure(From(ctx)),
	}
	if token == "" {
		c.MaxAge = -1
	}
	return c.String()
}

func secure(i Info) bool { return !i.Localhost && !i.PlainHTTP }
