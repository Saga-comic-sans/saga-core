package request

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSessionCookieSecure(t *testing.T) {
	tests := []struct {
		name   string
		host   string
		proto  string
		secure bool
	}{
		{"public host, no proxy header", "node-a.example.org", "", true},
		{"public host behind https", "node-a.example.org", "https", true},
		{"local door over plain http", "203.0.113.10:3002", "http", false},
		{"plain http, list form", "203.0.113.10:3002", "http, https", false},
		{"unknown proto keeps secure", "203.0.113.10:3002", "gopher", true},
		{"localhost", "localhost:3001", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "http://"+tt.host+"/", nil)
			r.Host = tt.host
			if tt.proto != "" {
				r.Header.Set("X-Forwarded-Proto", tt.proto)
			}
			ctx := With(context.Background(), Describe(r, "id"))
			got := strings.Contains(SessionCookie(ctx, "token"), "; Secure")
			if got != tt.secure {
				t.Fatalf("Secure = %v, want %v (cookie %q)", got, tt.secure, SessionCookie(ctx, "token"))
			}
		})
	}
}
