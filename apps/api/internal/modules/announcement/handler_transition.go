package announcement

import (
	"net/http"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// versionAnswer reads the version that a transition acted on and writes it with 200 (api.md #8 to #12).
func (h handler) versionAnswer(w http.ResponseWriter, r *http.Request, ref DraftRef) error {
	out, err := h.svc.GetVersion(r.Context(), ref.AnnouncementID, ref.Number)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, versionOut(out))
	return nil
}

// publish is POST /announcements/{id}/versions/{number}/publish (#8).
func (h handler) publish(w http.ResponseWriter, r *http.Request) error {
	var in contract.RequestAnnouncementPublish
	if err := decodeBody(r, &in); err != nil {
		return err
	}
	ref, err := h.svc.Publish(r.Context(), r.PathValue("id"), versionNumber(r), in.IdempotencyKey)
	if err != nil {
		return err
	}
	return h.versionAnswer(w, r, ref)
}

// schedule is POST /announcements/{id}/versions/{number}/schedule (#9).
func (h handler) schedule(w http.ResponseWriter, r *http.Request) error {
	var in contract.RequestAnnouncementSchedule
	if err := decodeBody(r, &in); err != nil {
		return err
	}
	ref, err := h.svc.Schedule(r.Context(), r.PathValue("id"), versionNumber(r), in.IdempotencyKey, time.Time(in.PublishAt))
	if err != nil {
		return err
	}
	return h.versionAnswer(w, r, ref)
}

// cancelSchedule is POST /announcements/{id}/versions/{number}/cancel-schedule (#10). It has no body and no key.
func (h handler) cancelSchedule(w http.ResponseWriter, r *http.Request) error {
	ref, err := h.svc.CancelSchedule(r.Context(), r.PathValue("id"), versionNumber(r))
	if err != nil {
		return err
	}
	return h.versionAnswer(w, r, ref)
}

// expire is POST /announcements/{id}/versions/{number}/expire (#11).
func (h handler) expire(w http.ResponseWriter, r *http.Request) error {
	var in contract.RequestAnnouncementExpire
	if err := decodeBody(r, &in); err != nil {
		return err
	}
	ref, err := h.svc.Expire(r.Context(), r.PathValue("id"), versionNumber(r), in.IdempotencyKey)
	if err != nil {
		return err
	}
	return h.versionAnswer(w, r, ref)
}

// archive is POST /announcements/{id}/versions/{number}/archive (#12).
func (h handler) archive(w http.ResponseWriter, r *http.Request) error {
	var in contract.RequestAnnouncementArchive
	if err := decodeBody(r, &in); err != nil {
		return err
	}
	ref, err := h.svc.Archive(r.Context(), r.PathValue("id"), versionNumber(r), in.IdempotencyKey)
	if err != nil {
		return err
	}
	return h.versionAnswer(w, r, ref)
}
