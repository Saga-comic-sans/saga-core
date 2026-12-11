package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

func TestClassify(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"validation", domain.Invalid("email", "Required"), 422, "validation"},
		{"unauthenticated", domain.ErrUnauthenticated, 401, "unauthenticated"},
		{"second factor", domain.ErrSecondFactorRequired, 403, "second_factor_required"},
		{"forbidden", fmt.Errorf("staff: %w", domain.ErrForbidden), 403, "forbidden"},
		{"not found", domain.ErrNotFound, 404, "not_found"},
		{"conflict", domain.ErrConflict, 409, "conflict"},
		{"too many", domain.ErrTooManyRequests, 429, "too_many_requests"},
		{"invalid", errors.Join(errInvalid, errors.New("bad json")), 400, "invalid"},
		{"not implemented", ErrNotImplemented, 501, "not_implemented"},
		{"internal", errors.New("pq: password authentication failed"), 500, "internal"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			status, body := Classify(c.err)
			if status != c.status || body.Error != c.code {
				t.Fatalf("Classify(%v) = %d %s, want %d %s", c.err, status, body.Error, c.status, c.code)
			}
			if status == 500 && body.Message != "Something went wrong on this node" {
				t.Fatalf("a 5xx leaks its cause: %q", body.Message)
			}
		})
	}
	_, body := Classify(domain.Invalid("email", "Required"))
	if body.Fields == nil || (*body.Fields)["email"] != "Required" {
		t.Fatalf("validation fields = %v", body.Fields)
	}
}

func TestRequireSecondFactor(t *testing.T) {
	t.Parallel()
	mw := RequireSecondFactor(map[string]bool{"GetRecord": true})
	called := false
	next := func(context.Context, http.ResponseWriter, *http.Request, any) (any, error) {
		called = true
		return "ok", nil
	}
	ctx := domain.WithActor(context.Background(), domain.Actor{StaffID: uuid.New()})

	if _, err := mw(next, "GetRecord")(ctx, nil, nil, nil); !errors.Is(err, domain.ErrSecondFactorRequired) || called {
		t.Fatalf("without the second factor: %v (called %v)", err, called)
	}
	passed := domain.WithActor(context.Background(), domain.Actor{StaffID: uuid.New(), SecondFactor: true})
	if _, err := mw(next, "GetRecord")(passed, nil, nil, nil); err != nil || !called {
		t.Fatalf("with the second factor: %v", err)
	}
	called = false
	if _, err := mw(next, "ListStaff")(ctx, nil, nil, nil); err != nil || !called {
		t.Fatalf("an unguarded operation: %v", err)
	}
}

type stubAuth struct{}

func (stubAuth) Authenticate(_ context.Context, token string) (domain.Actor, error) {
	if token == "good" {
		return domain.Actor{StaffID: uuid.New()}, nil
	}
	return domain.Actor{}, domain.ErrUnauthenticated
}

func TestAuth(t *testing.T) {
	t.Parallel()
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, err := domain.ActorFrom(r.Context())
		if err != nil && !public[r.Method+" "+r.URL.Path] {
			t.Errorf("%s %s reached the handler without an actor", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	h := Auth(stubAuth{})(ok)
	cases := []struct {
		method, path, cookie string
		status               int
	}{
		{"POST", "/api/v1/auth/sign-in", "", 204},
		{"POST", "/api/v1/auth/join", "", 204},
		{"GET", "/api/v1/healthz", "", 204},
		{"GET", "/api/v1/me", "", 401},
		{"GET", "/api/v1/patients", "", 401},
		{"GET", "/api/v1/me", "bad", 401},
		{"GET", "/api/v1/me", "good", 204},
	}
	for _, c := range cases {
		r := httptest.NewRequest(c.method, c.path, nil)
		if c.cookie != "" {
			r.AddCookie(&http.Cookie{Name: "saga_session", Value: c.cookie})
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.status {
			t.Errorf("%s %s cookie %q = %d, want %d", c.method, c.path, c.cookie, w.Code, c.status)
		}
	}
}

func TestRecover(t *testing.T) {
	t.Parallel()
	h := RequestID(Recover(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") })))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/me", nil))
	if w.Code != 500 || w.Header().Get(RequestIDHeader) == "" {
		t.Fatalf("panic = %d, request id %q", w.Code, w.Header().Get(RequestIDHeader))
	}
}
