package me

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/privacynotice"
)

// The two self-service routes of the privacy notice (docs/modules/privacy-notice/api.md endpoints 9 and 10). They have
// no permission key: each one reads or writes the rows of the employee of the token account only (S01, S05). The logic
// lives in platform/privacynotice; the handler only calls it (A02, A08).

const codeVersionNotCurrent = "VERSION_NOT_CURRENT"

// getPrivacyNotice answers the status and the current version of the employee of the token account. An account with
// no employee gets 200 with `applicable` false, so the shell banner can always call it (api.md endpoint 9).
func (h *handler) getPrivacyNotice(w http.ResponseWriter, r *http.Request) error {
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	employee, found, err := h.notice.EmployeeOfAccount(r.Context(), h.svc.pool, user.ID)
	if err != nil {
		return err
	}
	if !found {
		httpx.WriteSuccess(w, http.StatusOK, contract.ResponseMePrivacyNotice{Applicable: false, Compliant: true})
		return nil
	}
	page, err := h.notice.Page(r.Context(), h.svc.pool, employee.ID, h.businessDate())
	if err != nil {
		return err
	}
	out := contract.ResponseMePrivacyNotice{Applicable: true, Required: page.Status.Required, Compliant: page.Status.Compliant}
	if end := page.Status.GraceEndsOn; end != nil {
		out.GraceEndsOn = &openapi_types.Date{Time: *end}
	}
	if page.Status.RequiredVersionID != "" {
		id := page.Status.RequiredVersionID
		out.RequiredVersionId = &id
	}
	if c := page.Current; c != nil {
		out.Version = &contract.PrivacyNoticeCurrentVersion{
			Body: c.Body, ContentHash: c.ContentHash, Id: c.VersionID, PublishedAt: jsontime.Time(c.PublishedAt),
			Title: c.Title, VersionNo: c.VersionNo,
		}
	}
	if page.AcknowledgedAt != nil {
		at := jsontime.Time(*page.AcknowledgedAt)
		out.AcknowledgedAt = &at
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

// acknowledgePrivacyNotice records the acknowledgement of the token account's employee (api.md endpoint 10). The act-as
// guard ran before this handler. The body has no employee id (BR12).
func (h *handler) acknowledgePrivacyNotice(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestMePrivacyNoticeAcknowledgement
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	employee, found, err := h.notice.EmployeeOfAccount(ctx, h.svc.pool, user.ID)
	if err != nil {
		return err
	}
	if !found {
		return httpx.NotFound("Akun ini tidak memiliki data karyawan", "")
	}

	var ack privacynotice.Ack
	var created bool
	err = db.InTx(ctx, h.svc.pool, func(tx pgx.Tx) error {
		var err error
		ack, created, err = h.notice.Acknowledge(ctx, tx, employee.ID, user.ID, body.VersionId, body.ContentHash, h.businessDate())
		if err != nil || !created {
			return err
		}
		// BR19: the employee number and the version number only, never the text.
		return h.svc.activity.LogTx(ctx, tx, activity.Create,
			fmt.Sprintf("Privacy notice acknowledged: employee %s, version %d", employee.Number, ack.VersionNo))
	})
	var notCurrent *privacynotice.NotCurrentError
	if errors.As(err, &notCurrent) {
		return versionNotCurrent(notCurrent)
	}
	if err != nil {
		return err
	}

	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	httpx.WriteSuccess(w, status, contract.ResponseMePrivacyNoticeAcknowledgement{
		AcknowledgedAt: jsontime.Time(ack.AcknowledgedAt), ContentHash: ack.ContentHash, Id: ack.ID, VersionId: ack.VersionID,
	})
	return nil
}

// versionNotCurrent is the 409 of BR13. The details name the current version, so the screen can reload it.
func versionNotCurrent(e *privacynotice.NotCurrentError) *httpx.AppError {
	var details any
	if c := e.Current; c != nil {
		details = map[string]any{"current_version_id": c.VersionID, "current_version_no": c.VersionNo}
	}
	return httpx.Conflict("Versi pemberitahuan privasi sudah berganti. Muat ulang halaman.", codeVersionNotCurrent, details)
}
