package api

import (
	"context"
	"net/http"

	"github.com/hikiuzrx/saga/internal/node/api/gen"
	"github.com/hikiuzrx/saga/internal/node/domain"
)

// RequireSecondFactor refuses the given operations with 403
// second_factor_required unless the session passed the second factor.
func RequireSecondFactor(operations map[string]bool) gen.StrictMiddlewareFunc {
	return func(f gen.StrictHandlerFunc, operationID string) gen.StrictHandlerFunc {
		if !operations[operationID] {
			return f
		}
		return func(ctx context.Context, w http.ResponseWriter, r *http.Request, req any) (any, error) {
			a, err := domain.ActorFrom(ctx)
			if err != nil {
				return nil, err
			}
			if !a.SecondFactor {
				return nil, domain.ErrSecondFactorRequired
			}
			return f(ctx, w, r, req)
		}
	}
}

// SecondFactorOperations need a session that passed the second factor. The
// patient-record operations join it with the records issue.
var SecondFactorOperations = map[string]bool{}
