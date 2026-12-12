package api

import (
	"log/slog"
	"net/http"

	analyticsapi "github.com/hikiuzrx/saga/internal/node/api/analytics"
	assistantapi "github.com/hikiuzrx/saga/internal/node/api/assistant"
	backupsapi "github.com/hikiuzrx/saga/internal/node/api/backups"
	eventsapi "github.com/hikiuzrx/saga/internal/node/api/events"
	federatedapi "github.com/hikiuzrx/saga/internal/node/api/federated"
	"github.com/hikiuzrx/saga/internal/node/api/gen"
	identityapi "github.com/hikiuzrx/saga/internal/node/api/identity"
	notificationsapi "github.com/hikiuzrx/saga/internal/node/api/notifications"
	patientsapi "github.com/hikiuzrx/saga/internal/node/api/patients"
	platformapi "github.com/hikiuzrx/saga/internal/node/api/platform"
	recordsapi "github.com/hikiuzrx/saga/internal/node/api/records"
	resourcesapi "github.com/hikiuzrx/saga/internal/node/api/resources"
	searchapi "github.com/hikiuzrx/saga/internal/node/api/search"
	surveillanceapi "github.com/hikiuzrx/saga/internal/node/api/surveillance"
	workflowsapi "github.com/hikiuzrx/saga/internal/node/api/workflows"
	"github.com/hikiuzrx/saga/internal/node/domain"
)

const BasePath = "/api/v1"

type Server struct {
	*assistantapi.Assistant
	*identityapi.Identity
	*platformapi.Platform
	*resourcesapi.Resources
	*notificationsapi.Notifications
	*eventsapi.Events
	*patientsapi.Patients
	*recordsapi.Records
	*surveillanceapi.Surveillance
	*searchapi.Palette
	*analyticsapi.Analytics
	*workflowsapi.Workflows
	*federatedapi.Federated
	*backupsapi.Backups
	fallback
}

type fallback struct{ unimplemented }

var _ gen.StrictServerInterface = (*Server)(nil)

func Handler(s *Server, auth Authenticator, access Access, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc(BasePath+"/", func(w http.ResponseWriter, r *http.Request) { WriteError(w, r, domain.ErrNotFound) })
	strict := gen.NewStrictHandlerWithOptions(s, []gen.StrictMiddlewareFunc{RequirePermission(access, domain.SystemClock{}), RequireSecondFactor(SecondFactorOperations)},
		gen.StrictHTTPServerOptions{RequestErrorHandlerFunc: writeInvalid, ResponseErrorHandlerFunc: WriteError})
	gen.HandlerWithOptions(strict, gen.StdHTTPServerOptions{BaseURL: BasePath, BaseRouter: mux, ErrorHandlerFunc: writeInvalid})

	var h http.Handler = mux
	for _, mw := range []func(http.Handler) http.Handler{Auth(auth), BodyLimit, Recover, AccessLog(logger), RequestID} {
		h = mw(h)
	}
	return h
}
