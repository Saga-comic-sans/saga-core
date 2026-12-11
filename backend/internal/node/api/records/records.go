// Package records serves the patient record: save, sign, restore, comments,
// vitals, medications, files and shares. Handlers decode, call the domain and map.
package records

import (
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/hikiuzrx/saga/internal/node/api/gen"
	patientsapi "github.com/hikiuzrx/saga/internal/node/api/patients"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/patients"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Records implements the records part of gen.StrictServerInterface.
type Records struct {
	svc *patients.Service
}

// New returns the records handlers.
func New(svc *patients.Service) *Records { return &Records{svc: svc} }

var parseID = patientsapi.ParseID

// SaveRecord implements gen.StrictServerInterface. If-Match, when sent, must
// equal baseVersion.
func (h *Records) SaveRecord(ctx context.Context, req gen.SaveRecordRequestObject) (gen.SaveRecordResponseObject, error) {
	id, err := parseID(req.Id)
	if err != nil {
		return nil, err
	}
	if m := req.Params.IfMatch; m != nil && *m != req.Body.BaseVersion {
		return nil, domain.ErrConflict
	}
	s, err := h.svc.SaveRecord(ctx, id, req.Body.BaseVersion, req.Body.Html)
	if err != nil {
		return nil, err
	}
	return gen.SaveRecord200JSONResponse{SavedAt: s.At, Version: s.Version}, nil
}

// SignRecord implements gen.StrictServerInterface.
func (h *Records) SignRecord(ctx context.Context, req gen.SignRecordRequestObject) (gen.SignRecordResponseObject, error) {
	id, err := parseID(req.Id)
	if err != nil {
		return nil, err
	}
	v, err := h.svc.SignRecord(ctx, id)
	if err != nil {
		return nil, err
	}
	return gen.SignRecord200JSONResponse(patientsapi.ToVersion(v, versionLabel(v)+" · live")), nil
}

// RestoreRecordVersion implements gen.StrictServerInterface.
func (h *Records) RestoreRecordVersion(ctx context.Context, req gen.RestoreRecordVersionRequestObject) (gen.RestoreRecordVersionResponseObject, error) {
	id, err := parseID(req.Id)
	if err != nil {
		return nil, err
	}
	vid, err := parseID(req.VersionId)
	if err != nil {
		return nil, err
	}
	s, err := h.svc.RestoreVersion(ctx, id, vid)
	if err != nil {
		return nil, err
	}
	return gen.RestoreRecordVersion200JSONResponse{SavedAt: s.At, Version: s.Version}, nil
}

// AddComment implements gen.StrictServerInterface.
func (h *Records) AddComment(ctx context.Context, req gen.AddCommentRequestObject) (gen.AddCommentResponseObject, error) {
	id, err := parseID(req.Id)
	if err != nil {
		return nil, err
	}
	in := patients.NewComment{Body: req.Body.Body, Section: req.Body.Section}
	if req.Body.ParentId != nil {
		pid, err := uuid.Parse(*req.Body.ParentId)
		if err != nil {
			return nil, domain.Invalid("parentId", "Unknown comment")
		}
		in.ParentID = &pid
	}
	c, err := h.svc.AddComment(ctx, id, in)
	if err != nil {
		return nil, err
	}
	return gen.AddComment201JSONResponse(patientsapi.ToComment(c)), nil
}

// UpdateComment implements gen.StrictServerInterface.
func (h *Records) UpdateComment(ctx context.Context, req gen.UpdateCommentRequestObject) (gen.UpdateCommentResponseObject, error) {
	id, err := parseID(req.Id)
	if err != nil {
		return nil, err
	}
	cid, err := parseID(req.CommentId)
	if err != nil {
		return nil, err
	}
	c, err := h.svc.ResolveComment(ctx, id, cid, req.Body.Resolved)
	if err != nil {
		return nil, err
	}
	return gen.UpdateComment200JSONResponse(patientsapi.ToComment(c)), nil
}

// AddVital implements gen.StrictServerInterface.
func (h *Records) AddVital(ctx context.Context, req gen.AddVitalRequestObject) (gen.AddVitalResponseObject, error) {
	id, err := parseID(req.Id)
	if err != nil {
		return nil, err
	}
	b := req.Body
	v, err := h.svc.AddVital(ctx, id, patients.Vital{Label: b.Label, Value: b.Value, Unit: b.Unit, Range: b.Range, State: string(b.State)})
	if err != nil {
		return nil, err
	}
	return gen.AddVital201JSONResponse{Label: v.Label, Value: v.Value, Unit: v.Unit, Range: v.Range, State: gen.VitalState(v.State)}, nil
}

// AddMedication implements gen.StrictServerInterface; since is a date (YYYY-MM-DD), today when empty.
func (h *Records) AddMedication(ctx context.Context, req gen.AddMedicationRequestObject) (gen.AddMedicationResponseObject, error) {
	id, err := parseID(req.Id)
	if err != nil {
		return nil, err
	}
	b := req.Body
	m, err := h.svc.AddMedication(ctx, id, patients.Medication{Name: b.Name, Dose: b.Dose, Frequency: b.Frequency, PrescribedBy: b.PrescribedBy}, b.Since)
	if err != nil {
		return nil, err
	}
	return gen.AddMedication201JSONResponse(patientsapi.ToMedication(m)), nil
}

// ListPatientFiles implements gen.StrictServerInterface.
func (h *Records) ListPatientFiles(ctx context.Context, req gen.ListPatientFilesRequestObject) (gen.ListPatientFilesResponseObject, error) {
	id, err := parseID(req.Id)
	if err != nil {
		return nil, err
	}
	files, err := h.svc.Files(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make(gen.ListPatientFiles200JSONResponse, len(files))
	for i, f := range files {
		out[i] = toFile(f)
	}
	return out, nil
}

// UploadPatientFile implements gen.StrictServerInterface: the "file" part of
// the multipart body, at most 20 MiB.
func (h *Records) UploadPatientFile(ctx context.Context, req gen.UploadPatientFileRequestObject) (gen.UploadPatientFileResponseObject, error) {
	id, err := parseID(req.Id)
	if err != nil {
		return nil, err
	}
	for {
		part, err := req.Body.NextPart()
		if errors.Is(err, io.EOF) {
			return nil, domain.Invalid("file", "Attach a file")
		}
		if err != nil {
			return nil, tooLarge(err)
		}
		if part.FormName() != "file" {
			continue
		}
		ct := part.Header.Get("Content-Type")
		if mt, _, err := mime.ParseMediaType(ct); err == nil {
			ct = mt
		}
		name := filepath.Base(strings.ReplaceAll(part.FileName(), `\`, "/"))
		if name == "." || name == "/" {
			name = ""
		}
		f, err := h.svc.Upload(ctx, id, name, ct, part)
		if err != nil {
			return nil, tooLarge(err)
		}
		return gen.UploadPatientFile201JSONResponse(toFile(f)), nil
	}
}

// tooLarge turns the body limit into a validation error on file.
func tooLarge(err error) error {
	var mbe *http.MaxBytesError
	if errors.As(err, &mbe) {
		return domain.Invalid("file", "Attach files of 20 MiB at most")
	}
	if errors.Is(err, domain.ErrValidation) || errors.Is(err, domain.ErrNotFound) || errors.Is(err, domain.ErrForbidden) {
		return err
	}
	return errors.Join(domain.ErrNotAllowed, err) // a malformed multipart body
}

// DownloadFile implements gen.StrictServerInterface; the read is audited.
func (h *Records) DownloadFile(ctx context.Context, req gen.DownloadFileRequestObject) (gen.DownloadFileResponseObject, error) {
	id, err := parseID(req.Id)
	if err != nil {
		return nil, err
	}
	f, rc, err := h.svc.Download(ctx, id)
	if err != nil {
		return nil, err
	}
	// FormatMediaType quotes or RFC 2231-encodes the name, so no header injection.
	cd := mime.FormatMediaType("attachment", map[string]string{"filename": f.Name})
	return gen.DownloadFile200ApplicationoctetStreamResponse{
		Body: rc, ContentLength: f.Size, Headers: gen.DownloadFile200ResponseHeaders{ContentDisposition: &cd},
	}, nil
}

// ShareRecord implements gen.StrictServerInterface.
func (h *Records) ShareRecord(ctx context.Context, req gen.ShareRecordRequestObject) (gen.ShareRecordResponseObject, error) {
	id, err := parseID(req.Id)
	if err != nil {
		return nil, err
	}
	b := req.Body
	r, err := h.svc.ShareRecord(ctx, id, patients.ShareInput{HospitalID: b.HospitalId, Purpose: b.Purpose, ExpiresAt: b.ExpiresAt})
	if err != nil {
		return nil, err
	}
	return gen.ShareRecord201JSONResponse(patientsapi.ToPatient(r)), nil
}

// RevokeShare implements gen.StrictServerInterface.
func (h *Records) RevokeShare(ctx context.Context, req gen.RevokeShareRequestObject) (gen.RevokeShareResponseObject, error) {
	id, err := parseID(req.Id)
	if err != nil {
		return nil, err
	}
	sid, err := parseID(req.ShareId)
	if err != nil {
		return nil, err
	}
	if err := h.svc.RevokeShare(ctx, id, sid); err != nil {
		return nil, err
	}
	return gen.RevokeShare204Response{}, nil
}

// HeartbeatPresence implements gen.StrictServerInterface.
func (h *Records) HeartbeatPresence(ctx context.Context, req gen.HeartbeatPresenceRequestObject) (gen.HeartbeatPresenceResponseObject, error) {
	id, err := parseID(req.Id)
	if err != nil {
		return nil, err
	}
	list, err := h.svc.Heartbeat(ctx, id, req.Body.Editing)
	if err != nil {
		return nil, err
	}
	out := make(gen.HeartbeatPresence200JSONResponse, len(list))
	for i, p := range list {
		out[i] = gen.RecordPresence{StaffId: p.StaffID.String(), Name: p.Name, Editing: p.Editing, Since: p.Since}
	}
	return out, nil
}

func toFile(f patients.File) gen.PatientFile {
	return gen.PatientFile{Id: f.ID.String(), Name: f.Name, Mime: f.Mime, Size: int(f.Size), UploadedAt: f.UploadedAt}
}

func versionLabel(v patients.Version) string { return "v" + strconv.Itoa(v.Number) }
