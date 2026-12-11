package api

import (
	"context"

	"github.com/hikiuzrx/saga/internal/node/api/gen"
)

// unimplemented answers every operation of the spec with 501 not_implemented.
// Module handlers embedded in Server at a shallower depth take precedence.
// Written from gen.StrictServerInterface; add a method when the spec grows.
type unimplemented struct{}

// RequestAccess is not built yet.
func (unimplemented) RequestAccess(context.Context, gen.RequestAccessRequestObject) (gen.RequestAccessResponseObject, error) {
	return nil, ErrNotImplemented
}

// AskAssistant is not built yet.
func (unimplemented) AskAssistant(context.Context, gen.AskAssistantRequestObject) (gen.AskAssistantResponseObject, error) {
	return nil, ErrNotImplemented
}

// ListThreads is not built yet.
func (unimplemented) ListThreads(context.Context, gen.ListThreadsRequestObject) (gen.ListThreadsResponseObject, error) {
	return nil, ErrNotImplemented
}

// DeleteThread is not built yet.
func (unimplemented) DeleteThread(context.Context, gen.DeleteThreadRequestObject) (gen.DeleteThreadResponseObject, error) {
	return nil, ErrNotImplemented
}

// GetThread is not built yet.
func (unimplemented) GetThread(context.Context, gen.GetThreadRequestObject) (gen.GetThreadResponseObject, error) {
	return nil, ErrNotImplemented
}

// RenameThread is not built yet.
func (unimplemented) RenameThread(context.Context, gen.RenameThreadRequestObject) (gen.RenameThreadResponseObject, error) {
	return nil, ErrNotImplemented
}

// ListAudit is not built yet.
func (unimplemented) ListAudit(context.Context, gen.ListAuditRequestObject) (gen.ListAuditResponseObject, error) {
	return nil, ErrNotImplemented
}

// VerifyAudit is not built yet.
func (unimplemented) VerifyAudit(context.Context, gen.VerifyAuditRequestObject) (gen.VerifyAuditResponseObject, error) {
	return nil, ErrNotImplemented
}

// JoinNode is not built yet.
func (unimplemented) JoinNode(context.Context, gen.JoinNodeRequestObject) (gen.JoinNodeResponseObject, error) {
	return nil, ErrNotImplemented
}

// EnrolSecurityKey is not built yet.
func (unimplemented) EnrolSecurityKey(context.Context, gen.EnrolSecurityKeyRequestObject) (gen.EnrolSecurityKeyResponseObject, error) {
	return nil, ErrNotImplemented
}

// VerifySecondFactor is not built yet.
func (unimplemented) VerifySecondFactor(context.Context, gen.VerifySecondFactorRequestObject) (gen.VerifySecondFactorResponseObject, error) {
	return nil, ErrNotImplemented
}

// SignIn is not built yet.
func (unimplemented) SignIn(context.Context, gen.SignInRequestObject) (gen.SignInResponseObject, error) {
	return nil, ErrNotImplemented
}

// SignOut is not built yet.
func (unimplemented) SignOut(context.Context, gen.SignOutRequestObject) (gen.SignOutResponseObject, error) {
	return nil, ErrNotImplemented
}

// ListDepartments is not built yet.
func (unimplemented) ListDepartments(context.Context, gen.ListDepartmentsRequestObject) (gen.ListDepartmentsResponseObject, error) {
	return nil, ErrNotImplemented
}

// GetAnalytics is not built yet.
func (unimplemented) GetAnalytics(context.Context, gen.GetAnalyticsRequestObject) (gen.GetAnalyticsResponseObject, error) {
	return nil, ErrNotImplemented
}

// ExportAnalytics is not built yet.
func (unimplemented) ExportAnalytics(context.Context, gen.ExportAnalyticsRequestObject) (gen.ExportAnalyticsResponseObject, error) {
	return nil, ErrNotImplemented
}

// ListColumns is not built yet.
func (unimplemented) ListColumns(context.Context, gen.ListColumnsRequestObject) (gen.ListColumnsResponseObject, error) {
	return nil, ErrNotImplemented
}

// AddColumn is not built yet.
func (unimplemented) AddColumn(context.Context, gen.AddColumnRequestObject) (gen.AddColumnResponseObject, error) {
	return nil, ErrNotImplemented
}

// RemoveColumn is not built yet.
func (unimplemented) RemoveColumn(context.Context, gen.RemoveColumnRequestObject) (gen.RemoveColumnResponseObject, error) {
	return nil, ErrNotImplemented
}

// UpdateColumn is not built yet.
func (unimplemented) UpdateColumn(context.Context, gen.UpdateColumnRequestObject) (gen.UpdateColumnResponseObject, error) {
	return nil, ErrNotImplemented
}

// ListPatients is not built yet.
func (unimplemented) ListPatients(context.Context, gen.ListPatientsRequestObject) (gen.ListPatientsResponseObject, error) {
	return nil, ErrNotImplemented
}

// ExportPatients is not built yet.
func (unimplemented) ExportPatients(context.Context, gen.ExportPatientsRequestObject) (gen.ExportPatientsResponseObject, error) {
	return nil, ErrNotImplemented
}

// ListResources is not built yet.
func (unimplemented) ListResources(context.Context, gen.ListResourcesRequestObject) (gen.ListResourcesResponseObject, error) {
	return nil, ErrNotImplemented
}

// ResetDemoData is not built yet.
func (unimplemented) ResetDemoData(context.Context, gen.ResetDemoDataRequestObject) (gen.ResetDemoDataResponseObject, error) {
	return nil, ErrNotImplemented
}

// StreamEvents is not built yet.
func (unimplemented) StreamEvents(context.Context, gen.StreamEventsRequestObject) (gen.StreamEventsResponseObject, error) {
	return nil, ErrNotImplemented
}

// DownloadFile is not built yet.
func (unimplemented) DownloadFile(context.Context, gen.DownloadFileRequestObject) (gen.DownloadFileResponseObject, error) {
	return nil, ErrNotImplemented
}

// GetHealth is not built yet.
func (unimplemented) GetHealth(context.Context, gen.GetHealthRequestObject) (gen.GetHealthResponseObject, error) {
	return nil, ErrNotImplemented
}

// ListHospitals is not built yet.
func (unimplemented) ListHospitals(context.Context, gen.ListHospitalsRequestObject) (gen.ListHospitalsResponseObject, error) {
	return nil, ErrNotImplemented
}

// GetHospital is not built yet.
func (unimplemented) GetHospital(context.Context, gen.GetHospitalRequestObject) (gen.GetHospitalResponseObject, error) {
	return nil, ErrNotImplemented
}

// ReturnLoan is not built yet.
func (unimplemented) ReturnLoan(context.Context, gen.ReturnLoanRequestObject) (gen.ReturnLoanResponseObject, error) {
	return nil, ErrNotImplemented
}

// GetMe is not built yet.
func (unimplemented) GetMe(context.Context, gen.GetMeRequestObject) (gen.GetMeResponseObject, error) {
	return nil, ErrNotImplemented
}

// UpdateMe is not built yet.
func (unimplemented) UpdateMe(context.Context, gen.UpdateMeRequestObject) (gen.UpdateMeResponseObject, error) {
	return nil, ErrNotImplemented
}

// ChangePassword is not built yet.
func (unimplemented) ChangePassword(context.Context, gen.ChangePasswordRequestObject) (gen.ChangePasswordResponseObject, error) {
	return nil, ErrNotImplemented
}

// ListSessions is not built yet.
func (unimplemented) ListSessions(context.Context, gen.ListSessionsRequestObject) (gen.ListSessionsResponseObject, error) {
	return nil, ErrNotImplemented
}

// RevokeSession is not built yet.
func (unimplemented) RevokeSession(context.Context, gen.RevokeSessionRequestObject) (gen.RevokeSessionResponseObject, error) {
	return nil, ErrNotImplemented
}

// ListNotifications is not built yet.
func (unimplemented) ListNotifications(context.Context, gen.ListNotificationsRequestObject) (gen.ListNotificationsResponseObject, error) {
	return nil, ErrNotImplemented
}

// MarkNotificationsRead is not built yet.
func (unimplemented) MarkNotificationsRead(context.Context, gen.MarkNotificationsReadRequestObject) (gen.MarkNotificationsReadResponseObject, error) {
	return nil, ErrNotImplemented
}

// CreatePatient is not built yet.
func (unimplemented) CreatePatient(context.Context, gen.CreatePatientRequestObject) (gen.CreatePatientResponseObject, error) {
	return nil, ErrNotImplemented
}

// ImportPatients is not built yet.
func (unimplemented) ImportPatients(context.Context, gen.ImportPatientsRequestObject) (gen.ImportPatientsResponseObject, error) {
	return nil, ErrNotImplemented
}

// GetPatient is not built yet.
func (unimplemented) GetPatient(context.Context, gen.GetPatientRequestObject) (gen.GetPatientResponseObject, error) {
	return nil, ErrNotImplemented
}

// UpdatePatient is not built yet.
func (unimplemented) UpdatePatient(context.Context, gen.UpdatePatientRequestObject) (gen.UpdatePatientResponseObject, error) {
	return nil, ErrNotImplemented
}

// AddComment is not built yet.
func (unimplemented) AddComment(context.Context, gen.AddCommentRequestObject) (gen.AddCommentResponseObject, error) {
	return nil, ErrNotImplemented
}

// UpdateComment is not built yet.
func (unimplemented) UpdateComment(context.Context, gen.UpdateCommentRequestObject) (gen.UpdateCommentResponseObject, error) {
	return nil, ErrNotImplemented
}

// ListPatientFiles is not built yet.
func (unimplemented) ListPatientFiles(context.Context, gen.ListPatientFilesRequestObject) (gen.ListPatientFilesResponseObject, error) {
	return nil, ErrNotImplemented
}

// UploadPatientFile is not built yet.
func (unimplemented) UploadPatientFile(context.Context, gen.UploadPatientFileRequestObject) (gen.UploadPatientFileResponseObject, error) {
	return nil, ErrNotImplemented
}

// AddMedication is not built yet.
func (unimplemented) AddMedication(context.Context, gen.AddMedicationRequestObject) (gen.AddMedicationResponseObject, error) {
	return nil, ErrNotImplemented
}

// SaveRecord is not built yet.
func (unimplemented) SaveRecord(context.Context, gen.SaveRecordRequestObject) (gen.SaveRecordResponseObject, error) {
	return nil, ErrNotImplemented
}

// SignRecord is not built yet.
func (unimplemented) SignRecord(context.Context, gen.SignRecordRequestObject) (gen.SignRecordResponseObject, error) {
	return nil, ErrNotImplemented
}

// RestoreRecordVersion is not built yet.
func (unimplemented) RestoreRecordVersion(context.Context, gen.RestoreRecordVersionRequestObject) (gen.RestoreRecordVersionResponseObject, error) {
	return nil, ErrNotImplemented
}

// ShareRecord is not built yet.
func (unimplemented) ShareRecord(context.Context, gen.ShareRecordRequestObject) (gen.ShareRecordResponseObject, error) {
	return nil, ErrNotImplemented
}

// RevokeShare is not built yet.
func (unimplemented) RevokeShare(context.Context, gen.RevokeShareRequestObject) (gen.RevokeShareResponseObject, error) {
	return nil, ErrNotImplemented
}

// AddVital is not built yet.
func (unimplemented) AddVital(context.Context, gen.AddVitalRequestObject) (gen.AddVitalResponseObject, error) {
	return nil, ErrNotImplemented
}

// ListRequests is not built yet.
func (unimplemented) ListRequests(context.Context, gen.ListRequestsRequestObject) (gen.ListRequestsResponseObject, error) {
	return nil, ErrNotImplemented
}

// FulfilRequest is not built yet.
func (unimplemented) FulfilRequest(context.Context, gen.FulfilRequestRequestObject) (gen.FulfilRequestResponseObject, error) {
	return nil, ErrNotImplemented
}

// RespondToRequest is not built yet.
func (unimplemented) RespondToRequest(context.Context, gen.RespondToRequestRequestObject) (gen.RespondToRequestResponseObject, error) {
	return nil, ErrNotImplemented
}

// CreateResource is not built yet.
func (unimplemented) CreateResource(context.Context, gen.CreateResourceRequestObject) (gen.CreateResourceResponseObject, error) {
	return nil, ErrNotImplemented
}

// UpdateResource is not built yet.
func (unimplemented) UpdateResource(context.Context, gen.UpdateResourceRequestObject) (gen.UpdateResourceResponseObject, error) {
	return nil, ErrNotImplemented
}

// CreateLoan is not built yet.
func (unimplemented) CreateLoan(context.Context, gen.CreateLoanRequestObject) (gen.CreateLoanResponseObject, error) {
	return nil, ErrNotImplemented
}

// SetResourceShared is not built yet.
func (unimplemented) SetResourceShared(context.Context, gen.SetResourceSharedRequestObject) (gen.SetResourceSharedResponseObject, error) {
	return nil, ErrNotImplemented
}

// ListRoles is not built yet.
func (unimplemented) ListRoles(context.Context, gen.ListRolesRequestObject) (gen.ListRolesResponseObject, error) {
	return nil, ErrNotImplemented
}

// Search is not built yet.
func (unimplemented) Search(context.Context, gen.SearchRequestObject) (gen.SearchResponseObject, error) {
	return nil, ErrNotImplemented
}

// GetSettings is not built yet.
func (unimplemented) GetSettings(context.Context, gen.GetSettingsRequestObject) (gen.GetSettingsResponseObject, error) {
	return nil, ErrNotImplemented
}

// UpdateSettings is not built yet.
func (unimplemented) UpdateSettings(context.Context, gen.UpdateSettingsRequestObject) (gen.UpdateSettingsResponseObject, error) {
	return nil, ErrNotImplemented
}

// ListStaff is not built yet.
func (unimplemented) ListStaff(context.Context, gen.ListStaffRequestObject) (gen.ListStaffResponseObject, error) {
	return nil, ErrNotImplemented
}

// InviteStaff is not built yet.
func (unimplemented) InviteStaff(context.Context, gen.InviteStaffRequestObject) (gen.InviteStaffResponseObject, error) {
	return nil, ErrNotImplemented
}

// RemoveStaff is not built yet.
func (unimplemented) RemoveStaff(context.Context, gen.RemoveStaffRequestObject) (gen.RemoveStaffResponseObject, error) {
	return nil, ErrNotImplemented
}

// UpdateStaff is not built yet.
func (unimplemented) UpdateStaff(context.Context, gen.UpdateStaffRequestObject) (gen.UpdateStaffResponseObject, error) {
	return nil, ErrNotImplemented
}

// ListWorkflows is not built yet.
func (unimplemented) ListWorkflows(context.Context, gen.ListWorkflowsRequestObject) (gen.ListWorkflowsResponseObject, error) {
	return nil, ErrNotImplemented
}

// CreateWorkflowDraft is not built yet.
func (unimplemented) CreateWorkflowDraft(context.Context, gen.CreateWorkflowDraftRequestObject) (gen.CreateWorkflowDraftResponseObject, error) {
	return nil, ErrNotImplemented
}

// GetWorkflow is not built yet.
func (unimplemented) GetWorkflow(context.Context, gen.GetWorkflowRequestObject) (gen.GetWorkflowResponseObject, error) {
	return nil, ErrNotImplemented
}

// SaveWorkflow is not built yet.
func (unimplemented) SaveWorkflow(context.Context, gen.SaveWorkflowRequestObject) (gen.SaveWorkflowResponseObject, error) {
	return nil, ErrNotImplemented
}

// PublishWorkflow is not built yet.
func (unimplemented) PublishWorkflow(context.Context, gen.PublishWorkflowRequestObject) (gen.PublishWorkflowResponseObject, error) {
	return nil, ErrNotImplemented
}

// ExecuteWorkflow is not built yet.
func (unimplemented) ExecuteWorkflow(context.Context, gen.ExecuteWorkflowRequestObject) (gen.ExecuteWorkflowResponseObject, error) {
	return nil, ErrNotImplemented
}

// SetWorkflowStatus is not built yet.
func (unimplemented) SetWorkflowStatus(context.Context, gen.SetWorkflowStatusRequestObject) (gen.SetWorkflowStatusResponseObject, error) {
	return nil, ErrNotImplemented
}

// GetDemoSecondFactorCode is not built yet.
func (unimplemented) GetDemoSecondFactorCode(context.Context, gen.GetDemoSecondFactorCodeRequestObject) (gen.GetDemoSecondFactorCodeResponseObject, error) {
	return nil, ErrNotImplemented
}
