package rbac

import (
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// handler decodes the request, calls the service, writes the activity log entry of a mutation, and
// writes the envelope. A handler runs after authenticate, requireActive, the permission check, and the
// request validator (internal/modules/doc.go), so its input already has the shape of the contract.
type handler struct{ svc *Service }

const (
	defaultTake = 20
	nameMax     = 100
)

var letterOrDigit = regexp.MustCompile(`[A-Za-z0-9]`)

// issue is one entry of `details` of a validation error: the `{ code, path, message }` shape of the zod issues.
type issue struct {
	Code    string   `json:"code"`
	Path    []string `json:"path"`
	Message string   `json:"message"`
}

func invalid(code, message string, path ...string) error {
	if path == nil {
		path = []string{}
	}
	return httpx.Validation("Validasi gagal", []issue{{Code: code, Path: path, Message: message}})
}

// cleanName is RbacEntityNameSchema: trimmed, 1 to 100 characters, with at least one letter or digit.
// The contract checks the length before the trim; the trim and the letter rule stay here (the contract cannot express them).
func cleanName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	switch {
	case name == "":
		return "", invalid("too_small", "Nama wajib diisi", "name")
	case utf8.RuneCountInString(name) > nameMax:
		return "", invalid("too_big", "Nama maksimal 100 karakter", "name")
	case !letterOrDigit.MatchString(name):
		return "", invalid("custom", "Nama harus mengandung minimal satu huruf atau angka", "name")
	}
	return name, nil
}

// decodeBody reads the JSON body. The validator already checked it, so a failure here is a 400.
func decodeBody(r *http.Request, dst any) error {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		return httpx.HTTPException(http.StatusBadRequest, "Malformed JSON in request body")
	}
	return nil
}

// nullableString tells an absent field from a null one: `parent_id` absent keeps the parent, null moves to the root.
type nullableString struct {
	Set   bool
	Value *string
}

func (n *nullableString) UnmarshalJSON(raw []byte) error {
	n.Set = true
	if string(raw) == "null" {
		n.Value = nil
		return nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return err
	}
	n.Value = &s
	return nil
}

// listWindow is MAX_LIST_WINDOW (ADR 0013): page × take over the maximum is a validation error on `page`.
func listWindow(pageNo, take int32) error {
	if int64(pageNo)*int64(take) > listWindowMax {
		return invalid("custom", "Halaman melebihi batas data", "page")
	}
	return nil
}

// pageParams reads page and take. The contract checked the type and the bounds; the defaults are 1 and 20.
func pageParams(values url.Values) (pageNo, take int32, err error) {
	pageNo, take = 1, defaultTake
	if n, parseErr := strconv.ParseInt(values.Get("page"), 10, 32); parseErr == nil {
		pageNo = int32(n)
	}
	if n, parseErr := strconv.ParseInt(values.Get("take"), 10, 32); parseErr == nil {
		take = int32(n)
	}
	return pageNo, take, listWindow(pageNo, take)
}

// optional returns the value of a query parameter that is present, else nil.
func optional(values url.Values, key string) *string {
	if !values.Has(key) {
		return nil
	}
	v := values.Get(key)
	return &v
}

// echo is the validated query that a list returns, so the web restores the filter state.
func echo(values url.Values, pageNo, take int32, keys ...string) map[string]any {
	out := map[string]any{"page": pageNo, "take": take}
	for _, key := range keys {
		if v := optional(values, key); v != nil {
			out[key] = *v
		}
	}
	return out
}

func requestUser(r *http.Request) auth.User {
	user, _ := auth.UserFrom(r.Context())
	return user
}
