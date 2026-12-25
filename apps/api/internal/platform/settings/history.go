package settings

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
)

// Change is one value of a key and the first date it holds.
type Change struct {
	From  time.Time
	Value json.RawMessage
}

// GlobalHistory returns the global-level versions of the key that hold on at least one date from from to to, in order of
// their start date. It reads the versions once, so a caller that needs the value on many dates does not read for each
// date (D09). The first change has a start date on or before from when a version covers from. A key without a global
// version gives an empty list. A key that has no other level, such as leave.annual.period_months, uses this read.
func (r *Reader) GlobalHistory(ctx context.Context, db store.DBTX, key Key, from, to time.Time) ([]Change, error) {
	q := store.New(db)
	rev, err := q.ReadSettingsRevision(ctx)
	if err != nil {
		return nil, err
	}
	t := tag{revision: rev.Revision, writer: rev.Writer}
	index, _ := r.snapshot(t, key.String())
	if index == nil {
		if index, err = loadVersions(ctx, q, key); err != nil {
			return nil, err
		}
		r.storeVersions(t, key.String(), index)
	}
	fromDay, toDay := dayNumber(from), dayNumber(to)
	var out []Change
	for _, v := range index[string(LevelGlobal)] {
		if v.to <= fromDay || v.from > toDay {
			continue
		}
		out = append(out, Change{From: time.Unix(v.from*86400, 0).UTC(), Value: slices.Clone(v.value)})
	}
	slices.SortFunc(out, func(a, b Change) int { return a.From.Compare(b.From) })
	return out, nil
}
