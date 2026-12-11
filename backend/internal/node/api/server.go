// Package api serves the hospital node's HTTP API under /api/v1: the
// generated strict server, its middleware and the one error mapper.
package api

import (
	"log/slog"
	"net/http"

	analyticsapi "github.com/hikiuzrx/saga/internal/node/api/analytics"
	eventsapi "github.com/hikiuzrx/saga/internal/node/api/events"
	"github.com/hikiuzrx/saga/internal/node/api/gen"
	identityapi "github.com/hikiuzrx/saga/internal/node/api/identity"
	notificationsapi "github.com/hikiuzrx/saga/internal/node/api/notifications"
	patientsapi "github.com/hikiuzrx/saga/internal/node/api/patients"
	platformapi "github.com/hikiuzrx/saga/internal/node/api/platform"
	recordsapi "github.com/hikiuzrx/saga/internal/node/api/records"
	resourcesapi "github.com/hikiuzrx/saga/internal/node/api/resources"
	searchapi "github.com/hikiuzrx/saga/internal/node/api/search"
	"github.com/hikiuzrx/saga/internal/node/domain"
)

// BasePath prefixes every operation of the spec.
const BasePath = "/api/v1"

// Server implements gen.StrictServerInterface by composing the module
// handlers. Operations no module implements fall through to unimplemented,
// which sits one level deeper so a module method always wins; two modules
// implementing the same operation is a compile error.
type Server struct {
	*identityapi.Identity
	*platformapi.Platform
	*resourcesapi.Resources
	*notificationsapi.Notifications
	*eventsapi.Events
	*patientsapi.Patients
	*recordsapi.Records
	*searchapi.Palette
	*analyticsapi.Analytics
	fallback
}

type fallback struct{ unimplemented }

var _ gen.StrictServerInterface = (*Server)(nil)

// Handler returns the /api/v1 handler with its middleware, outermost first:
// request id, access log, panic recovery, body limit, session auth.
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
