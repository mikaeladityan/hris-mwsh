package organization

import (
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

func (h handler) listContracts(w http.ResponseWriter, r *http.Request) error {
	items, err := h.svc.ListContracts(r.Context(), r.PathValue("id"), nil)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, contract.ResponseContractList{Items: items})
	return nil
}

func (h handler) createContract(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestContractCreate
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	in := ContractInput{
		IdempotencyKey: body.IdempotencyKey, ContractTypeID: body.ContractTypeId,
		ContractNumber: body.ContractNumber, StartDate: body.StartDate.Time,
	}
	if body.LastDay != nil {
		in.LastDay = &body.LastDay.Time
	}
	out, err := h.svc.AddContract(r.Context(), r.PathValue("id"), in)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusCreated, out)
	return nil
}

func (h handler) cancelContract(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestContractCancel
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	out, err := h.svc.CancelContract(r.Context(), r.PathValue("id"), body.Reason)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}
