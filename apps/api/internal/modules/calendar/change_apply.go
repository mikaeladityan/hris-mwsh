package calendar

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// constraintLiveScope is the partial unique index of BR10 (migration 00015). It is the last guard under the
// service check of the apply.
const constraintLiveScope = "calendar_entry_scopes_live_key"

// touchedDates returns every date that an item touches (BR8, BR39): the date of an ADD, the old and the new date
// of a MOVE, and the entry date of a CHANGE or a REMOVE.
func touchedDates(items []store.ListChangeItemsForApplyRow) []time.Time {
	var out []time.Time
	for _, it := range items {
		if it.EntryDate.Valid {
			out = append(out, dayOf(it.EntryDate))
		}
		if it.OldDate.Valid {
			out = append(out, dayOf(it.OldDate))
		}
	}
	return out
}

// firstBegun returns the first touched date that has begun (date <= begun), and whether there is one.
func firstBegun(items []store.ListChangeItemsForApplyRow, begun time.Time) (time.Time, bool) {
	for _, d := range touchedDates(items) {
		if !d.After(begun) {
			return d, true
		}
	}
	return time.Time{}, false
}

// itemConflict is the 409 CONFLICT of an apply that cannot hold (BR9, BR10). The number is the 1-based item.
func itemConflict(seq int, reason string) *httpx.AppError {
	return httpx.Conflict(fmt.Sprintf("Item %d bertabrakan: %s", seq, reason), codeConflict, nil)
}

// plannedEntry is one new entry that an item creates.
type plannedEntry struct {
	seq    int
	params store.InsertEntryParams
	scopes []string
}

// applyChange writes the items of an approved request in the transaction of the final approval (BR9, BR35, BR38).
// The caller holds the calendar lock, so the state that this function reads stays the same until the commit. It
// repeats the BR10 check on that state. Any failure returns an error and the caller rolls the whole decision back:
// a part of the items is never applied.
//
// Order: every old entry is cancelled first (MOVE, REMOVE, CHANGE), then every new entry is inserted. A date that
// one item frees and another item takes is therefore not a conflict.
func (s *Service) applyChange(ctx context.Context, q *store.Queries, changeID, calendarID string, origin store.CalendarChangeOrigin, items []store.ListChangeItemsForApplyRow) error {
	plain := make([]changeItem, len(items))
	var dates []pgtype.Date
	var entryIDs []string
	for i, it := range items {
		plain[i] = changeItem{Action: string(it.Action), EntryID: it.EntryID.String, EmployeeTypes: it.EmployeeTypeIds}
		if it.EntryDate.Valid {
			plain[i].EntryDate = dayOf(it.EntryDate).Format(time.DateOnly)
			dates = append(dates, dateArg(dayOf(it.EntryDate)))
		}
		if it.OldDate.Valid {
			dates = append(dates, dateArg(dayOf(it.OldDate)))
		}
		if it.EntryID.Valid {
			entryIDs = append(entryIDs, it.EntryID.String)
		}
	}

	rows, err := q.ListLiveEntryScopes(ctx, store.ListLiveEntryScopesParams{CalendarID: calendarID, Dates: dates, EntryIds: entryIDs})
	if err != nil {
		return fmt.Errorf("list live entries of the request: %w", err)
	}
	live := groupEntries(rows)
	liveScopes := map[string][]string{}
	for _, e := range live {
		liveScopes[e.ID] = e.Scopes
	}
	for i, it := range items {
		if !it.EntryID.Valid {
			continue
		}
		if _, ok := liveScopes[it.EntryID.String]; !ok || it.OldCalendarID.String != calendarID {
			return itemConflict(i+1, "entri sudah dibatalkan atau diganti oleh perubahan lain")
		}
	}
	if item, date, found := findOverlap(plain, live); found {
		return itemConflict(item+1, fmt.Sprintf("tanggal %s sudah punya entri untuk tipe karyawan yang sama", date.Format(time.DateOnly)))
	}

	now := pgtype.Timestamptz{Time: s.now(), Valid: true}
	for i, it := range items {
		if !it.EntryID.Valid {
			continue
		}
		n, err := q.CancelEntry(ctx, store.CancelEntryParams{
			ChangeID: pgtype.Text{String: changeID, Valid: true}, CancelledAt: now, ID: it.EntryID.String, CalendarID: calendarID,
		})
		if err != nil {
			return fmt.Errorf("cancel entry %s: %w", it.EntryID.String, err)
		}
		if n != 1 {
			return itemConflict(i+1, "entri sudah dibatalkan atau diganti oleh perubahan lain")
		}
		if err := q.EndEntryScopes(ctx, it.EntryID.String); err != nil {
			return fmt.Errorf("end scopes of entry %s: %w", it.EntryID.String, err)
		}
	}

	for _, p := range planEntries(changeID, calendarID, origin, items, liveScopes) {
		id, err := q.InsertEntry(ctx, p.params)
		if err != nil {
			if pgConstraint(err) == constraintLiveScope {
				return itemConflict(p.seq, "tanggal sudah punya entri untuk tipe karyawan yang sama")
			}
			return fmt.Errorf("insert entry of item %d: %w", p.seq, err)
		}
		err = q.InsertEntryScopes(ctx, store.InsertEntryScopesParams{EntryID: id, CalendarID: calendarID, EntryDate: p.params.EntryDate, ScopeKeys: p.scopes})
		if err != nil {
			if pgConstraint(err) == constraintLiveScope {
				return itemConflict(p.seq, "tanggal sudah punya entri untuk tipe karyawan yang sama")
			}
			return fmt.Errorf("insert scopes of item %d: %w", p.seq, err)
		}
	}
	return nil
}

// planEntries turns the items into the new entries (BR35, BR38). It is pure: no I/O.
//
//   - ADD: a new entry of the origin MANUAL with no source value. A SYNC request writes the origin SOURCE with the
//     source date, the item name, and the source kind of the day type.
//   - MOVE: a new entry on the new date that keeps every attribute, the scopes, and the source values of the old
//     entry. It links to the old entry and has the origin MANUAL.
//   - CHANGE: a new entry on the same date with the changed attributes. It links to the old entry. A MANUAL request
//     keeps the source values and the origin MANUAL; a SYNC request writes the origin SOURCE with the new source
//     name (the name of the item) and the source date and kind of the old entry.
//   - REMOVE: no new entry; the old entry is cancelled by the caller.
//
// A CHANGE with no employee types keeps the live scopes of the old entry.
func planEntries(changeID, calendarID string, origin store.CalendarChangeOrigin, items []store.ListChangeItemsForApplyRow, liveScopes map[string][]string) []plannedEntry {
	var out []plannedEntry
	for _, it := range items {
		p := store.InsertEntryParams{CalendarID: calendarID, CreatedByChangeID: changeID, Origin: store.CalendarEntryOriginMANUAL}
		var scopes []string
		switch it.Action {
		case store.CalendarChangeActionADD:
			p.EntryDate = it.EntryDate
			p.Effect = it.Effect.CalendarEffect
			p.WorkFrom, p.WorkUntil = it.WorkFrom, it.WorkUntil
			p.DayTypeID, p.Name = it.DayTypeID.String, it.Name.String
			if origin == store.CalendarChangeOriginSYNC {
				// The source drives the entry: it is a SOURCE entry with the source values (BR35, C-AC38).
				p.Origin = store.CalendarEntryOriginSOURCE
				p.SourceDate, p.SourceName, p.SourceDayKind = it.EntryDate, it.Name, sourceKindOfDayType(it.DayTypeCode.String)
			}
			scopes = scopeOf(it.EmployeeTypeIds)
		case store.CalendarChangeActionMOVE:
			p.EntryDate = it.EntryDate
			copyAttributes(&p, it)
			copySource(&p, it)
			p.MovedFromEntryID = it.EntryID
			scopes = liveScopes[it.EntryID.String]
		case store.CalendarChangeActionCHANGE:
			p.EntryDate = it.OldDate
			copyAttributes(&p, it)
			if it.Effect.Valid {
				p.Effect, p.WorkFrom, p.WorkUntil = it.Effect.CalendarEffect, it.WorkFrom, it.WorkUntil
			}
			if it.DayTypeID.Valid {
				p.DayTypeID = it.DayTypeID.String
			}
			if it.Name.Valid {
				p.Name = it.Name.String
			}
			copySource(&p, it)
			if origin == store.CalendarChangeOriginSYNC {
				p.Origin = store.CalendarEntryOriginSOURCE
				if !p.SourceDate.Valid {
					p.SourceDate = it.OldDate
				}
				if it.Name.Valid {
					p.SourceName = it.Name
				}
				if kind := sourceKindOfDayType(it.DayTypeCode.String); kind.Valid {
					p.SourceDayKind = kind
				}
			}
			p.ReplacesEntryID = it.EntryID
			scopes = liveScopes[it.EntryID.String]
			if len(it.EmployeeTypeIds) > 0 {
				scopes = it.EmployeeTypeIds
			}
		default:
			continue
		}
		out = append(out, plannedEntry{seq: int(it.Seq), params: p, scopes: scopes})
	}
	return out
}

// sourceKindOfDayType is the source kind that a day type code stands for (BR23). Another code has no source kind.
func sourceKindOfDayType(code string) store.NullCalendarSourceDayKind {
	switch code {
	case dayTypeNational:
		return store.NullCalendarSourceDayKind{CalendarSourceDayKind: store.CalendarSourceDayKindNATIONALHOLIDAY, Valid: true}
	case dayTypeCollective:
		return store.NullCalendarSourceDayKind{CalendarSourceDayKind: store.CalendarSourceDayKindCOLLECTIVELEAVE, Valid: true}
	}
	return store.NullCalendarSourceDayKind{}
}

// copyAttributes sets the effect, times, day type, and name of the old entry on the new entry.
func copyAttributes(p *store.InsertEntryParams, it store.ListChangeItemsForApplyRow) {
	p.Effect = it.OldEffect.CalendarEffect
	p.WorkFrom, p.WorkUntil = it.OldWorkFrom, it.OldWorkUntil
	p.DayTypeID, p.Name = it.OldDayTypeID.String, it.OldName.String
}

// copySource sets the source values of the old entry on the new entry (BR26, BR35).
func copySource(p *store.InsertEntryParams, it store.ListChangeItemsForApplyRow) {
	p.SourceDate, p.SourceName, p.SourceDayKind = it.OldSourceDate, it.OldSourceName, it.OldSourceDayKind
}
