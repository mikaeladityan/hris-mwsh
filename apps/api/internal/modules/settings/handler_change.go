package settings

import (
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

func (h handler) listChanges(w http.ResponseWriter, r *http.Request) error {
	values := r.URL.Query()
	page, take, err := pageParams(values, parameterTake)
	if err != nil {
		return err
	}
	q := changeListQuery{Page: page, Take: take, Echo: contract.QueryEcho{"page": page, "take": take}}
	q.StatusGroup = echoed(values, q.Echo, "status")
	if v := optional(values, "assigned_to_me"); v != nil {
		q.AssignedToMe = *v == "true"
		q.Echo["assigned_to_me"] = q.AssignedToMe
	}
	if v := optional(values, "made_by_me"); v != nil {
		q.MadeByMe = *v == "true"
		q.Echo["made_by_me"] = q.MadeByMe
	}
	out, err := h.svc.ListChanges(r.Context(), q)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) getChange(w http.ResponseWriter, r *http.Request) error {
	out, err := h.svc.GetChange(r.Context(), r.PathValue("changeId"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) approveChange(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestSettingsChangeApprove
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	out, err := h.svc.Approve(r.Context(), r.PathValue("changeId"), decideInput{
		Password: body.Password, Note: body.Note, IdempotencyKey: body.IdempotencyKey,
	})
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) rejectChange(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestSettingsChangeReject
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	out, err := h.svc.Reject(r.Context(), r.PathValue("changeId"), decideInput{Note: body.Note, IdempotencyKey: body.IdempotencyKey})
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) listWorkflows(w http.ResponseWriter, r *http.Request) error {
	values := r.URL.Query()
	page, take, err := pageParams(values, parameterTake)
	if err != nil {
		return err
	}
	q := workflowListQuery{Page: page, Take: take, Echo: contract.QueryEcho{"page": page, "take": take}}
	q.Search = echoed(values, q.Echo, "search")
	out, err := h.svc.ListWorkflows(r.Context(), q)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) getWorkflow(w http.ResponseWriter, r *http.Request) error {
	out, err := h.svc.GetWorkflow(r.Context(), r.PathValue("key"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) listWorkflowVersions(w http.ResponseWriter, r *http.Request) error {
	values := r.URL.Query()
	page, take, err := pageParams(values, parameterTake)
	if err != nil {
		return err
	}
	q := workflowVersionQuery{Page: page, Take: take, Echo: contract.QueryEcho{"page": page, "take": take}}
	q.CompanyID = echoed(values, q.Echo, "company_id")
	out, err := h.svc.ListWorkflowVersions(r.Context(), r.PathValue("key"), q)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) getWorkflowVersion(w http.ResponseWriter, r *http.Request) error {
	out, err := h.svc.GetWorkflowVersion(r.Context(), r.PathValue("key"), r.PathValue("versionId"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) createWorkflowVersion(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestSettingsWorkflowVersion
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	steps := make([]workflowStepPayload, len(body.Steps))
	for i, st := range body.Steps {
		// Amendment A3 transition: the spec allows a null key and an ATASAN kind, but T25 owns that behavior.
		// A null key becomes "" here, and the service refuses it as an unknown key (fail closed).
		approver := ""
		if st.ApproverPermission != nil {
			approver = *st.ApproverPermission
		}
		steps[i] = workflowStepPayload{
			ApproverPermission: approver, EscalationPermission: st.EscalationPermission,
			Condition: st.Condition, TimeLimitHours: st.TimeLimitHours,
		}
	}
	out, err := h.svc.CreateWorkflowVersion(r.Context(), r.PathValue("key"), workflowInput{
		CompanyID: body.CompanyId, From: body.EffectiveFrom.String(), Reason: body.Reason, Steps: steps, IdempotencyKey: body.IdempotencyKey,
	})
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusAccepted, out)
	return nil
}
