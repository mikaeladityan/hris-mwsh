package overtime

import (
	"net/http"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// maxListDates is the most dates that the from-to range of the order list holds, both ends counted (api.md → List query).
const maxListDates = 366

// listOrders answers 200 always: a row outside the rights is not in the list and never changes the count (BR15).
func (h handler) listOrders(w http.ResponseWriter, r *http.Request) error {
	user, actor, err := h.caller(r)
	if err != nil {
		return err
	}
	page, take := pageOf(r)
	q := r.URL.Query()
	query := OrderListQuery{
		Page: page, Take: take, Search: q.Get("search"), Status: q.Get("status"), DayType: q.Get("day_type"), EmployeeID: q.Get("employee_id"),
		From: optionalDate(r, "from"), To: optionalDate(r, "to"), SortBy: q.Get("sortBy"), SortOrder: q.Get("sortOrder"),
	}
	if err := checkDateRange(query.From, query.To); err != nil {
		return err
	}
	result, err := h.svc.ListVisibleOrders(r.Context(), actor, orderAccessOf(user), query)
	if err != nil {
		return err
	}
	items := make([]contract.OvertimeOrderRow, 0, len(result.Items))
	for _, row := range result.Items {
		items = append(items, wireOrderRow(row, result.Zones))
	}
	httpx.WriteSuccess(w, http.StatusOK, contract.ResponseOvertimeOrderList{
		Items: items, Page: page, Take: take, Total: result.Total,
		Query: echoQuery(r, page, take, "search", "status", "employee_id", "from", "to", "day_type", "sortBy", "sortOrder"),
	})
	return nil
}

// checkDateRange applies the rule of the list query: from is not after to, and the range is at most 366 days.
func checkDateRange(from, to *time.Time) error {
	if from == nil || to == nil {
		return nil
	}
	if from.After(*to) {
		return fieldIssue("from", "Tanggal awal tidak boleh setelah tanggal akhir")
	}
	if to.After(from.AddDate(0, 0, maxListDates-1)) {
		return fieldIssue("to", "Rentang tanggal paling lama 366 hari")
	}
	return nil
}

func (h handler) getOrder(w http.ResponseWriter, r *http.Request) error {
	user, actor, err := h.caller(r)
	if err != nil {
		return err
	}
	view, err := h.svc.ReadOrder(r.Context(), actor, orderAccessOf(user), r.PathValue("id"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, wireOrder(view))
	return nil
}

// previewOrder writes nothing. The compensation and the reason belong to the create call.
func (h handler) previewOrder(w http.ResponseWriter, r *http.Request) error {
	_, actor, err := h.caller(r)
	if err != nil {
		return err
	}
	var body contract.RequestOvertimePreview
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	out, err := h.svc.PreviewOrder(r.Context(), actor, orderRequest{
		EmployeeID: body.EmployeeId, WindowStart: time.Time(body.WindowStart), WindowEnd: time.Time(body.WindowEnd),
	})
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, contract.ResponseOvertimePreview{
		DayMinutesMax: out.DayMinutesMax, DayMinutesUsed: out.DayMinutesUsed, DayType: contract.OvertimeDayType(out.DayType),
		TimeZone: out.TimeZone, WeekMinutesMax: out.WeekMinutesMax, WeekMinutesUsed: out.WeekMinutesUsed,
		WindowMinutes: out.WindowMinutes, WorkDate: wireDate(pgDate(out.WorkDate)),
	})
	return nil
}

// createOrder answers 201 for a new order and 200 for a replay of the key (S11). The creator, the status, the day type, and
// the steps come from the server (AB8): the body has none of them.
func (h handler) createOrder(w http.ResponseWriter, r *http.Request) error {
	user, actor, err := h.caller(r)
	if err != nil {
		return err
	}
	var body contract.RequestOvertimeOrderCreate
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	req := orderRequest{
		EmployeeID: body.EmployeeId, WindowStart: time.Time(body.WindowStart), WindowEnd: time.Time(body.WindowEnd),
		Compensation: string(body.Compensation), Reason: trimReason(body.Reason),
	}
	if body.WorkDate != nil {
		date := body.WorkDate.Time
		req.ClientWorkDate = &date
	}
	created, err := h.svc.CreateOrder(r.Context(), actor, commandKey(body.IdempotencyKey), req)
	if err != nil {
		return err
	}
	view, err := h.svc.ReadWrittenOrder(r.Context(), actor, orderAccessOf(user), created.Order.ID)
	if err != nil {
		return err
	}
	status := http.StatusCreated
	if created.Replay {
		status = http.StatusOK
	}
	httpx.WriteSuccess(w, status, wireOrder(view))
	return nil
}

// cancelOrder answers 200. The creator with the effective create key cancels, and never in an act-as session (BR14, A2).
func (h handler) cancelOrder(w http.ResponseWriter, r *http.Request) error {
	user, actor, err := h.caller(r)
	if err != nil {
		return err
	}
	var body contract.RequestOvertimeOrderCancel
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	access := orderAccessOf(user)
	order, err := h.svc.CancelOrder(r.Context(), actor, CancelInput{
		CommandInput: CommandInput{
			OrderID: r.PathValue("id"), ExpectedVersion: int32(body.ExpectedVersion), Key: commandKey(body.IdempotencyKey), //nolint:gosec // the spec bounds it
		},
		HoldsCreateKey: access.Create, ActAs: access.ActAs,
	})
	if err != nil {
		return err
	}
	view, err := h.svc.ReadWrittenOrder(r.Context(), actor, access, order.ID)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, wireOrder(view))
	return nil
}

func (h handler) lookupEmployees(w http.ResponseWriter, r *http.Request) error {
	_, actor, err := h.caller(r)
	if err != nil {
		return err
	}
	workDate := optionalDate(r, "work_date")
	if workDate == nil {
		return fieldIssue("work_date", "Tanggal kerja wajib diisi")
	}
	found, err := h.svc.LookupReports(r.Context(), actor, *workDate, r.URL.Query().Get("search"), intQuery(r, "take"))
	if err != nil {
		return err
	}
	var out contract.ResponseOvertimeEmployeeLookup
	out.Items = make([]struct {
		EmployeeNumber string        `json:"employee_number"`
		Id             contract.Guid `json:"id"`
		Name           string        `json:"name"`
		TimeZone       string        `json:"time_zone"`
	}, 0, len(found))
	for _, e := range found {
		out.Items = append(out.Items, struct {
			EmployeeNumber string        `json:"employee_number"`
			Id             contract.Guid `json:"id"`
			Name           string        `json:"name"`
			TimeZone       string        `json:"time_zone"`
		}{EmployeeNumber: e.Number, Id: e.ID, Name: e.Name, TimeZone: e.TimeZone})
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}
