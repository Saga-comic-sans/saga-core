package api

import (
	"context"

	"github.com/hikiuzrx/saga/internal/node/api/gen"
)

type unimplemented struct{}

func (unimplemented) RequestAccess(context.Context, gen.RequestAccessRequestObject) (gen.RequestAccessResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) AskAssistant(context.Context, gen.AskAssistantRequestObject) (gen.AskAssistantResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) ListThreads(context.Context, gen.ListThreadsRequestObject) (gen.ListThreadsResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) DeleteThread(context.Context, gen.DeleteThreadRequestObject) (gen.DeleteThreadResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) GetThread(context.Context, gen.GetThreadRequestObject) (gen.GetThreadResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) RenameThread(context.Context, gen.RenameThreadRequestObject) (gen.RenameThreadResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) ListAudit(context.Context, gen.ListAuditRequestObject) (gen.ListAuditResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) VerifyAudit(context.Context, gen.VerifyAuditRequestObject) (gen.VerifyAuditResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) JoinNode(context.Context, gen.JoinNodeRequestObject) (gen.JoinNodeResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) EnrolSecurityKey(context.Context, gen.EnrolSecurityKeyRequestObject) (gen.EnrolSecurityKeyResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) VerifySecondFactor(context.Context, gen.VerifySecondFactorRequestObject) (gen.VerifySecondFactorResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) SignIn(context.Context, gen.SignInRequestObject) (gen.SignInResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) SignOut(context.Context, gen.SignOutRequestObject) (gen.SignOutResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) ListDepartments(context.Context, gen.ListDepartmentsRequestObject) (gen.ListDepartmentsResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) GetAnalytics(context.Context, gen.GetAnalyticsRequestObject) (gen.GetAnalyticsResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) ExportAnalytics(context.Context, gen.ExportAnalyticsRequestObject) (gen.ExportAnalyticsResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) ListColumns(context.Context, gen.ListColumnsRequestObject) (gen.ListColumnsResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) AddColumn(context.Context, gen.AddColumnRequestObject) (gen.AddColumnResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) RemoveColumn(context.Context, gen.RemoveColumnRequestObject) (gen.RemoveColumnResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) UpdateColumn(context.Context, gen.UpdateColumnRequestObject) (gen.UpdateColumnResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) ListPatients(context.Context, gen.ListPatientsRequestObject) (gen.ListPatientsResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) ExportPatients(context.Context, gen.ExportPatientsRequestObject) (gen.ExportPatientsResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) ListResources(context.Context, gen.ListResourcesRequestObject) (gen.ListResourcesResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) ResetDemoData(context.Context, gen.ResetDemoDataRequestObject) (gen.ResetDemoDataResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) StreamEvents(context.Context, gen.StreamEventsRequestObject) (gen.StreamEventsResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) DownloadFile(context.Context, gen.DownloadFileRequestObject) (gen.DownloadFileResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) GetHealth(context.Context, gen.GetHealthRequestObject) (gen.GetHealthResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) ListHospitals(context.Context, gen.ListHospitalsRequestObject) (gen.ListHospitalsResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) GetHospital(context.Context, gen.GetHospitalRequestObject) (gen.GetHospitalResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) ReturnLoan(context.Context, gen.ReturnLoanRequestObject) (gen.ReturnLoanResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) GetMe(context.Context, gen.GetMeRequestObject) (gen.GetMeResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) UpdateMe(context.Context, gen.UpdateMeRequestObject) (gen.UpdateMeResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) ChangePassword(context.Context, gen.ChangePasswordRequestObject) (gen.ChangePasswordResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) ListSessions(context.Context, gen.ListSessionsRequestObject) (gen.ListSessionsResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) RevokeSession(context.Context, gen.RevokeSessionRequestObject) (gen.RevokeSessionResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) ListNotifications(context.Context, gen.ListNotificationsRequestObject) (gen.ListNotificationsResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) MarkNotificationsRead(context.Context, gen.MarkNotificationsReadRequestObject) (gen.MarkNotificationsReadResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) CreatePatient(context.Context, gen.CreatePatientRequestObject) (gen.CreatePatientResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) ImportPatients(context.Context, gen.ImportPatientsRequestObject) (gen.ImportPatientsResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) GetPatient(context.Context, gen.GetPatientRequestObject) (gen.GetPatientResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) UpdatePatient(context.Context, gen.UpdatePatientRequestObject) (gen.UpdatePatientResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) AddComment(context.Context, gen.AddCommentRequestObject) (gen.AddCommentResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) UpdateComment(context.Context, gen.UpdateCommentRequestObject) (gen.UpdateCommentResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) ListPatientFiles(context.Context, gen.ListPatientFilesRequestObject) (gen.ListPatientFilesResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) UploadPatientFile(context.Context, gen.UploadPatientFileRequestObject) (gen.UploadPatientFileResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) AddMedication(context.Context, gen.AddMedicationRequestObject) (gen.AddMedicationResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) SaveRecord(context.Context, gen.SaveRecordRequestObject) (gen.SaveRecordResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) SignRecord(context.Context, gen.SignRecordRequestObject) (gen.SignRecordResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) RestoreRecordVersion(context.Context, gen.RestoreRecordVersionRequestObject) (gen.RestoreRecordVersionResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) ShareRecord(context.Context, gen.ShareRecordRequestObject) (gen.ShareRecordResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) RevokeShare(context.Context, gen.RevokeShareRequestObject) (gen.RevokeShareResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) AddVital(context.Context, gen.AddVitalRequestObject) (gen.AddVitalResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) ListRequests(context.Context, gen.ListRequestsRequestObject) (gen.ListRequestsResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) FulfilRequest(context.Context, gen.FulfilRequestRequestObject) (gen.FulfilRequestResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) RespondToRequest(context.Context, gen.RespondToRequestRequestObject) (gen.RespondToRequestResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) CreateResource(context.Context, gen.CreateResourceRequestObject) (gen.CreateResourceResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) UpdateResource(context.Context, gen.UpdateResourceRequestObject) (gen.UpdateResourceResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) CreateLoan(context.Context, gen.CreateLoanRequestObject) (gen.CreateLoanResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) SetResourceShared(context.Context, gen.SetResourceSharedRequestObject) (gen.SetResourceSharedResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) ListRoles(context.Context, gen.ListRolesRequestObject) (gen.ListRolesResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) Search(context.Context, gen.SearchRequestObject) (gen.SearchResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) GetSettings(context.Context, gen.GetSettingsRequestObject) (gen.GetSettingsResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) UpdateSettings(context.Context, gen.UpdateSettingsRequestObject) (gen.UpdateSettingsResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) ListStaff(context.Context, gen.ListStaffRequestObject) (gen.ListStaffResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) InviteStaff(context.Context, gen.InviteStaffRequestObject) (gen.InviteStaffResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) RemoveStaff(context.Context, gen.RemoveStaffRequestObject) (gen.RemoveStaffResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) UpdateStaff(context.Context, gen.UpdateStaffRequestObject) (gen.UpdateStaffResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) ListWorkflows(context.Context, gen.ListWorkflowsRequestObject) (gen.ListWorkflowsResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) CreateWorkflowDraft(context.Context, gen.CreateWorkflowDraftRequestObject) (gen.CreateWorkflowDraftResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) GetWorkflow(context.Context, gen.GetWorkflowRequestObject) (gen.GetWorkflowResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) SaveWorkflow(context.Context, gen.SaveWorkflowRequestObject) (gen.SaveWorkflowResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) PublishWorkflow(context.Context, gen.PublishWorkflowRequestObject) (gen.PublishWorkflowResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) ExecuteWorkflow(context.Context, gen.ExecuteWorkflowRequestObject) (gen.ExecuteWorkflowResponseObject, error) {
	return nil, ErrNotImplemented
}

func (unimplemented) SetWorkflowStatus(context.Context, gen.SetWorkflowStatusRequestObject) (gen.SetWorkflowStatusResponseObject, error) {
	return nil, ErrNotImplemented
}
