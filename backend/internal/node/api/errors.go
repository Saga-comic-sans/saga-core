package api

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/hikiuzrx/saga/internal/node/api/gen"
	"github.com/hikiuzrx/saga/internal/node/api/request"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/pkg/json"
)

var ErrNotImplemented = errors.New("not implemented")

var errInvalid = errors.New("invalid request")

var mapping = []struct {
	err     error
	status  int
	code    string
	message string
}{
	{domain.ErrValidation, http.StatusUnprocessableEntity, "validation", "Some fields are not valid"},
	{domain.ErrUnauthenticated, http.StatusUnauthorized, "unauthenticated", "The e-mail or password is not correct, or the session has ended"},
	{domain.ErrSecondFactorRequired, http.StatusForbidden, "second_factor_required", "Confirm it is you with your second factor first"},
	{domain.ErrForbidden, http.StatusForbidden, "forbidden", "You are not allowed to do this"},
	{domain.ErrNotFound, http.StatusNotFound, "not_found", "Not found on this node"},
	{domain.ErrConflict, http.StatusConflict, "conflict", "This conflicts with the current state"},
	{domain.ErrTooManyRequests, http.StatusTooManyRequests, "too_many_requests", "Too many attempts. Try again in 15 minutes"},
	{errInvalid, http.StatusBadRequest, "invalid", "The request is malformed"},
	{domain.ErrNotAllowed, http.StatusBadRequest, "invalid", "This is not allowed"},
	{ErrNotImplemented, http.StatusNotImplemented, "not_implemented", "This is not built yet"},
}

func Classify(err error) (int, gen.Error) {
	for _, m := range mapping {
		if errors.Is(err, m.err) {
			body := gen.Error{Error: m.code, Message: m.message}
			var v *domain.ValidationError
			if errors.As(err, &v) && len(v.Fields) > 0 {
				body.Fields = &v.Fields
			}
			return m.status, body
		}
	}
	return http.StatusInternalServerError, gen.Error{Error: "internal", Message: "Something went wrong on this node"}
}

func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	status, body := Classify(err)
	if status >= 500 && status != http.StatusNotImplemented {
		slog.ErrorContext(r.Context(), "request failed", "request_id", request.From(r.Context()).ID, "err", err)
	}
	json.Write(w, status, body)
}

func writeInvalid(w http.ResponseWriter, r *http.Request, err error) {
	WriteError(w, r, errors.Join(errInvalid, err))
}
