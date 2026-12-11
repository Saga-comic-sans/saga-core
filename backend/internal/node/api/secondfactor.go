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

// SecondFactorOperations need a session that passed the second factor: every
// operation whose spec description says so.
var SecondFactorOperations = map[string]bool{
	"ListPatients": true, "CreatePatient": true, "ImportPatients": true, "GetPatient": true, "UpdatePatient": true,
	"ExportPatients": true, "SaveRecord": true, "SignRecord": true, "RestoreRecordVersion": true, "AddComment": true, "HeartbeatPresence": true,
	"UpdateComment": true, "AddVital": true, "AddMedication": true, "ListPatientFiles": true, "UploadPatientFile": true,
	"DownloadFile": true, "ShareRecord": true, "RevokeShare": true, "RequestAccess": true,
}
