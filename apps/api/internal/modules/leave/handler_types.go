package leave

import (
	"context"
	"encoding/json"
	"io"
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// The leave type routes (BR11, BR12). Each handler reads the validated input, calls one service function, and writes the
// envelope. The permission is `master-data:manage` on the route. A write also needs the access to all companies: the
// service checks it, so a manager of one company gets 403 (data rule 9). The type service writes the activity line.

func toLeaveType(v TypeView) contract.LeaveType {
	return contract.LeaveType{
		Active: v.Active, AllowsHalfDay: v.AllowsHalfDay, Code: v.Code, CountBasis: contract.LeaveCountBasis(v.CountBasis),
		Deducts: contract.LeaveDeducts(v.Deducts), DocumentRule: contract.LeaveDocumentRule(v.DocumentRule),
		EligibleGender: eligibleGender(v.EligibleGender), ExcusesAttendance: v.ExcusesAttendance, Id: v.ID, Name: v.Name,
		Paid: v.Paid, SortOrder: v.SortOrder,
	}
}

func toResponseLeaveType(v TypeView) contract.ResponseLeaveType {
	return contract.ResponseLeaveType{
		Active: v.Active, AllowsHalfDay: v.AllowsHalfDay, Code: v.Code, CountBasis: contract.LeaveCountBasis(v.CountBasis),
		CurrentLimits: contract.LeaveTypeLimits{
			AttachmentFromDay: v.Limits.AttachmentFromDay, BackdateLimitWorkDays: v.Limits.BackdateMaxWorkDays,
			MaxDaysPerRequest: v.Limits.MaxDaysPerRequest,
		},
		Deducts: contract.LeaveDeducts(v.Deducts), DocumentRule: contract.LeaveDocumentRule(v.DocumentRule),
		EligibleGender: eligibleGender(v.EligibleGender), ExcusesAttendance: v.ExcusesAttendance, Id: v.ID, Name: v.Name,
		Paid: v.Paid, SortOrder: v.SortOrder,
	}
}

// eligibleGender is null for every gender.
func eligibleGender(v string) *contract.LeaveEligibleGender {
	if v == "" {
		return nil
	}
	g := contract.LeaveEligibleGender(v)
	return &g
}

func genderValue(p *contract.LeaveEligibleGender) string {
	if p == nil {
		return ""
	}
	return string(*p)
}

// writeTypeResult answers with the type and the status the caller chose. createType chooses 201 for a new type and 200 for
// a replayed key; the other writes choose 200 (S11, G09).
func writeTypeResult(w http.ResponseWriter, status int, res TypeResult) {
	httpx.WriteSuccess(w, status, toResponseLeaveType(res.Type))
}

func (h handler) listTypes(w http.ResponseWriter, r *http.Request) error {
	var active *bool
	if raw := r.URL.Query().Get("active"); raw != "" {
		v := raw == "true"
		active = &v
	}
	page, take := pageDefaults(intQuery(r, "page"), intQuery(r, "take"))
	if err := httpx.CheckListWindow(page, take); err != nil {
		return err
	}
	out, err := h.types.List(r.Context(), ListTypesInput{Page: page, Take: take, Active: active})
	if err != nil {
		return err
	}
	echo := contract.QueryEcho{"page": page, "take": take}
	if active != nil {
		echo["active"] = *active
	}
	list := contract.ResponseLeaveTypeList{Items: make([]contract.LeaveType, 0, len(out.Items)), Page: page, Take: take, Total: out.Total, Query: echo}
	for _, v := range out.Items {
		list.Items = append(list.Items, toLeaveType(v))
	}
	httpx.WriteSuccess(w, http.StatusOK, list)
	return nil
}

func (h handler) getType(w http.ResponseWriter, r *http.Request) error {
	v, err := h.types.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, toResponseLeaveType(v))
	return nil
}

func (h handler) createType(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestLeaveTypeCreate
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	res, err := h.types.Create(r.Context(), CreateTypeInput{
		IdempotencyKey: body.IdempotencyKey, Code: body.Code, Name: body.Name, SortOrder: body.SortOrder,
		Deducts: string(body.Deducts), Paid: body.Paid, DocumentRule: string(body.DocumentRule), CountBasis: string(body.CountBasis),
		AllowsHalfDay: body.AllowsHalfDay, ExcusesAttendance: body.ExcusesAttendance, EligibleGender: genderValue(body.EligibleGender),
	})
	if err != nil {
		return err
	}
	status := http.StatusCreated
	if res.Replayed {
		status = http.StatusOK
	}
	writeTypeResult(w, status, res)
	return nil
}

// updateType reads the body twice: the generated struct cannot tell a missing `eligible_gender` (keep) from a null one
// (clear), so the key presence comes from the raw object.
func (h handler) updateType(w http.ResponseWriter, r *http.Request) error {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return httpx.HTTPException(http.StatusBadRequest, "Malformed JSON in request body")
	}
	var body contract.RequestLeaveTypeUpdate
	var keys map[string]json.RawMessage
	if json.Unmarshal(raw, &body) != nil || json.Unmarshal(raw, &keys) != nil {
		return httpx.HTTPException(http.StatusBadRequest, "Malformed JSON in request body")
	}
	_, setGender := keys["eligible_gender"]
	in := UpdateTypeInput{
		IdempotencyKey: body.IdempotencyKey, Name: body.Name, SortOrder: body.SortOrder, Paid: body.Paid,
		AllowsHalfDay: body.AllowsHalfDay, ExcusesAttendance: body.ExcusesAttendance, SetGender: setGender,
		EligibleGender: genderValue(body.EligibleGender),
	}
	if body.Deducts != nil {
		v := string(*body.Deducts)
		in.Deducts = &v
	}
	if body.DocumentRule != nil {
		v := string(*body.DocumentRule)
		in.DocumentRule = &v
	}
	if body.CountBasis != nil {
		v := string(*body.CountBasis)
		in.CountBasis = &v
	}
	res, err := h.types.Update(r.Context(), r.PathValue("id"), in)
	if err != nil {
		return err
	}
	writeTypeResult(w, http.StatusOK, res)
	return nil
}

func (h handler) activateType(w http.ResponseWriter, r *http.Request) error {
	return h.toggleType(w, r, h.types.Activate)
}

func (h handler) deactivateType(w http.ResponseWriter, r *http.Request) error {
	return h.toggleType(w, r, h.types.Deactivate)
}

func (h handler) toggleType(w http.ResponseWriter, r *http.Request, change func(ctx context.Context, id, key string) (TypeResult, error)) error {
	var body contract.RequestLeaveTypeToggle
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	res, err := change(r.Context(), r.PathValue("id"), body.IdempotencyKey)
	if err != nil {
		return err
	}
	writeTypeResult(w, http.StatusOK, res)
	return nil
}
