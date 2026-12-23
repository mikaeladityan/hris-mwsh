package me

import (
	"net/http"
	"strconv"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/announcementread"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
)

const (
	// acknowledgeRateMax and acknowledgeRateWindow limit the acknowledge route per account (S15). An employee
	// acknowledges a few announcements a day, so 30 a minute leaves a wide margin.
	acknowledgeRateMax    = 30
	acknowledgeRateWindow = time.Minute
	// maxAcknowledgeBody bounds the body: a GUID and a 64-character hash (S06).
	maxAcknowledgeBody = 4 << 10
)

// acknowledgeLimiter returns the limiter of the acknowledge route: per account, off only under Env test (L190).
func acknowledgeLimiter(d deps.Deps) middleware.RateLimitOptions {
	return middleware.RateLimitOptions{
		Redis: d.Redis, Tokens: d.Tokens, Namespace: "me-announcement-acknowledge",
		MaxRequests: acknowledgeRateMax, Window: acknowledgeRateWindow, BlockDuration: acknowledgeRateWindow,
		Enabled: d.Config.Env != "test", EnableBlocking: false, EnableLogging: d.Config.IsProduction(),
	}
}

func announcementTime(t time.Time) contract.AnnouncementDateTime { return jsontime.Time(t) }

func announcementTimePtr(t *time.Time) *contract.AnnouncementDateTime {
	if t == nil {
		return nil
	}
	v := announcementTime(*t)
	return &v
}

func announcementDatePtr(t *time.Time) *contract.AnnouncementDate {
	if t == nil {
		return nil
	}
	return &openapi_types.Date{Time: *t}
}

func toOwnItem(i announcementread.Item) contract.ResponseOwnAnnouncementItem {
	return contract.ResponseOwnAnnouncementItem{
		AckRequired: i.AckRequired, AcknowledgedAt: announcementTimePtr(i.AcknowledgedAt), DueDate: announcementDatePtr(i.DueDate),
		Id: i.AnnouncementID, Overdue: i.Overdue, Pending: i.Pending, PublishedAt: announcementTime(i.PublishedAt),
		Status: contract.ResponseOwnAnnouncementItemStatus(i.Status), Title: i.Title,
		VersionId: i.VersionID, VersionNumber: i.VersionNumber,
	}
}

// listAnnouncements answers the own announcements as a keyset page. The employee is the one of the token account (BR17).
func (h *handler) listAnnouncements(w http.ResponseWriter, r *http.Request) error {
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	take, _ := strconv.Atoi(q.Get("take")) // the validator checked the type; a missing value is 0, the default
	page, err := h.announcements.List(r.Context(), user.ID, announcementread.ListInput{
		Cursor: q.Get("cursor"), Take: take, Filter: q.Get("filter"),
	})
	if err != nil {
		return err
	}
	out := contract.ResponseOwnAnnouncementList{Items: make([]contract.ResponseOwnAnnouncementItem, len(page.Items)), NextCursor: page.NextCursor}
	for i, item := range page.Items {
		out.Items[i] = toOwnItem(item)
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

// getAnnouncement answers one own announcement with its visible version and the own acknowledgement.
func (h *handler) getAnnouncement(w http.ResponseWriter, r *http.Request) error {
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	d, err := h.announcements.Get(r.Context(), user.ID, r.PathValue("id"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, contract.ResponseOwnAnnouncement{
		AckRequired: d.AckRequired, AcknowledgedAt: announcementTimePtr(d.AcknowledgedAt), Body: d.Body,
		ContentHash: d.ContentHash, DisplayEndsAt: announcementTime(d.DisplayEndsAt), DueDate: announcementDatePtr(d.DueDate),
		Id: d.AnnouncementID, Overdue: d.Overdue, Pending: d.Pending, PublishedAt: announcementTime(d.PublishedAt),
		Status: contract.ResponseOwnAnnouncementStatus(d.Status), Title: d.Title,
		VersionId: d.VersionID, VersionNumber: d.VersionNumber,
	})
	return nil
}

// acknowledgeAnnouncement records the acknowledgement of the exact version. 201 for the first request, 200 for a repeat.
// The body holds `version_id` and `content_hash` only: the validator refuses any other key (AC30).
func (h *handler) acknowledgeAnnouncement(w http.ResponseWriter, r *http.Request) error {
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	var in contract.RequestAnnouncementAcknowledge
	if err := decodeBody(r, &in); err != nil {
		return err
	}
	ack, err := h.announcements.Acknowledge(r.Context(), user.ID, r.PathValue("id"), announcementread.AckInput{
		VersionID: in.VersionId, ContentHash: in.ContentHash,
	})
	if err != nil {
		return err
	}
	status := http.StatusOK
	if ack.Created {
		status = http.StatusCreated
	}
	httpx.WriteSuccess(w, status, contract.ResponseAnnouncementAcknowledgement{
		AcknowledgedAt: announcementTime(ack.AcknowledgedAt), AnnouncementId: ack.AnnouncementID,
		ContentHash: ack.ContentHash, Id: ack.ID, VersionId: ack.VersionID,
	})
	return nil
}
