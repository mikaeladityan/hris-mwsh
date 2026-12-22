package settings

import (
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

func (h handler) listTemplates(w http.ResponseWriter, r *http.Request) error {
	values := r.URL.Query()
	page, take, err := pageParams(values, parameterTake)
	if err != nil {
		return err
	}
	q := templateListQuery{Page: page, Take: take, Echo: contract.QueryEcho{"page": page, "take": take}}
	q.Search = echoed(values, q.Echo, "search")
	q.Kind = echoed(values, q.Echo, "kind")
	out, err := h.svc.ListTemplates(r.Context(), q)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) getTemplate(w http.ResponseWriter, r *http.Request) error {
	out, err := h.svc.GetTemplate(r.Context(), r.PathValue("key"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) listTemplateVersions(w http.ResponseWriter, r *http.Request) error {
	page, take, err := pageParams(r.URL.Query(), parameterTake)
	if err != nil {
		return err
	}
	q := templateVersionQuery{Page: page, Take: take, Echo: contract.QueryEcho{"page": page, "take": take}}
	out, err := h.svc.ListTemplateVersions(r.Context(), r.PathValue("key"), q)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) createTemplateVersion(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestSettingsTemplateVersion
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	out, err := h.svc.CreateTemplateVersion(r.Context(), r.PathValue("key"), templateInput{
		Title: body.Title, Body: body.Body, From: body.EffectiveFrom.String(), Reason: body.Reason, IdempotencyKey: body.IdempotencyKey,
	})
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusAccepted, out)
	return nil
}
