package privacynotice

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
)

// handler decodes the request, calls the service, and writes the envelope. The service writes the activity log
// entry of a mutation in its transaction (S02). A handler runs after authenticate, requireActive, the permission
// check, and the request validator, so its input already has the shape of the contract.
type handler struct{ svc *Service }

// decodeBody reads the JSON body. The validator already checked it, so a failure here is a 400.
func decodeBody(r *http.Request, dst any) error {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		return httpx.HTTPException(http.StatusBadRequest, "Malformed JSON in request body")
	}
	return nil
}

func (h handler) listVersions(w http.ResponseWriter, r *http.Request) error {
	values := r.URL.Query()
	page, take := 1, defaultTake
	if n, err := strconv.Atoi(values.Get("page")); err == nil {
		page = n
	}
	if n, err := strconv.Atoi(values.Get("take")); err == nil {
		take = n
	}
	if err := httpx.CheckListWindow(page, take); err != nil {
		return err
	}
	in := ListVersionsInput{Page: page, Take: take}
	echo := contract.QueryEcho{"page": page, "take": take}
	if values.Has("scope") {
		scope := values.Get("scope")
		in.WaitingMe = scope == string(contract.PrivacyNoticeScopeWaitingMe)
		echo["scope"] = scope
	}
	if values.Has("search") {
		in.Search = values.Get("search")
		echo["search"] = in.Search
	}
	if values.Has("status") {
		status := values.Get("status")
		in.Status = &status
		echo["status"] = status
	}
	if values.Has("company_id") {
		id := values.Get("company_id")
		in.CompanyID = &id
		echo["company_id"] = id
	}
	list, err := h.svc.ListVersions(r.Context(), in)
	if err != nil {
		return err
	}
	items := make([]contract.ResponsePrivacyNoticeVersionListItem, 0, len(list.Items))
	for _, v := range list.Items {
		items = append(items, contract.ResponsePrivacyNoticeVersionListItem{
			AckCount: v.AckCount, AudienceCount: v.AudienceCount, Companies: namedRefs(v.Companies), CurrentStep: v.CurrentStep,
			Id: v.ID, Material: v.Material, PublishedAt: optTime(v.PublishedAt), Status: contract.PrivacyNoticeStatus(v.Status),
			Title: v.Title, VersionNo: v.VersionNo,
		})
	}
	httpx.WriteSuccess(w, http.StatusOK, contract.ResponsePrivacyNoticeVersionList{
		Items: items, Page: list.Page, Take: list.Take, Total: list.Total, Query: echo,
		Counts: contract.PrivacyNoticeCounts{WaitingMe: list.WaitingMe},
	})
	return nil
}

func (h handler) createVersion(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestPrivacyNoticeVersionCreate
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	created, err := h.svc.CreateVersion(r.Context(), CreateVersionInput{
		Title: body.Title, Body: body.Body, CompanyIDs: body.CompanyIds,
		EmployeeTypeIDs: body.EmployeeTypeIds, CategoryIDs: body.CategoryIds,
	})
	if err != nil {
		return err
	}
	return h.writeDetail(w, r, http.StatusCreated, created.ID)
}

func (h handler) getVersion(w http.ResponseWriter, r *http.Request) error {
	return h.writeDetail(w, r, http.StatusOK, r.PathValue("id"))
}

func (h handler) updateVersion(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestPrivacyNoticeVersionUpdate
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	in := UpdateVersionInput{Title: body.Title, Body: body.Body}
	if body.CompanyIds != nil {
		in.CompanyIDs = *body.CompanyIds
		if in.CompanyIDs == nil {
			in.CompanyIDs = []string{}
		}
	}
	if body.EmployeeTypeIds != nil {
		in.EmployeeTypeIDs = *body.EmployeeTypeIds
		if in.EmployeeTypeIDs == nil {
			in.EmployeeTypeIDs = []string{}
		}
	}
	if body.CategoryIds != nil {
		in.CategoryIDs = *body.CategoryIds
		if in.CategoryIDs == nil {
			in.CategoryIDs = []string{}
		}
	}
	updated, err := h.svc.UpdateVersion(r.Context(), r.PathValue("id"), in)
	if err != nil {
		return err
	}
	return h.writeDetail(w, r, http.StatusOK, updated.ID)
}

func (h handler) deleteVersion(w http.ResponseWriter, r *http.Request) error {
	if err := h.svc.DeleteVersion(r.Context(), r.PathValue("id")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h handler) submitVersion(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestPrivacyNoticeSubmit
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	submitted, err := h.svc.SubmitVersion(r.Context(), r.PathValue("id"), SubmitInput{IdempotencyKey: body.IdempotencyKey})
	if err != nil {
		return err
	}
	return h.writeDetail(w, r, http.StatusOK, submitted.ID)
}

// writeDetail reads the detail of the version and writes it. Create, patch, submit, and the two decisions answer with
// the full detail.
func (h handler) writeDetail(w http.ResponseWriter, r *http.Request, status int, id string) error {
	d, err := h.svc.GetDetail(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, status, versionResponse(d))
	return nil
}

func versionResponse(d Detail) contract.ResponsePrivacyNoticeVersion {
	out := contract.ResponsePrivacyNoticeVersion{
		AckCount: d.AckCount, AudienceCount: d.AudienceCount, Body: d.Body, CanDecide: d.CanDecide,
		Categories: namedRefs(d.Categories), Companies: namedRefs(d.Companies), ContentHash: d.ContentHash,
		CurrentStep: d.CurrentStep, EmployeeTypes: namedRefs(d.EmployeeTypes), Id: d.ID, Material: d.Material,
		PublishedAt: optTime(d.PublishedAt), Status: contract.PrivacyNoticeStatus(d.Status), SubmittedAt: optTime(d.SubmittedAt),
		Title: d.Title, VersionNo: d.VersionNo,
		Steps:   make([]contract.ResponsePrivacyNoticeStep, 0, len(d.Steps)),
		History: make([]contract.ResponsePrivacyNoticeHistory, 0, len(d.History)),
	}
	if d.Author != nil {
		out.Author = &contract.PrivacyNoticeNamedRef{Id: d.Author.ID, Name: d.Author.Name}
	}
	for _, s := range d.Steps {
		step := contract.ResponsePrivacyNoticeStep{
			ApproverPermission: s.ApproverPermission, DecidedAt: optTime(s.DecidedAt), DueAt: optTime(s.DueAt), Round: s.Round,
			Status: contract.PrivacyNoticeStepStatus(s.Status), StepOrder: s.StepOrder,
		}
		if s.DecidedBy != nil {
			step.DecidedBy = &contract.PrivacyNoticeNamedRef{Id: s.DecidedBy.ID, Name: s.DecidedBy.Name}
		}
		out.Steps = append(out.Steps, step)
	}
	for _, h := range d.History {
		entry := contract.ResponsePrivacyNoticeHistory{
			DecidedAt: jsontime.Time(h.DecidedAt), Decision: contract.PrivacyNoticeDecisionKind(h.Decision), Reason: h.Reason,
			Round: h.Round, StepOrder: h.StepOrder,
		}
		if h.Actor != nil {
			entry.Actor = &contract.PrivacyNoticeNamedRef{Id: h.Actor.ID, Name: h.Actor.Name}
		}
		out.History = append(out.History, entry)
	}
	if f := d.ApprovalFlow; f != nil {
		flow := contract.PrivacyNoticeApprovalFlow{
			Steps:    make([]contract.PrivacyNoticeApprovalStep, 0, len(f.Steps)),
			Warnings: make([]contract.PrivacyNoticeApprovalWarning, 0, len(f.Warnings)),
		}
		for _, s := range f.Steps {
			step := contract.PrivacyNoticeApprovalStep{ApproverPermission: s.ApproverPermission, StepOrder: s.Order}
			if s.EscalationPermission != "" {
				key := s.EscalationPermission
				step.EscalationPermission = &key
			}
			if s.TimeLimitHours > 0 {
				hours := s.TimeLimitHours
				step.TimeLimitHours = &hours
			}
			flow.Steps = append(flow.Steps, step)
		}
		for _, w := range f.Warnings {
			flow.Warnings = append(flow.Warnings, contract.PrivacyNoticeApprovalWarning{
				Code: contract.PrivacyNoticeApprovalWarningCode(w.Code), StepOrder: w.StepOrder,
			})
		}
		out.ApprovalFlow = &flow
	}
	if a := d.Ack; a != nil {
		out.Ack = &contract.PrivacyNoticeAckSummary{
			AckCount: a.AckCount, AudienceCount: a.AudienceCount, NotAcknowledgedCount: a.NotAcknowledged,
		}
	}
	return out
}

func namedRefs(refs []Ref) []contract.PrivacyNoticeNamedRef {
	out := make([]contract.PrivacyNoticeNamedRef, 0, len(refs))
	for _, r := range refs {
		out = append(out, contract.PrivacyNoticeNamedRef{Id: r.ID, Name: r.Name})
	}
	return out
}

func optTime(t *time.Time) *jsontime.Time {
	if t == nil {
		return nil
	}
	out := jsontime.Time(*t)
	return &out
}
