package api

import (
	"log/slog"
	"net/http"

	"github.com/hikiuzrx/saga/internal/node/api/gen"
	identityapi "github.com/hikiuzrx/saga/internal/node/api/identity"
	patientsapi "github.com/hikiuzrx/saga/internal/node/api/patients"
	platformapi "github.com/hikiuzrx/saga/internal/node/api/platform"
	recordsapi "github.com/hikiuzrx/saga/internal/node/api/records"
	"github.com/hikiuzrx/saga/internal/node/domain"
)

const BasePath = "/api/v1"

type Server struct {
	*identityapi.Identity
	*platformapi.Platform
	*patientsapi.Patients
	*recordsapi.Records
	fallback
}

type fallback struct{ unimplemented }

var _ gen.StrictServerInterface = (*Server)(nil)

func Handler(s *Server, auth Authenticator, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc(BasePath+"/", func(w http.ResponseWriter, r *http.Request) { WriteError(w, r, domain.ErrNotFound) })
	strict := gen.NewStrictHandlerWithOptions(s, []gen.StrictMiddlewareFunc{RequireSecondFactor(SecondFactorOperations)},
		gen.StrictHTTPServerOptions{RequestErrorHandlerFunc: writeInvalid, ResponseErrorHandlerFunc: WriteError})
	gen.HandlerWithOptions(strict, gen.StdHTTPServerOptions{BaseURL: BasePath, BaseRouter: mux, ErrorHandlerFunc: writeInvalid})

	var h http.Handler = mux
	for _, mw := range []func(http.Handler) http.Handler{Auth(auth), BodyLimit, Recover, AccessLog(logger), RequestID} {
		h = mw(h)
	}
	return h
}
