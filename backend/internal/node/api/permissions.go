package api

import (
	"context"
	"errors"
	"net/http"
	"reflect"

	"github.com/hikiuzrx/saga/internal/node/api/gen"
	"github.com/hikiuzrx/saga/internal/node/domain"
)

// Access is what the permission check needs from the store: the audit chain for denials and the department of a target.
type Access interface {
	domain.TxRunner
	domain.Auditor
	// DepartmentOf returns the department of a department (itself), patient, resource, file or loan; domain.ErrNotFound
	// when there is none.
	DepartmentOf(ctx context.Context, kind, id string) (string, error)
}

// Where the target department of an operation comes from.
const (
	none     = ""
	deptPath = "dept"
	body     = "body"
	patient  = "patient"
	resource = "resource"
	file     = "file"
	loan     = "loan"
	hospital = "hospital" // reads the whole hospital: needs hospital scope
)

type rule struct {
	action, object, target string
	network                bool // reaches other hospitals: needs network scope
}

// Open lists the operations with no role permission: public (sign-in, join, setup, health), the member's own data
// (profile, sessions, notifications, assistant threads, the event stream of ids), the network directory, or checked
// by the admin flag in the domain (staff, departments, roles, settings, audit, demo). Every other operation must be
// in Rules: one in neither is refused (TestEveryOperationIsChecked).
var Open = setOf(
	"GetHealth", "GetSetup", "SetupNode", "SignIn", "SignOut", "JoinNode", "VerifySecondFactor", "GetDemoSecondFactorCode",
	"GetMe", "UpdateMe", "ChangePassword", "EnrolSecurityKey", "ListSessions", "RevokeSession",
	"ListNotifications", "MarkNotificationsRead", "StreamEvents", "ListThreads", "GetThread", "RenameThread", "DeleteThread",
	"GetHospital", "ListHospitals", "GetBackups", "PingPeer", "GetSettings", "ListDepartments", "ListRoles", "ListStaff",
	"UpdateSettings", "CreateDepartment", "UpdateDepartment", "DeleteDepartment", "CreateRole", "UpdateRole", "DeleteRole",
	"InviteStaff", "UpdateStaff", "RemoveStaff", "ListAudit", "VerifyAudit", "ResetDemoData",
)

func setOf(xs ...string) map[string]bool {
	m := make(map[string]bool, len(xs))
	for _, x := range xs {
		m[x] = true
	}
	return m
}

// Rules is the permission every other operation needs (FR-ADM-006).
var Rules = map[string]rule{
	"ListPatients":            {"read", "patient", deptPath, false},
	"CreatePatient":           {"create", "patient", body, false},
	"ImportPatients":          {"create", "patient", body, false},
	"GetPatient":              {"read", "patient", patient, false},
	"UpdatePatient":           {"correct", "patient", patient, false},
	"ListColumns":             {"read", "patient", deptPath, false},
	"AddColumn":               {"correct", "patient", deptPath, false},
	"UpdateColumn":            {"correct", "patient", deptPath, false},
	"RemoveColumn":            {"correct", "patient", deptPath, false},
	"ExportPatients":          {"read", "patient", deptPath, false},
	"GetAnalytics":            {"read", "patient", deptPath, false},
	"ExportAnalytics":         {"read", "patient", deptPath, false},
	"Search":                  {"read", "patient", none, false},
	"AskAssistant":            {"read", "patient", hospital, false}, // its tools read any patient of the node
	"ListSurveillanceAlerts":  {"read", "patient", hospital, false},
	"UpdateSurveillanceAlert": {"correct", "patient", hospital, false},
	"ListSurveillanceSignals": {"read", "patient", hospital, false},
	"ScanSurveillance":        {"read", "patient", hospital, false},

	"GetFederatedOverview":   {"read", "workflow", none, true},
	"ListFederatedSessions":  {"read", "workflow", none, true},
	"GetFederatedSession":    {"read", "workflow", none, true},
	"CancelFederatedSession": {"release", "workflow", none, true},
	"ListPatientPredictions": {"read", "patient", patient, false},

	"SaveRecord":           {"create", "record", patient, false},
	"SignRecord":           {"verify", "record", patient, false},
	"RestoreRecordVersion": {"correct", "record", patient, false},
	"HeartbeatPresence":    {"read", "record", patient, false},
	"AddComment":           {"create", "record", patient, false},
	"UpdateComment":        {"create", "record", patient, false},
	"AddVital":             {"create", "record", patient, false},
	"ListPatientFiles":     {"read", "record", patient, false},
	"UploadPatientFile":    {"create", "record", patient, false},
	"DownloadFile":         {"read", "record", file, false},
	"ShareRecord":          {"share", "record", patient, true},
	"RevokeShare":          {"share", "record", patient, true},
	"RequestAccess":        {"read", "record", none, true},
	"AddMedication":        {"create", "prescription", patient, false},

	"ListResources":     {"read", "resource", deptPath, false},
	"CreateResource":    {"create", "resource", body, false},
	"UpdateResource":    {"correct", "resource", resource, false},
	"SetResourceShared": {"share", "resource", resource, true},
	"CreateLoan":        {"release", "resource", resource, true},
	"ReturnLoan":        {"release", "resource", loan, false},

	"ListWorkflows":       {"read", "workflow", none, false},
	"GetWorkflow":         {"read", "workflow", none, false},
	"CreateWorkflowDraft": {"create", "workflow", none, false},
	"SaveWorkflow":        {"create", "workflow", none, false},
	"PublishWorkflow":     {"release", "workflow", none, false},
	"SetWorkflowStatus":   {"release", "workflow", none, false},
	"ExecuteWorkflow":     {"create", "workflow", none, true},
	"ListRequests":        {"read", "workflow", none, false},
	"GetRequestLog":       {"read", "workflow", none, false},
	"RespondToRequest":    {"release", "workflow", none, true},
	"FulfilRequest":       {"release", "workflow", none, true},
}

// RequirePermission checks the actor's role grants before the handler runs; a denial is audited and returns 403.
func RequirePermission(access Access, clock domain.Clock) gen.StrictMiddlewareFunc {
	return func(f gen.StrictHandlerFunc, operationID string) gen.StrictHandlerFunc {
		r, ok := Rules[operationID]
		if !ok {
			if Open[operationID] {
				return f
			}
			return func(context.Context, http.ResponseWriter, *http.Request, any) (any, error) {
				return nil, domain.ErrForbidden // fail closed: an operation nobody classified
			}
		}
		return func(ctx context.Context, w http.ResponseWriter, req *http.Request, in any) (any, error) {
			depts, err := targetDepartments(ctx, access, r.target, in)
			if err != nil {
				return nil, err
			}
			if err := domain.RequirePermission(ctx, access, access, clock, r.action, r.object, depts, r.network); err != nil {
				return nil, err
			}
			return f(ctx, w, req, in)
		}
	}
}

func targetDepartments(ctx context.Context, access Access, target string, in any) ([]string, error) {
	if target == hospital {
		return []string{""}, nil // no department is the actor's: needs hospital scope
	}
	depts, err := rawDepartments(ctx, access, target, in)
	if err != nil || target == patient || target == resource || target == file || target == loan {
		return depts, err
	}
	// A department that does not exist is the handler's 404 or 422, not a scope question.
	known, seen := depts[:0:0], map[string]bool{}
	for _, d := range depts {
		if seen[d] {
			continue
		}
		seen[d] = true
		if _, err := access.DepartmentOf(ctx, "department", d); errors.Is(err, domain.ErrNotFound) {
			continue
		} else if err != nil {
			return nil, err
		}
		known = append(known, d)
	}
	return known, nil
}

func rawDepartments(ctx context.Context, access Access, target string, in any) ([]string, error) {
	switch target {
	case deptPath:
		return []string{field(in, "Dept")}, nil
	case body:
		switch b := in.(type) {
		case gen.CreatePatientRequestObject:
			if b.Body != nil {
				return []string{b.Body.DepartmentId}, nil
			}
		case gen.ImportPatientsRequestObject:
			if b.Body != nil {
				out := make([]string, len(*b.Body))
				for i, p := range *b.Body {
					out[i] = p.DepartmentId
				}
				return out, nil
			}
		case gen.CreateResourceRequestObject:
			if b.Body != nil {
				return []string{b.Body.DepartmentId}, nil
			}
		}
		return nil, nil
	case patient, resource, file, loan:
		d, err := access.DepartmentOf(ctx, target, field(in, "Id"))
		if errors.Is(err, domain.ErrNotFound) {
			return nil, nil // the handler answers 404
		}
		if err != nil {
			return nil, err
		}
		to, err := moveTarget(ctx, access, in)
		return append([]string{d}, to...), err
	}
	return nil, nil
}

// moveTarget is the department a patient update moves the patient to: the actor needs the permission there too. An
// unknown department is the domain's 422.
func moveTarget(ctx context.Context, access Access, in any) ([]string, error) {
	b, ok := in.(gen.UpdatePatientRequestObject)
	if !ok || b.Body == nil || b.Body.DepartmentId == nil {
		return nil, nil
	}
	d, err := access.DepartmentOf(ctx, "department", *b.Body.DepartmentId)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return []string{d}, nil
}

// field reads a string field (a path parameter) of a generated request object.
func field(in any, name string) string {
	v := reflect.ValueOf(in)
	if v.Kind() != reflect.Struct {
		return ""
	}
	if f := v.FieldByName(name); f.IsValid() && f.Kind() == reflect.String {
		return f.String()
	}
	return ""
}
