package user

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/user/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

const (
	defaultTake = 25
	// maxListWindow is the largest end row `page × take` of a list query (ADR 0013, BR1).
	maxListWindow = 10_000
	windowMessage = "Halaman melebihi batas data"
)

type handler struct{ pool *pgxpool.Pool }

// listQuery is the validated query of the list. The request validator checked the types and the bounds.
type listQuery struct {
	search, roleID, status string
	page, take             int
}

func intParam(name, raw string, fallback int) (int, error) {
	if raw == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, errValidation("invalid_type", "Harus berupa angka", name)
	}
	return n, nil
}

// parseListQuery reads the query and applies the defaults of the TypeScript schema. It answers 422 on the page
// when the end row passes the list window (ADR 0013).
func parseListQuery(r *http.Request) (listQuery, error) {
	values := r.URL.Query()
	q := listQuery{search: values.Get("search"), roleID: values.Get("role_id"), status: values.Get("status")}
	var err error
	if q.page, err = intParam("page", values.Get("page"), 1); err != nil {
		return q, err
	}
	if q.take, err = intParam("take", values.Get("take"), defaultTake); err != nil {
		return q, err
	}
	if q.page*q.take > maxListWindow {
		return q, errValidation("custom", windowMessage, "page")
	}
	return q, nil
}

// echo is the validated query that the response returns, so the web restores the filter state.
func (q listQuery) echo() contract.QueryEcho {
	echo := contract.QueryEcho{"page": q.page, "take": q.take}
	for key, value := range map[string]string{"search": q.search, "role_id": q.roleID, "status": q.status} {
		if value != "" {
			echo[key] = value
		}
	}
	return echo
}

func requestUser(r *http.Request) (auth.User, error) {
	user, ok := auth.UserFrom(r.Context())
	if !ok {
		return user, httpx.Unauthorized("", "")
	}
	return user, nil
}

func decodeBody[T any](r *http.Request) (T, error) {
	var v T
	if err := json.NewDecoder(r.Body).Decode(&v); err != nil {
		return v, httpx.BadRequest("Request body could not be read", "")
	}
	return v, nil
}

// checkPassword enforces the four character rules of the password. The OpenAPI schema states them in its
// description only (its regular-expression engine has no lookahead), so the request validator checks the
// length and this function checks the rest. Each failed rule is one issue, as with the zod regular expressions.
func checkPassword(password string) error {
	rules := []struct {
		pattern *regexp.Regexp
		message string
	}{
		{regexp.MustCompile(`[A-Z]`), "Password harus memiliki setidaknya satu huruf besar"},
		{regexp.MustCompile(`[a-z]`), "Password harus memiliki setidaknya satu huruf kecil"},
		{regexp.MustCompile(`[0-9]`), "Password harus memiliki setidaknya satu angka"},
		{regexp.MustCompile(`[^A-Za-z0-9]`), "Password harus memiliki setidaknya satu karakter spesial"},
	}
	var issues []issue
	for _, rule := range rules {
		if !rule.pattern.MatchString(password) {
			issues = append(issues, issue{Code: "invalid_format", Path: []any{"password"}, Message: rule.message})
		}
	}
	if len(issues) > 0 {
		return httpx.Validation("Validasi gagal", issues)
	}
	return nil
}

// trimmedFirstName applies the trim and the minimum length of the first name (the schema checks them before the trim).
func trimmedFirstName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", errValidation("too_small", "Nama depan tidak boleh kosong", "first_name")
	}
	return name, nil
}

// trimmedLastName trims the last name and stores an empty string as null.
func trimmedLastName(raw *string) *string {
	if raw == nil {
		return nil
	}
	name := strings.TrimSpace(*raw)
	if name == "" {
		return nil
	}
	return &name
}

// ── list and read ─────────────────────────────────────────────────────────────

func (h *handler) list(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r)
	if err != nil {
		return err
	}
	q, err := parseListQuery(r)
	if err != nil {
		return err
	}
	result, err := listUsers(r.Context(), h.pool, user.ID, q)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, result)
	return nil
}

func (h *handler) listRoleOptions(w http.ResponseWriter, r *http.Request) error {
	options, err := listRoleOptions(r.Context(), h.pool)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, options)
	return nil
}

func (h *handler) get(w http.ResponseWriter, r *http.Request) error {
	user, err := getByID(r.Context(), h.pool, r.PathValue("id"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, user)
	return nil
}

// ── writes: each one writes its activity log entry after the change ───────────

func (h *handler) create(w http.ResponseWriter, r *http.Request) error {
	actor, err := requestUser(r)
	if err != nil {
		return err
	}
	body, err := decodeBody[contract.RequestUserCreate](r)
	if err != nil {
		return err
	}
	firstName, err := trimmedFirstName(body.FirstName)
	if err != nil {
		return err
	}
	if err := checkPassword(body.Password); err != nil {
		return err
	}
	created, err := createUser(r.Context(), h.pool, createInput{
		email: strings.ToLower(string(body.Email)), password: body.Password, roleID: body.RoleId,
		firstName: firstName, lastName: trimmedLastName(body.LastName),
	}, actor.ID)
	if err != nil {
		return err
	}
	logActivity(r.Context(), h.pool, actor, store.LogActivitiesCREATE, "User created: "+created.Email+" ("+created.Role.Name+")")
	httpx.WriteSuccess(w, http.StatusCreated, created)
	return nil
}

// profileBody keeps the difference between an absent last_name (leave it) and a null one (clear it).
type profileBody struct {
	FirstName *string         `json:"first_name"`
	LastName  json.RawMessage `json:"last_name"`
}

func (h *handler) updateProfile(w http.ResponseWriter, r *http.Request) error {
	actor, err := requestUser(r)
	if err != nil {
		return err
	}
	body, err := decodeBody[profileBody](r)
	if err != nil {
		return err
	}
	in := profileInput{setLastName: len(body.LastName) > 0}
	if body.FirstName == nil && !in.setLastName {
		return errValidation("custom", "Minimal satu field harus diisi")
	}
	if body.FirstName != nil {
		name, err := trimmedFirstName(*body.FirstName)
		if err != nil {
			return err
		}
		in.firstName = &name
	}
	if in.setLastName {
		var last *string
		if err := json.Unmarshal(body.LastName, &last); err != nil {
			return errValidation("invalid_type", "Nama belakang harus berupa teks", "last_name")
		}
		in.lastName = trimmedLastName(last)
	}
	id := r.PathValue("id")
	updated, err := updateProfile(r.Context(), h.pool, id, in, actor.ID)
	if err != nil {
		return err
	}
	logActivity(r.Context(), h.pool, actor, store.LogActivitiesUPDATE, "User profile updated: "+updated.Id)
	httpx.WriteSuccess(w, http.StatusOK, updated)
	return nil
}

func (h *handler) changeRole(w http.ResponseWriter, r *http.Request) error {
	actor, err := requestUser(r)
	if err != nil {
		return err
	}
	body, err := decodeBody[contract.RequestUserRole](r)
	if err != nil {
		return err
	}
	id := r.PathValue("id")
	updated, err := changeRole(r.Context(), h.pool, id, body.RoleId, actor.ID)
	if err != nil {
		return err
	}
	logActivity(r.Context(), h.pool, actor, store.LogActivitiesUPDATE, "User role changed: "+id+" → "+updated.Role.Name)
	httpx.WriteSuccess(w, http.StatusOK, updated)
	return nil
}

func (h *handler) changeStatus(w http.ResponseWriter, r *http.Request) error {
	actor, err := requestUser(r)
	if err != nil {
		return err
	}
	body, err := decodeBody[contract.RequestUserStatus](r)
	if err != nil {
		return err
	}
	id := r.PathValue("id")
	updated, err := changeStatus(r.Context(), h.pool, id, body.Status, actor.ID)
	if err != nil {
		return err
	}
	logActivity(r.Context(), h.pool, actor, store.LogActivitiesUPDATE, "User status changed: "+id+" → "+string(updated.Status))
	httpx.WriteSuccess(w, http.StatusOK, updated)
	return nil
}

func (h *handler) resetPassword(w http.ResponseWriter, r *http.Request) error {
	actor, err := requestUser(r)
	if err != nil {
		return err
	}
	body, err := decodeBody[contract.RequestUserPassword](r)
	if err != nil {
		return err
	}
	if err := checkPassword(body.Password); err != nil {
		return err
	}
	id := r.PathValue("id")
	if err := resetPassword(r.Context(), h.pool, id, body.Password, actor.ID); err != nil {
		return err
	}
	// The activity log never holds the password.
	logActivity(r.Context(), h.pool, actor, store.LogActivitiesUPDATE, "User password reset: "+id)
	httpx.WriteSuccess(w, http.StatusOK, contract.ResponseSuccessFlag{Success: true})
	return nil
}

func (h *handler) hardDelete(w http.ResponseWriter, r *http.Request) error {
	actor, err := requestUser(r)
	if err != nil {
		return err
	}
	id := r.PathValue("id")
	if err := hardDelete(r.Context(), h.pool, id, actor.ID); err != nil {
		return err
	}
	logActivity(r.Context(), h.pool, actor, store.LogActivitiesCLEAN, "User hard-deleted: "+id)
	httpx.WriteSuccess(w, http.StatusOK, contract.MessageResult{Message: "User permanently deleted"})
	return nil
}

// ── act-as grant ──────────────────────────────────────────────────────────────

func grantActorOf(user auth.User) grantActor { return grantActor{id: user.ID, email: user.Email} }

func (h *handler) getGrant(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r)
	if err != nil {
		return err
	}
	grant, err := getGrant(r.Context(), h.pool, r.PathValue("id"), grantActorOf(user))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, grant)
	return nil
}

func (h *handler) setGrant(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r)
	if err != nil {
		return err
	}
	body, err := decodeBody[contract.RequestActAsGrant](r)
	if err != nil {
		return err
	}
	change, err := setGrant(r.Context(), h.pool, r.PathValue("id"), body.DivisionIds, grantActorOf(user))
	if err != nil {
		return err
	}
	// S14: the Division set before and after, in the activity log.
	after := make([]string, len(change.grant.Divisions))
	for i, division := range change.grant.Divisions {
		after[i] = division.Name
	}
	const heading = "Act-as grant diatur:"
	for _, line := range append(grantLogLines(heading, change.targetEmail, "sebelum", change.before), grantLogLines(heading, change.targetEmail, "sesudah", after)...) {
		logActivity(r.Context(), h.pool, user, store.LogActivitiesUPDATE, line)
	}
	httpx.WriteSuccess(w, http.StatusOK, change.grant)
	return nil
}

func (h *handler) revokeGrant(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r)
	if err != nil {
		return err
	}
	change, err := revokeGrant(r.Context(), h.pool, r.PathValue("id"), grantActorOf(user))
	if err != nil {
		return err
	}
	for _, line := range grantLogLines("Act-as grant dicabut:", change.targetEmail, "sebelum", change.before) {
		logActivity(r.Context(), h.pool, user, store.LogActivitiesUPDATE, line)
	}
	httpx.WriteSuccess(w, http.StatusOK, contract.MessageResult{Message: "Act-as grant dicabut"})
	return nil
}
