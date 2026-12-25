package overtime

import (
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// The HR routes: realizations and holiday work (plan T61). The company access list cuts every row (BR15).

func (h handler) listRealizations(w http.ResponseWriter, r *http.Request) error {
	_, actor, err := h.caller(r)
	if err != nil {
		return err
	}
	page, take := pageOf(r)
	result, err := h.svc.ListRealizationRows(r.Context(), actor, r.URL.Query().Get("tab"), page, take)
	if err != nil {
		return err
	}
	items := make([]contract.OvertimeRealizationRow, 0, len(result.Items))
	for _, row := range result.Items {
		items = append(items, wireRealizationRow(row, result.Verified, result.Zones))
	}
	httpx.WriteSuccess(w, http.StatusOK, contract.ResponseOvertimeRealizationList{
		Items: items, Page: page, Take: take, Total: result.Total, Query: echoQuery(r, page, take, "tab"),
	})
	return nil
}

func (h handler) getRealization(w http.ResponseWriter, r *http.Request) error {
	_, actor, err := h.caller(r)
	if err != nil {
		return err
	}
	return h.writeRealization(w, r, actor, r.PathValue("id"), http.StatusOK, 0)
}

// writeRealization answers with the realization. A positive upToRevision cuts the history at that revision, so the answer to
// a command is the revision that the command made (S11, AC26). 0 answers with the current value.
func (h handler) writeRealization(w http.ResponseWriter, r *http.Request, actor Actor, id string, status int, upToRevision int32) error {
	view, err := h.svc.ReadRealization(r.Context(), actor, id)
	if err != nil {
		return err
	}
	if upToRevision > 0 {
		view = view.upTo(upToRevision)
	}
	out, err := wireRealization(view)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, status, out)
	return nil
}

// verifyRealization answers 201 for a new revision and 200 for a replay of the key (S11).
func (h handler) verifyRealization(w http.ResponseWriter, r *http.Request) error {
	_, actor, err := h.caller(r)
	if err != nil {
		return err
	}
	var body contract.RequestOvertimeVerification
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	result, err := h.svc.VerifyRealization(r.Context(), actor, VerifyInput{
		RealizationID: r.PathValue("id"), VerifiedMinutes: int32(body.VerifiedMinutes), Reason: ptrString(body.Reason), //nolint:gosec // the spec bounds it
		ExpectedRevision: int32(body.ExpectedRevision), Key: commandKey(body.IdempotencyKey), //nolint:gosec // the spec bounds it
	})
	if err != nil {
		return err
	}
	status := http.StatusCreated
	if result.Replay {
		status = http.StatusOK
	}
	return h.writeRealization(w, r, actor, result.Realization.ID, status, result.Verification.RevisionNo)
}

func (h handler) listHolidayWork(w http.ResponseWriter, r *http.Request) error {
	_, actor, err := h.caller(r)
	if err != nil {
		return err
	}
	page, take := pageOf(r)
	result, err := h.svc.ListHolidayWorkRows(r.Context(), actor, r.URL.Query().Get("tab"), page, take)
	if err != nil {
		return err
	}
	items := make([]contract.OvertimeHolidayWorkRow, 0, len(result.Items))
	for _, row := range result.Items {
		items = append(items, wireHolidayRow(row, result.Ready[row.ID]))
	}
	httpx.WriteSuccess(w, http.StatusOK, contract.ResponseOvertimeHolidayWorkList{
		Items: items, Page: page, Take: take, Total: result.Total, Query: echoQuery(r, page, take, "tab"),
	})
	return nil
}

// decideHolidayWork answers 200 for a decision and for a replay of the key. STALE_PROPOSAL and REALIZATION_PENDING are
// 409 answers of the service.
func (h handler) decideHolidayWork(w http.ResponseWriter, r *http.Request) error {
	_, actor, err := h.caller(r)
	if err != nil {
		return err
	}
	var body contract.RequestOvertimeHolidayDecision
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	result, err := h.svc.DecideHolidayWork(r.Context(), actor, HolidayDecisionInput{
		RecordID: r.PathValue("id"), Decision: string(body.Decision), Note: ptrString(body.Note),
		ExpectedProposalRevision: int32(body.ExpectedProposalRevision), Key: commandKey(body.IdempotencyKey), //nolint:gosec // the spec bounds it
	})
	if err != nil {
		return err
	}
	view, err := h.svc.ReadHolidayWork(r.Context(), actor, result.Record.ID)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, wireHolidayView(view))
	return nil
}
