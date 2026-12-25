package permohonan

// The handlers of the HR routes (plan T51; api.md → GET /requests, GET /requests/{id}, the attachment URL, the
// on-behalf create, preview, form-options, and the employee lookup). Each route has its own RequirePerm in routes.go
// (S01). A handler is thin: it reads the validated input, calls the service, and writes the envelope. The caller comes
// from the token; the employee of a request comes from the body only on the on-behalf routes, and the service checks it
// against the company access list (S05).

import (
	"net/http"
	"strings"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// onBehalfFields are the fields that the on-behalf bodies add to the form.
type onBehalfFields struct {
	EmployeeID string `json:"employee_id"`
}

// previewOnBehalfBody is the body of `POST /requests/preview`.
type previewOnBehalfBody struct {
	formFields
	onBehalfFields
}

// createOnBehalfBody is the body of `POST /requests`, as plain JSON or as the part `payload` of the multipart form.
type createOnBehalfBody struct {
	formFields
	onBehalfFields
	IdempotencyKey    string  `json:"idempotency_key"`
	OnBehalfReason    string  `json:"on_behalf_reason"`
	PreviousRequestID *string `json:"previous_request_id"`
}

func (b createOnBehalfBody) form() formInput {
	f := b.formFields.form(b.EmployeeID)
	f.OnBehalfReason = b.OnBehalfReason
	if b.PreviousRequestID != nil {
		f.PreviousRequestID = *b.PreviousRequestID
	}
	return f
}

func (h handler) hrFormOptions(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	employeeID := r.URL.Query().Get("employee_id")
	if err := checkGUID(employeeID, "employee_id"); err != nil {
		return err
	}
	workDate, err := optionalDateQuery(r, "work_date")
	if err != nil {
		return err
	}
	out, err := h.svc.HRFormOptions(r.Context(), user, employeeID, workDate)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) hrPreview(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	var body previewOnBehalfBody
	if err := decodeStrict(r.Body, &body); err != nil {
		return err
	}
	if err := checkGUID(body.EmployeeID, "employee_id"); err != nil {
		return err
	}
	out, err := h.svc.HRPreview(r.Context(), user, body.form(body.EmployeeID))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

// hrCreate files a request for an employee: 201 for a new request, 200 for a replay of the key (S11).
func (h handler) hrCreate(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	var body createOnBehalfBody
	files, err := readCreateRequest(r, &body)
	if err != nil {
		return err
	}
	if err := checkKey(body.IdempotencyKey); err != nil {
		return err
	}
	if err := checkGUID(body.EmployeeID, "employee_id"); err != nil {
		return err
	}
	form := body.form()
	form.Attachments = files
	created, err := h.svc.CreateOnBehalf(r.Context(), user, createInput{Form: form, IdempotencyKey: strings.ToLower(body.IdempotencyKey)})
	if err != nil {
		return err
	}
	out, err := h.svc.viewFor(r.Context(), user, created.Request)
	if err != nil {
		return err
	}
	status := http.StatusCreated
	if created.Replayed {
		status = http.StatusOK
	}
	httpx.WriteSuccess(w, status, out)
	return nil
}

func (h handler) hrList(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	query := r.URL.Query()
	in := hrListInput{
		EmployeeID: query.Get("employee_id"), SortBy: query.Get("sortBy"), SortOrder: query.Get("sortOrder"),
		Page: intQuery(r, "page"), Take: intQuery(r, "take"),
	}
	echo := contract.QueryEcho{}
	if v := query.Get("status"); v != "" {
		s := contract.PermohonanStatus(v)
		in.Status, echo["status"] = &s, v
	}
	if v := query.Get("kind"); v != "" {
		k := contract.PermohonanKind(v)
		in.Kind, echo["kind"] = &k, v
	}
	if in.EmployeeID != "" {
		echo["employee_id"] = in.EmployeeID
	}
	if in.From, err = optionalDatePtr(r, "from", echo); err != nil {
		return err
	}
	if in.To, err = optionalDatePtr(r, "to", echo); err != nil {
		return err
	}
	out, err := h.svc.ListHR(r.Context(), user, in)
	if err != nil {
		return err
	}
	echo["sortBy"], echo["sortOrder"] = orDefault(in.SortBy, sortSubmittedAt), orDefault(in.SortOrder, orderDesc)
	echo["page"], echo["take"] = out.Page, out.Take
	out.Query = echo
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) hrGet(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	out, err := h.svc.HRDetail(r.Context(), user, r.PathValue("id"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) hrAttachmentURL(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	out, err := h.svc.HRAttachmentURL(r.Context(), user, r.PathValue("id"), r.PathValue("aid"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) hrLookupEmployees(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	out, err := h.svc.LookupEmployees(r.Context(), user, r.URL.Query().Get("search"), intQuery(r, "take"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

// checkGUID refuses a value that is not a GUID with 422. The request validator checks a query and a JSON body first;
// the check here also covers a multipart payload, which the validator never sees.
func checkGUID(v, field string) error {
	if !guidPattern.MatchString(v) {
		return errValidation("GUID", "Nilai harus berupa GUID", field)
	}
	return nil
}

// optionalDatePtr reads an optional date query value and records it in the echo. A missing value is nil.
func optionalDatePtr(r *http.Request, key string, echo contract.QueryEcho) (*time.Time, error) {
	d, err := optionalDateQuery(r, key)
	if err != nil || d.IsZero() {
		return nil, err
	}
	echo[key] = r.URL.Query().Get(key)
	return &d, nil
}

func orDefault(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}
