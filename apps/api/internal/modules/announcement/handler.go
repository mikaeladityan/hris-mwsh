package announcement

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
)

// handler decodes the request, calls the service, and writes the envelope. The service writes the activity line of a
// mutation in its transaction (S02). A handler runs after authenticate, requireActive, the permission check, and the
// request validator, so its input already has the shape of the contract.
type handler struct{ svc *Service }

func malformedBody() error {
	return httpx.HTTPException(http.StatusBadRequest, "Malformed JSON in request body")
}

func decodeBody(r *http.Request, dst any) error {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		return malformedBody()
	}
	return nil
}

// intQuery reads an integer query value that the validator already checked. A missing value is 0 (the default).
func intQuery(r *http.Request, key string) int {
	n, err := strconv.Atoi(r.URL.Query().Get(key))
	if err != nil {
		return 0
	}
	return n
}

// echoQuery is the validated query that a list returns, so the web restores the filter state.
func echoQuery(r *http.Request, page, take int, keys ...string) contract.QueryEcho {
	out := contract.QueryEcho{"page": page, "take": take}
	for _, key := range keys {
		if v := r.URL.Query().Get(key); v != "" {
			out[key] = v
		}
	}
	return out
}

func orDefault(n, def int) int {
	if n == 0 {
		return def
	}
	return n
}

func timeOut(t time.Time) contract.AnnouncementDateTime { return jsontime.Time(t) }

func timePtrOut(t *time.Time) *contract.AnnouncementDateTime {
	if t == nil {
		return nil
	}
	v := timeOut(*t)
	return &v
}

func datePtrOut(t *time.Time) *contract.AnnouncementDate {
	if t == nil {
		return nil
	}
	return &openapi_types.Date{Time: *t}
}

func timeIn(t *contract.AnnouncementDateTime) *time.Time {
	if t == nil {
		return nil
	}
	v := time.Time(*t)
	return &v
}

func dateIn(d *contract.AnnouncementDate) *time.Time {
	if d == nil {
		return nil
	}
	v := d.Time
	return &v
}

func idsOf(in *[]string) []string {
	if in == nil {
		return nil
	}
	return *in
}

func companyRefsOut(in []CompanyRef) []contract.AnnouncementCompanyRef {
	out := make([]contract.AnnouncementCompanyRef, len(in))
	for i, c := range in {
		out[i] = contract.AnnouncementCompanyRef{Id: c.ID, Code: c.Code, Name: c.Name}
	}
	return out
}

func namedRefsOut(in []NamedRef) []contract.AnnouncementNamedRef {
	out := make([]contract.AnnouncementNamedRef, len(in))
	for i, n := range in {
		out[i] = contract.AnnouncementNamedRef{Id: n.ID, Name: n.Name}
	}
	return out
}

func versionOut(v Version) contract.ResponseAnnouncementVersion {
	out := contract.ResponseAnnouncementVersion{
		Id: v.ID, Number: v.Number, Status: contract.AnnouncementVersionStatus(v.Status), Title: v.Title, Body: v.Body,
		AckRequired: v.AckRequired, DueDate: datePtrOut(v.DueDate), DisplayEndsAt: timePtrOut(v.DisplayEndsAt),
		PublishAt: timePtrOut(v.PublishAt), PublishedAt: timePtrOut(v.PublishedAt), ContentHash: v.ContentHash,
		EndedAt: timePtrOut(v.EndedAt), RecipientCount: v.RecipientCount, AckCount: v.AckCount, PendingCount: v.PendingCount,
		CreatedAt: timeOut(v.CreatedAt), UpdatedAt: timeOut(v.UpdatedAt),
	}
	if v.SettingsVersions != nil {
		m := v.SettingsVersions
		out.SettingsVersions = &m
	}
	return out
}

func detailOut(d Detail) contract.ResponseAnnouncement {
	out := contract.ResponseAnnouncement{
		Id: d.ID, RecipientsFixedAt: timePtrOut(d.RecipientsFixedAt), CreatedByName: d.CreatedByName,
		CreatedAt: timeOut(d.CreatedAt), UpdatedAt: timeOut(d.UpdatedAt), CurrentVersion: versionOut(d.Current),
		Audience: contract.ResponseAnnouncementAudience{
			AudienceMode: contract.AnnouncementAudienceMode(d.Audience.Mode), AllCompanies: d.Audience.AllCompanies,
			Companies: companyRefsOut(d.Audience.Companies), EmployeeTypes: namedRefsOut(d.Audience.EmployeeTypes),
			Divisions: namedRefsOut(d.Audience.Divisions), Positions: namedRefsOut(d.Audience.Positions),
			Locations: namedRefsOut(d.Audience.Locations), Employees: make([]contract.AnnouncementEmployeeRef, len(d.Audience.Employees)),
		},
		Versions: make([]contract.ResponseAnnouncementVersionSummary, len(d.Versions)),
	}
	for i, e := range d.Audience.Employees {
		out.Audience.Employees[i] = contract.AnnouncementEmployeeRef{Id: e.ID, EmployeeNumber: e.EmployeeNumber, FullName: e.FullName}
	}
	for i, v := range d.Versions {
		out.Versions[i] = contract.ResponseAnnouncementVersionSummary{
			Id: v.ID, Number: v.Number, Status: contract.AnnouncementVersionStatus(v.Status),
			PublishedAt: timePtrOut(v.PublishedAt), EndedAt: timePtrOut(v.EndedAt), UpdatedAt: timeOut(v.UpdatedAt),
		}
	}
	if d.Open != nil {
		v := versionOut(*d.Open)
		out.OpenVersion = &v
	}
	return out
}

// audienceIn maps the eight audience fields of a create body.
func audienceIn(r contract.RequestAnnouncementCreate) Audience {
	a := Audience{
		Mode: store.AnnouncementAudienceMode(r.AudienceMode), CompanyIDs: idsOf(r.CompanyIds),
		EmployeeTypeIDs: idsOf(r.EmployeeTypeIds), DivisionIDs: idsOf(r.DivisionIds),
		PositionIDs: idsOf(r.PositionIds), LocationIDs: idsOf(r.LocationIds), EmployeeIDs: idsOf(r.EmployeeIds),
	}
	if r.AllCompanies != nil {
		a.AllCompanies = *r.AllCompanies
	}
	return a
}

// splitList reads a repeated query key. An empty key gives nil.
func splitList(r *http.Request, key string) []string {
	var out []string
	for _, v := range r.URL.Query()[key] {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}
