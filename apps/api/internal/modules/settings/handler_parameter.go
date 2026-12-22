package settings

import (
	"encoding/json"
	"net/http"
	"net/url"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// Page sizes of the parameter lists: catalog, versions, and history 50; scope targets 20 (api.md → List query).
const (
	parameterTake   = 50
	scopeTargetTake = 20
)

// decodeValueBody reads a JSON body whose `value` may be any number. UseNumber keeps the exact text of
// a number, so the schema check and the stored value see what the client sent (BR3).
func decodeValueBody(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.UseNumber()
	if err := dec.Decode(dst); err != nil {
		return httpx.HTTPException(http.StatusBadRequest, "Malformed JSON in request body")
	}
	return nil
}

// echoed adds the query parameter to the echo and returns its value, or nil when it is absent.
func echoed(values url.Values, echo contract.QueryEcho, key string) *string {
	v := optional(values, key)
	if v != nil {
		echo[key] = *v
	}
	return v
}

func (h handler) listParameters(w http.ResponseWriter, r *http.Request) error {
	values := r.URL.Query()
	page, take, err := pageParams(values, parameterTake)
	if err != nil {
		return err
	}
	q := parameterListQuery{Page: page, Take: take, Echo: contract.QueryEcho{"page": page, "take": take}}
	q.Search = echoed(values, q.Echo, "search")
	q.OwnerModule = echoed(values, q.Echo, "owner_module")
	if v := optional(values, "sensitive"); v != nil {
		sensitive := *v == "true"
		q.Sensitive = &sensitive
		q.Echo["sensitive"] = sensitive
	}
	out, err := h.svc.ListParameters(r.Context(), q)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) getParameter(w http.ResponseWriter, r *http.Request) error {
	out, err := h.svc.GetParameter(r.Context(), r.PathValue("key"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) listVersions(w http.ResponseWriter, r *http.Request) error {
	values := r.URL.Query()
	page, take, err := pageParams(values, parameterTake)
	if err != nil {
		return err
	}
	q := versionListQuery{Page: page, Take: take, Echo: contract.QueryEcho{"page": page, "take": take}}
	q.ScopeLevel = echoed(values, q.Echo, "scope_level")
	q.ScopeID = echoed(values, q.Echo, "scope_id")
	q.Status = echoed(values, q.Echo, "status")
	out, err := h.svc.ListVersions(r.Context(), r.PathValue("key"), q)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) getImpact(w http.ResponseWriter, r *http.Request) error {
	values := r.URL.Query()
	in := impactInput{
		ScopeLevel: values.Get("scope_level"), ScopeID: optional(values, "scope_id"),
		From: values.Get("effective_from"), VersionID: optional(values, "version_id"),
	}
	out, err := h.svc.Impact(r.Context(), r.PathValue("key"), in)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func versionInputOf(body contract.RequestSettingsVersion) versionInput {
	return versionInput{
		ScopeLevel: string(body.ScopeLevel), ScopeID: body.ScopeId, Value: body.Value,
		From: body.EffectiveFrom.String(), Reason: body.Reason, IdempotencyKey: body.IdempotencyKey,
	}
}

func (h handler) createVersion(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestSettingsVersion
	if err := decodeValueBody(r, &body); err != nil {
		return err
	}
	out, err := h.svc.CreateVersion(r.Context(), r.PathValue("key"), versionInputOf(body))
	if err != nil {
		return err
	}
	writeOutcome(w, out, http.StatusCreated)
	return nil
}

// writeOutcome answers a version write: 202 with the pending change for a sensitive entry, else the
// version with the given status (api.md → Writes and idempotency).
func writeOutcome(w http.ResponseWriter, out versionOutcome, versionStatus int) {
	if out.Change != nil {
		httpx.WriteSuccess(w, http.StatusAccepted, *out.Change)
		return
	}
	httpx.WriteSuccess(w, versionStatus, *out.Version)
}

func (h handler) correctVersion(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestSettingsVersion
	if err := decodeValueBody(r, &body); err != nil {
		return err
	}
	out, err := h.svc.CorrectVersion(r.Context(), r.PathValue("key"), r.PathValue("versionId"), versionInputOf(body))
	if err != nil {
		return err
	}
	writeOutcome(w, out, http.StatusOK)
	return nil
}

func (h handler) cancelVersion(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestSettingsVersionCancel
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	out, err := h.svc.CancelVersion(r.Context(), r.PathValue("key"), r.PathValue("versionId"),
		cancelInput{Reason: body.Reason, IdempotencyKey: body.IdempotencyKey})
	if err != nil {
		return err
	}
	writeOutcome(w, out, http.StatusOK)
	return nil
}

func (h handler) listHistory(w http.ResponseWriter, r *http.Request) error {
	values := r.URL.Query()
	page, take, err := pageParams(values, parameterTake)
	if err != nil {
		return err
	}
	q := historyListQuery{Page: page, Take: take, Echo: contract.QueryEcho{"page": page, "take": take}}
	q.TargetType = echoed(values, q.Echo, "target_type")
	q.TargetKey = echoed(values, q.Echo, "target_key")
	out, err := h.svc.ListHistory(r.Context(), q)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) listScopeTargets(w http.ResponseWriter, r *http.Request) error {
	values := r.URL.Query()
	page, take, err := pageParams(values, scopeTargetTake)
	if err != nil {
		return err
	}
	q := scopeTargetQuery{Page: page, Take: take, Level: values.Get("level"), Echo: contract.QueryEcho{"page": page, "take": take}}
	q.Echo["level"] = q.Level
	q.Search = echoed(values, q.Echo, "search")
	out, err := h.svc.ListScopeTargets(r.Context(), q)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}
