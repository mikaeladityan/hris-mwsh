package overtime

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// handler decodes the request, calls the service, and writes the envelope. It runs after Authenticate, RequireActive,
// the body limit, and the request validator, so its input has the shape of the contract (an unknown body field is 422
// there). Every route runs RequirePerm or RequireAnyPerm, except the four self-service routes under /me/orders (own list,
// own order, accept, decline). Those read the employee from the token, and the service checks that the order belongs to
// that employee (S01, S05, docs/modules/overtime/api.md). The service writes the activity line of a mutation in its
// transaction (S02).
type handler struct{ svc *Service }

const (
	defaultPage = 1
	defaultTake = 25
)

func requestUser(r *http.Request) (auth.User, error) {
	user, ok := auth.UserFrom(r.Context())
	if !ok {
		return auth.User{}, httpx.Unauthorized("", "")
	}
	return user, nil
}

// caller reads the request user and the Actor of the token. Nothing about the caller comes from the request (S05, S10).
func (h handler) caller(r *http.Request) (auth.User, Actor, error) {
	user, err := requestUser(r)
	if err != nil {
		return auth.User{}, Actor{}, err
	}
	actor, err := h.svc.ActorOf(r.Context(), user)
	return user, actor, err
}

func decodeBody(r *http.Request, dst any) error {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		return httpx.HTTPException(http.StatusBadRequest, "Malformed JSON in request body")
	}
	return nil
}

// intQuery reads an integer query value that the validator already checked. A missing value is 0.
func intQuery(r *http.Request, key string) int {
	n, err := strconv.Atoi(r.URL.Query().Get(key))
	if err != nil {
		return 0
	}
	return n
}

// pageOf returns the page and the page size with the defaults of api.md → List query.
func pageOf(r *http.Request) (page, take int) {
	page, take = intQuery(r, "page"), intQuery(r, "take")
	if page < 1 {
		page = defaultPage
	}
	if take < 1 {
		take = defaultTake
	}
	return page, take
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

// commandKey is the one canonical form of an idempotency key: lower case (L469).
func commandKey(key string) string { return strings.ToLower(key) }

// optionalDate reads a date query value that the validator already checked. An empty value is nil.
func optionalDate(r *http.Request, key string) *time.Time {
	v := r.URL.Query().Get(key)
	if v == "" {
		return nil
	}
	t, err := time.Parse(time.DateOnly, v)
	if err != nil {
		return nil
	}
	return &t
}

func ptrString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
