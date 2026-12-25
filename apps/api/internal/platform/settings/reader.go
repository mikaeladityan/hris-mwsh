package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
)

// ErrNoValue means that no level has a version that covers the business date (BR7). The reader never
// answers with a value from code. The caller decides what a missing value means.
var ErrNoValue = errors.New("settings: no value")

// Subject names the scope rows that one read is for. An empty field skips its level. SubjectOf fills
// the fields from the effective assignment of an employee (BR26).
type Subject struct {
	EmployeeID     string
	CompanyID      string
	LocationID     string
	DivisionID     string
	PositionID     string
	EmployeeTypeID string
	// LeaveTypeID is the second subject of a time off read: the leave type item. It ranks below the
	// employee and above the employee type (settings/delta-time-off.md §2).
	LeaveTypeID string
}

// Resolved is the answer of one read: the value and the id of the version that gave it (BR7). A
// feature record stores the version id next to the value, so it keeps the value it used.
type Resolved struct {
	Value     json.RawMessage
	VersionID string
}

// Reader resolves parameter values (BR5 to BR7). One Reader serves the whole process: it keeps a cache
// of the versions of each key that it read and of the division tree (ADR 0036 §4, D10). Before each
// read it reads the one-row counter settings_revision. A changed counter drops the whole cache, so a
// committed change reaches the next read (BR34) with no message bus that could lose a message.
type Reader struct {
	mu    sync.Mutex
	cache cache
}

// NewReader returns a reader with an empty cache.
func NewReader() *Reader { return &Reader{} }

// tag identifies one state of settings_revision. The writer id separates a revision number that a
// rolled-back transaction held from the same number of a later commit.
type tag struct {
	revision int64
	writer   string
}

// versionIndex holds the live versions of one key by scope key ("global", "division:<id>", ...).
type versionIndex map[string][]version

type version struct {
	id    string
	value json.RawMessage
	from  int64
	to    int64 // exclusive end; noEnd when open-ended
}

const noEnd = int64(1<<63 - 1)

func (v version) covers(day int64) bool { return v.from <= day && day < v.to }

type division struct {
	parent  string
	deleted bool
}

// cache is always replaced, never changed in place, once a reader holds it: a published index and
// tree are read-only. Only the maps below are written, and only under Reader.mu.
type cache struct {
	tag       tag
	valid     bool
	keys      map[string]versionIndex
	divisions map[string]division
}

// Resolve returns the value of key for the subject on the business date. The date is the local date of
// the caller's transaction (Q12); only its year, month, and day count. The most specific level with a
// covering version wins (BR5). At the division level the nearest ancestor division stands in for a
// division without its own version (BR6). With no covering version the error is ErrNoValue (BR7).
// db may be a pool or the caller's transaction.
func (r *Reader) Resolve(ctx context.Context, db store.DBTX, key Key, subject Subject, businessDate time.Time) (Resolved, error) {
	q := store.New(db)
	t, err := readTag(ctx, q)
	if err != nil {
		return Resolved{}, err
	}
	return r.resolveAt(ctx, q, t, key, subject, businessDate)
}

// Request is one lookup of ResolveMany.
type Request struct {
	Key     Key
	Subject Subject
}

// ResolveMany answers many lookups for one business date under one read of settings_revision (D09), so a list of
// rows does not read the counter once per value. Result i belongs to request i. A request with no covering version
// (ErrNoValue, BR7) gets a zero Resolved whose Value is nil; any other error ends the call.
func (r *Reader) ResolveMany(ctx context.Context, db store.DBTX, requests []Request, businessDate time.Time) ([]Resolved, error) {
	q := store.New(db)
	t, err := readTag(ctx, q)
	if err != nil {
		return nil, err
	}
	out := make([]Resolved, len(requests))
	for i, req := range requests {
		got, err := r.resolveAt(ctx, q, t, req.Key, req.Subject, businessDate)
		if errors.Is(err, ErrNoValue) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out[i] = got
	}
	return out, nil
}

// readTag reads the one-row counter settings_revision.
func readTag(ctx context.Context, q *store.Queries) (tag, error) {
	rev, err := q.ReadSettingsRevision(ctx)
	if err != nil {
		return tag{}, fmt.Errorf("settings: read revision: %w", err)
	}
	return tag{revision: rev.Revision, writer: rev.Writer}, nil
}

// resolveAt resolves one lookup under a revision tag that the caller read.
func (r *Reader) resolveAt(ctx context.Context, q *store.Queries, t tag, key Key, subject Subject, businessDate time.Time) (Resolved, error) {
	var err error
	index, divisions := r.snapshot(t, key.String())
	if index == nil {
		if index, err = loadVersions(ctx, q, key); err != nil {
			return Resolved{}, err
		}
		r.storeVersions(t, key.String(), index)
	}
	if subject.DivisionID != "" && divisions == nil {
		if divisions, err = loadDivisions(ctx, q); err != nil {
			return Resolved{}, err
		}
		r.storeDivisions(t, divisions)
	}

	day := dayNumber(businessDate)
	for _, scopeKey := range scopeKeys(subject, divisions) {
		for _, v := range index[scopeKey] {
			if v.covers(day) {
				return Resolved{Value: slices.Clone(v.value), VersionID: v.id}, nil
			}
		}
	}
	return Resolved{}, fmt.Errorf("%w: %s", ErrNoValue, key)
}

// snapshot makes the cache match the tag, and returns what it holds for the key and the division tree.
// A tag that differs from the cached one drops everything, whether it is newer or older: an older
// tag comes from a reader whose snapshot predates a commit, and it must not use newer rows.
func (r *Reader) snapshot(t tag, key string) (versionIndex, map[string]division) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.cache.valid || r.cache.tag != t {
		r.cache = cache{tag: t, valid: true, keys: map[string]versionIndex{}}
	}
	return r.cache.keys[key], r.cache.divisions
}

// storeVersions keeps rows that were read under tag t. When the cache moved on meanwhile, the rows
// may predate or postdate its state, so they serve this read only.
func (r *Reader) storeVersions(t tag, key string, index versionIndex) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cache.valid && r.cache.tag == t {
		r.cache.keys[key] = index
	}
}

func (r *Reader) storeDivisions(t tag, divisions map[string]division) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cache.valid && r.cache.tag == t {
		r.cache.divisions = divisions
	}
}

// loadVersions reads every live version of the key. It returns a non-nil index, so "no version" is a
// cached answer too.
func loadVersions(ctx context.Context, q *store.Queries, key Key) (versionIndex, error) {
	rows, err := q.ListSettingVersions(ctx, key.String())
	if err != nil {
		return nil, fmt.Errorf("settings: read versions of %s: %w", key, err)
	}
	index := versionIndex{}
	for _, row := range rows {
		v := version{id: row.ID, value: row.Value, from: dateNumber(row.EffectiveFrom), to: noEnd}
		if row.EffectiveTo.Valid {
			v.to = dateNumber(row.EffectiveTo)
		}
		index[row.ScopeKey.String] = append(index[row.ScopeKey.String], v)
	}
	return index, nil
}

func loadDivisions(ctx context.Context, q *store.Queries) (map[string]division, error) {
	rows, err := q.ListSettingDivisions(ctx)
	if err != nil {
		return nil, fmt.Errorf("settings: read divisions: %w", err)
	}
	tree := make(map[string]division, len(rows))
	for _, row := range rows {
		tree[row.ID] = division{parent: row.ParentID.String, deleted: row.Deleted}
	}
	return tree, nil
}

// scopeKeys lists the scope keys to try, most specific first (BR5). The division level lists the
// subject's division and then each ancestor, nearest first (BR6). A deleted division has no version of
// its own, but the chain goes on through it. A division that the tree lacks adds no level; a new
// division raises the revision, so the tree is not stale.
func scopeKeys(s Subject, divisions map[string]division) []string {
	keys := make([]string, 0, 8)
	add := func(level ScopeLevel, id string) {
		if id != "" {
			keys = append(keys, string(level)+":"+id)
		}
	}
	add(LevelEmployee, s.EmployeeID)
	add(LevelLeaveType, s.LeaveTypeID)
	add(LevelEmployeeType, s.EmployeeTypeID)
	add(LevelPosition, s.PositionID)
	seen := map[string]bool{}
	for id := s.DivisionID; id != "" && !seen[id]; {
		seen[id] = true
		node, ok := divisions[id]
		if !ok {
			break
		}
		if !node.deleted {
			add(LevelDivision, id)
		}
		id = node.parent
	}
	add(LevelLocation, s.LocationID)
	add(LevelCompany, s.CompanyID)
	return append(keys, string(LevelGlobal))
}

// dayNumber counts the days from 1970-01-01 of the calendar date of t, in the zone of t.
func dayNumber(t time.Time) int64 {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400
}

func dateNumber(d pgtype.Date) int64 { return dayNumber(d.Time) }
