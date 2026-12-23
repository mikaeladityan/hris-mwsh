package attendance

import (
	"net/http"
	"strings"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// The self-service routes read the employee from the token and never from the request (BR35, A13). Each handler is thin:
// it reads the validated input, calls the service, and writes the envelope.

func (h handler) today(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	out, err := h.svc.today(r.Context(), user)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) history(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	out, err := h.svc.history(r.Context(), user, r.URL.Query().Get("month"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) ownEvidence(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	out, err := h.svc.ownEvidence(r.Context(), user, r.PathValue("id"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

// startBreak answers 201 and endBreak answers 200, as the spec says. A replay of a key answers the same status with the
// first result (S11).
func (h handler) startBreak(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	var body contract.RequestAttendanceBreak
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	out, _, err := h.svc.startBreak(r.Context(), user, strings.ToLower(body.IdempotencyKey))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusCreated, out)
	return nil
}

func (h handler) endBreak(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	var body contract.RequestAttendanceBreak
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	out, _, err := h.svc.endBreak(r.Context(), user, strings.ToLower(body.IdempotencyKey))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}
