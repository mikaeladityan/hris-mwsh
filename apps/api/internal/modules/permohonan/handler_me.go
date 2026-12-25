package permohonan

// The handlers of the eight self-service routes (plan T50; api.md → /me/...). Each handler reads the employee from
// the token and never from the request (own rows only, S05). A handler is thin: it reads the validated input, calls
// the service, and writes the envelope. The activity line of a write is written inside the transaction of the service
// (S02), and the own read of an attachment writes none (BR22).

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

type handler struct {
	svc *service
}

// requestUser is the request user that Authenticate named in the context.
func requestUser(ctx context.Context) (auth.User, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return auth.User{}, httpx.Unauthorized("", "")
	}
	return user, nil
}

// ownEmployee is the employee of the token. An account with no employee gets 403 and reads nothing.
func (h handler) ownEmployee(ctx context.Context, user auth.User) (string, error) {
	return ownEmployeeID(ctx, store.New(h.svc.Pool), user.ID)
}

func (h handler) meFormOptions(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	employeeID, err := h.ownEmployee(r.Context(), user)
	if err != nil {
		return err
	}
	workDate, err := optionalDateQuery(r, "work_date")
	if err != nil {
		return err
	}
	out, err := h.svc.FormOptions(r.Context(), h.svc.Pool, formOptionsInput{EmployeeID: employeeID, WorkDate: workDate})
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) mePreview(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	var body previewBody
	if err := decodeStrict(r.Body, &body); err != nil {
		return err
	}
	employeeID, err := h.ownEmployee(r.Context(), user)
	if err != nil {
		return err
	}
	out, err := h.svc.Preview(r.Context(), h.svc.Pool, body.form(employeeID))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

// meCreate files an own request, as JSON or as a multipart form with files. A replay of the key answers 200 with the
// first request (S11); a new request answers 201.
func (h handler) meCreate(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	var (
		body  createBody
		files []attachmentInput
	)
	if isMultipart(r) {
		payload, uploaded, err := readCreateMultipart(r)
		if err != nil {
			return err
		}
		if err := decodeStrict(strings.NewReader(string(payload)), &body); err != nil {
			return err
		}
		files = uploaded
	} else if err := decodeStrict(r.Body, &body); err != nil {
		return err
	}
	if err := checkKey(body.IdempotencyKey); err != nil {
		return err
	}
	employeeID, err := h.ownEmployee(r.Context(), user)
	if err != nil {
		return err
	}
	form := body.form(employeeID)
	form.Attachments = files
	created, err := h.svc.Create(r.Context(), createInput{Form: form, CreatorAccountID: user.ID, IdempotencyKey: strings.ToLower(body.IdempotencyKey)})
	if err != nil {
		return err
	}
	out, err := h.svc.requestView(r.Context(), h.svc.Pool, created.Request, true)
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

func (h handler) meList(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	status, page, take := (*contract.PermohonanStatus)(nil), intQuery(r, "page"), intQuery(r, "take")
	if v := r.URL.Query().Get("status"); v != "" {
		s := contract.PermohonanStatus(v)
		status = &s
	}
	out, err := h.svc.ListOwn(r.Context(), h.svc.Pool, user.ID, status, page, take)
	if err != nil {
		return err
	}
	out.Query = contract.QueryEcho{"page": out.Page, "take": out.Take}
	if status != nil {
		out.Query["status"] = string(*status)
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) meGet(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	out, err := h.svc.OwnDetail(r.Context(), h.svc.Pool, user.ID, r.PathValue("id"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) meCancel(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	var body cancelBody
	if err := decodeStrict(r.Body, &body); err != nil {
		return err
	}
	if err := checkKey(body.IdempotencyKey); err != nil {
		return err
	}
	done, err := h.svc.Cancel(r.Context(), cancelInput{User: user, RequestID: r.PathValue("id"), IdempotencyKey: strings.ToLower(body.IdempotencyKey)})
	if err != nil {
		return err
	}
	out, err := h.svc.requestView(r.Context(), h.svc.Pool, done.Request, true)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

// meCancellation opens a cancellation request: 201 for a new one, 200 for a replay of the key.
func (h handler) meCancellation(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	var body cancellationBody
	if err := decodeStrict(r.Body, &body); err != nil {
		return err
	}
	if err := checkKey(body.IdempotencyKey); err != nil {
		return err
	}
	in := cancellationInput{User: user, TargetID: r.PathValue("id"), IdempotencyKey: strings.ToLower(body.IdempotencyKey)}
	if body.Reason != nil {
		in.Reason = *body.Reason
	}
	for _, d := range body.Days {
		in.Days = append(in.Days, cancellationDay{Date: d.WorkDate.Time, Part: store.PermohonanDayPart(d.DayPart)})
	}
	done, err := h.svc.SubmitCancellation(r.Context(), in)
	if err != nil {
		return err
	}
	out, err := h.svc.requestView(r.Context(), h.svc.Pool, done.Request, true)
	if err != nil {
		return err
	}
	status := http.StatusCreated
	if done.Replayed {
		status = http.StatusOK
	}
	httpx.WriteSuccess(w, status, out)
	return nil
}

func (h handler) meAttachmentURL(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	out, err := h.svc.AttachmentURL(r.Context(), h.svc.Pool, user.ID, r.PathValue("id"), r.PathValue("aid"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

// intQuery reads an integer query value that the request validator already checked. A missing value is nil.
func intQuery(r *http.Request, key string) *int {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return nil
	}
	n := 0
	for _, c := range raw {
		if c < '0' || c > '9' {
			return nil
		}
		n = n*10 + int(c-'0')
	}
	return &n
}

// optionalDateQuery reads an optional date query value. A malformed value is 422 (the validator checks it first).
func optionalDateQuery(r *http.Request, key string) (time.Time, error) {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return time.Time{}, nil
	}
	d, err := time.Parse(time.DateOnly, raw)
	if err != nil {
		return time.Time{}, errValidation("DATE", "Tanggal harus berbentuk YYYY-MM-DD", key)
	}
	return d, nil
}
