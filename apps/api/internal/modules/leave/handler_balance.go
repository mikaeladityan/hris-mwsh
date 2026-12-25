package leave

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// handler holds the services of the routes. Each method is thin: it reads the validated input, calls one service
// function, and writes the envelope. The permission and the scope are checked before and inside the service.
type handler struct {
	balances *Balances
	types    *TypeAdmin
	importer *AdjustImporter
	runner   *AdjustImportRunner
}

// requestUser is the request user that Authenticate put in the context.
func requestUser(r *http.Request) (auth.User, error) {
	user, ok := auth.UserFrom(r.Context())
	if !ok {
		return auth.User{}, httpx.Unauthorized("", "")
	}
	return user, nil
}

// intQuery reads an integer query value that the validator already checked. A missing value is 0 (the default).
func intQuery(r *http.Request, key string) int {
	n, err := strconv.Atoi(r.URL.Query().Get(key))
	if err != nil {
		return 0
	}
	return n
}

func decodeBody(r *http.Request, dst any) error {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		return httpx.HTTPException(http.StatusBadRequest, "Malformed JSON in request body")
	}
	return nil
}

// The own routes read the employee from the token and never from the request (AC24).

func (h handler) myBalances(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r)
	if err != nil {
		return err
	}
	out, err := h.balances.MyBalances(r.Context(), user)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) myLedger(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r)
	if err != nil {
		return err
	}
	out, err := h.balances.MyLedger(r.Context(), user, r.URL.Query().Get("cursor"), intQuery(r, "limit"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) listBalances(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	out, err := h.balances.List(r.Context(), user, ListBalancesInput{
		Page: intQuery(r, "page"), Take: intQuery(r, "take"), Search: q.Get("search"), CompanyID: q.Get("company_id"),
		DivisionID: q.Get("division_id"), Status: q.Get("status"), SortBy: q.Get("sortBy"), SortOrder: q.Get("sortOrder"),
	})
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) getBalance(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r)
	if err != nil {
		return err
	}
	out, err := h.balances.Detail(r.Context(), user, r.PathValue("employee_id"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) employeeLedger(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r)
	if err != nil {
		return err
	}
	out, err := h.balances.EmployeeLedger(r.Context(), user, r.PathValue("employee_id"), intQuery(r, "page"), intQuery(r, "take"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) lookupEmployees(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r)
	if err != nil {
		return err
	}
	out, err := h.balances.Lookup(r.Context(), user, r.URL.Query().Get("search"), intQuery(r, "take"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

// adjustBalance answers 201 for a new adjustment and 200 for the replay of a key, as the spec says (S11).
func (h handler) adjustBalance(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r)
	if err != nil {
		return err
	}
	var body contract.RequestLeaveAdjustment
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	out, replayed, err := h.balances.Adjust(r.Context(), user, r.PathValue("employee_id"), AdjustRequest{
		IdempotencyKey: body.IdempotencyKey, Bucket: string(body.Bucket), Days: body.Days, Reason: body.Reason,
	})
	if err != nil {
		return err
	}
	status := http.StatusCreated
	if replayed {
		status = http.StatusOK
	}
	httpx.WriteSuccess(w, status, out)
	return nil
}
