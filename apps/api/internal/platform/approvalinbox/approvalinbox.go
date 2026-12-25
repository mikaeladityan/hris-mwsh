// Package approvalinbox is the port between the shared approval queue (Antrean Persetujuan) and the modules that
// own items the queue lists but does not store. Today the only source is the overtime order (kind OVERTIME_ORDER).
// The permohonan module owns the queue. It calls only these interfaces, so no module imports another (A02, A03,
// A08). internal/app registers each source in a Registry. A missing source means no items of that kind.
//
// Design: docs/modules/settings/delta-time-off.md → platform/approvalinbox, docs/modules/permohonan/flow.md.
package approvalinbox

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"sync"
	"time"

	dbstore "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
)

// DBTX is a pool or the caller's transaction. The caller owns the transaction.
type DBTX = dbstore.DBTX

// Errors of the registry.
var (
	// ErrEmptyKind means a source is nil or its Kind is empty.
	ErrEmptyKind = errors.New("approvalinbox: a source needs a non-empty kind")
	// ErrDuplicateKind means a second source has the kind of one that is registered.
	ErrDuplicateKind = errors.New("approvalinbox: a source with this kind is already registered")
)

// Caller is the account that reads or decides in the queue. The source applies the company access list and the
// step rules of its own module to it. The queue builds it from the request user, never from the request body.
type Caller struct {
	AccountID  string
	EmployeeID string
	// Permissions holds the permission keys of the caller. A source cuts its rows by its own keys.
	Permissions []string
	// AllCompanies is true when the caller covers every company. Otherwise CompanyIDs is the access list.
	AllCompanies bool
	CompanyIDs   []string
}

// Position is the place of an item in the total order of the queue: SubmittedAt descending, then Source, then ID.
type Position struct {
	SubmittedAt time.Time
	Source      string
	ID          string
}

// Precedes reports whether p comes before o in the queue order. A position never precedes itself.
func (p Position) Precedes(o Position) bool {
	if !p.SubmittedAt.Equal(o.SubmittedAt) {
		return p.SubmittedAt.After(o.SubmittedAt)
	}
	if p.Source != o.Source {
		return p.Source < o.Source
	}
	return p.ID < o.ID
}

// Item is one row of the waiting list.
type Item struct {
	Kind        string
	ID          string
	Reference   string
	EmployeeID  string
	Title       string
	SubmittedAt time.Time
	// DueAt is the due time of the current step. It is nil when the step has none.
	DueAt *time.Time
}

// Position returns the place of the item in the queue order.
func (i Item) Position() Position {
	return Position{SubmittedAt: i.SubmittedAt, Source: i.Kind, ID: i.ID}
}

// Detail is one item with the text of the request.
type Detail struct {
	Item   Item
	Reason string
	// StepOrder is the active step. A client sends it back as Decision.StepOrder. When the Atasan step is
	// skipped, the active step of HR is not 1.
	StepOrder int
	// Order holds the fields of an overtime order item. It is nil for a source of another kind.
	Order *OrderFields
}

// OrderFields are the fields of an overtime order item that the queue detail shows. The source computes every one of
// them, CanDecide included, from the caller and the stored order (S10). The values are the wire values of the module
// overtime (status, day type, compensation, step kind, step status).
type OrderFields struct {
	EmployeeName  string
	CreatedByName string
	Status        string
	DayType       string
	Compensation  string
	// TimeZone is the IANA zone of the work location of the employee on the work date.
	TimeZone    string
	WindowStart time.Time
	WindowEnd   time.Time
	// CurrentStepOrder is nil when no step waits.
	CurrentStepOrder *int
	Steps            []OrderStep
	// CanDecide is true when the caller may decide the current step now.
	CanDecide bool
}

// OrderStep is one approval step of an order, in step order.
type OrderStep struct {
	StepOrder    int
	ApproverKind string
	ApproverName *string
	Status       string
	DecidedAt    *time.Time
	Note         *string
	// DueAt is set only for the step that waits.
	DueAt *time.Time
}

// Decision is what an approver sends for one step.
type Decision struct {
	// Approve is true for an approval and false for a rejection.
	Approve bool
	Reason  string
	// StepOrder is the step the approver saw. A source answers a conflict when the current step differs.
	StepOrder int
	// IdempotencyKey is the command key of the call (S11).
	IdempotencyKey string
}

// Source lists and decides the items of one kind for the queue.
type Source interface {
	// Kind names the kind of item, for example OVERTIME_ORDER. It never changes.
	Kind() string
	// ListWaiting returns the first limit items strictly after `after` in the queue order. `after` is nil for the
	// first page. The queue refuses limit above 1,000 before it calls a source.
	ListWaiting(ctx context.Context, d DBTX, caller Caller, after *Position, limit int) ([]Item, error)
	// CountWaiting returns the number of items that wait for the caller.
	CountWaiting(ctx context.Context, d DBTX, caller Caller) (int, error)
	// Get returns one item. An item out of scope gives the same error as a missing item.
	Get(ctx context.Context, d DBTX, caller Caller, id string) (Detail, error)
	// Decide records one decision inside the transaction tx of the queue handler. It returns the item as the caller
	// reads it after the decision. A replay of the same key returns the current item.
	Decide(ctx context.Context, tx DBTX, caller Caller, id string, in Decision) (Detail, error)
}

// Registry holds the sources of the queue. The zero value is not usable; call NewRegistry.
// An empty registry is valid: the queue then shows only its own rows.
type Registry struct {
	mu      sync.RWMutex
	sources map[string]Source
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{sources: map[string]Source{}}
}

// Register adds a source. It refuses a nil source, an empty kind, and a kind that is already registered.
func (r *Registry) Register(s Source) error {
	if isNil(s) || s.Kind() == "" {
		return ErrEmptyKind
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.sources[s.Kind()]; ok {
		return fmt.Errorf("%w: %s", ErrDuplicateKind, s.Kind())
	}
	r.sources[s.Kind()] = s
	return nil
}

// isNil reports a nil interface or an interface that holds a nil pointer.
func isNil(s Source) bool {
	if s == nil {
		return true
	}
	v := reflect.ValueOf(s)
	return v.Kind() == reflect.Pointer && v.IsNil()
}

// Source returns the source of a kind.
func (r *Registry) Source(kind string) (Source, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	s, ok := r.sources[kind]
	return s, ok
}

// Sources returns every source, sorted by kind.
func (r *Registry) Sources() []Source {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Source, 0, len(r.sources))
	for _, s := range r.sources {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Kind() < out[j].Kind() })
	return out
}
