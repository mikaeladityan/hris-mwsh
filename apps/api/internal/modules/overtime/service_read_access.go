package overtime

import (
	"encoding/base64"
	"encoding/json"
	"math"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// The pure parts of the read side (plan T61): the rights of a caller, the own-list cursor, and the zone index.

// OrderAccess is what the token of the caller holds for the order reads. The handler builds it from the effective keys
// of the request user (S10): the service never reads a key from the body.
type OrderAccess struct {
	Create bool // overtime:order:create — the subordinate tree
	// Approve and HRStep are the two queue keys — the orders that have a step for the caller.
	Approve bool
	HRStep  bool
	Read    bool // overtime:read — the company access list
	// ActAs is true for an act-as session. It only turns can_cancel off (BR14).
	ActAs bool
}

func orderAccessOf(user auth.User) OrderAccess {
	return OrderAccess{
		Create:  rbac.HasPerm(user, rbac.OvertimeOrderCreate),
		Approve: rbac.HasPerm(user, rbac.OvertimeOrderApprove),
		HRStep:  rbac.HasPerm(user, rbac.OvertimeHrStepApprove),
		Read:    rbac.HasPerm(user, rbac.OvertimeRead),
		ActAs:   user.Act != nil,
	}
}

// anyListRight is the RequireAnyPerm of GET /orders and GET /orders/{id}: create, approve, or read.
func (a OrderAccess) anyListRight() bool { return a.Create || a.Approve || a.Read }

// stepKeys are the queue keys that the caller holds. A step row stores one of them as its permission key.
func (a OrderAccess) stepKeys() []string {
	keys := []string{}
	if a.Approve {
		keys = append(keys, rbac.OvertimeOrderApprove)
	}
	if a.HRStep {
		keys = append(keys, rbac.OvertimeHrStepApprove)
	}
	return keys
}

// ownCursor is the position of the own list: the last row of the previous page (sort_rank, window_start, id).
type ownCursor struct {
	Rank  int32     `json:"r"`
	Start time.Time `json:"s"`
	ID    string    `json:"i"`
}

func encodeOwnCursor(c ownCursor) string {
	raw, _ := json.Marshal(c) // a struct of plain fields always encodes
	return base64.RawURLEncoding.EncodeToString(raw)
}

// decodeOwnCursor reads the opaque cursor. An empty value is the first page. A value the server did not write is 422.
func decodeOwnCursor(s string) (ownCursor, error) {
	if s == "" {
		return ownCursor{}, nil
	}
	bad := fieldIssue("cursor", "Kursor tidak valid")
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return ownCursor{}, bad
	}
	var c ownCursor
	if err := json.Unmarshal(raw, &c); err != nil || c.ID == "" || c.Start.IsZero() || c.Rank < 0 || c.Rank > 1 {
		return ownCursor{}, bad
	}
	return c, nil
}

// zoneIndex maps (employee, work date) to the IANA zone of the work location on that date (amendment A1).
type zoneIndex map[string]string

func zoneKey(employeeID string, date time.Time) string {
	return employeeID + "|" + date.Format(time.DateOnly)
}

func (z zoneIndex) put(employeeID string, date time.Time, zone string) {
	z[zoneKey(employeeID, date)] = zone
}

// of returns the zone, UTC for an employee with no location on the date (the rule of the order service).
func (z zoneIndex) of(employeeID string, date time.Time) string {
	if zone, ok := z[zoneKey(employeeID, date)]; ok && zone != "" {
		return zone
	}
	return "UTC"
}

// pageWindow returns the LIMIT and the OFFSET of a page. The spec bounds take (1 to 100), so int32 holds the limit. The
// offset is int64: page 67108865 with take 64 gives 4294967296, which an int32 turns into 0 (tobo-r1-s32-F1).
func pageWindow(page, take int) (limit int32, offset int64) {
	return int32(take), pageOffset(page, take) //nolint:gosec // take is bounded by the spec
}

// pageOffset is the row offset of a 1-based page. A page so far out that the product overflows int64 gets the largest
// offset: the page is empty, and it is not the first page by wrap-around (tobo-r2-r2-s12-F1).
func pageOffset(page, take int) int64 {
	if page < 1 || take < 1 {
		return 0
	}
	if int64(page-1) > math.MaxInt64/int64(take) {
		return math.MaxInt64
	}
	return int64(page-1) * int64(take)
}
