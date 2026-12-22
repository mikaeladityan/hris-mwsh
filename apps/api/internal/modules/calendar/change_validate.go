package calendar

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// The four actions of a change item (BR4, BR26).
const (
	ActionAdd    = "ADD"
	ActionMove   = "MOVE"
	ActionRemove = "REMOVE"
	ActionChange = "CHANGE"
)

// The effects of an entry (BR2, BR28). The database enum `calendar_effect` has the same values.
const (
	effectOff  = "OFF"
	effectWork = "WORK"
	effectHalf = "HALF"
)

// Limits of a request (BR22, api.md endpoint 9; the contract has the same bounds).
const (
	maxChangeItems = 100
	maxReasonRunes = 500
	maxNameRunes   = 100
	maxKeyLength   = 64
	maxTypeIDs     = 50
	allTypesScope  = "*"
)

// ChangeItemInput is one item of a submit as the caller sends it (api.md endpoint 9). A nil pointer is an omitted
// field. EmployeeTypeIDs is empty when omitted: an empty list of an ADD means every type, and an empty list of a
// CHANGE means that the item does not change the types (the item row keeps no difference between the two).
type ChangeItemInput struct {
	Action          string
	EntryID         *string
	EntryDate       *time.Time
	Effect          *string
	DayTypeID       *string
	Name            *string
	WorkFrom        *string
	WorkUntil       *string
	EmployeeTypeIDs []string
}

// changeItem is a validated item with trimmed text and a sorted, unique list of employee types. An empty string is
// an absent field. The json tags give the canonical form that the request hash covers (S11).
type changeItem struct {
	Action        string   `json:"action"`
	EntryID       string   `json:"entry_id"`
	EntryDate     string   `json:"entry_date"`
	Effect        string   `json:"effect"`
	DayTypeID     string   `json:"day_type_id"`
	Name          string   `json:"name"`
	WorkFrom      string   `json:"work_from"`
	WorkUntil     string   `json:"work_until"`
	EmployeeTypes []string `json:"employee_type_ids"`
}

// date is the day of the item. It must only be called when EntryDate is set.
func (c changeItem) date() time.Time {
	d, _ := time.Parse(time.DateOnly, c.EntryDate)
	return d
}

// itemIssue is a 422 for one field of one item.
func itemIssue(index int, field, message string) error {
	return httpx.Validation("Validasi gagal", []httpx.Issue{{Code: "custom", Path: []any{"items", index, field}, Message: message}})
}

// fieldIssue is a 422 for a field of the request body.
func fieldIssue(field, message string) error {
	return httpx.Validation("Validasi gagal", []httpx.Issue{{Code: "custom", Path: []any{field}, Message: message}})
}

// The rule of a field for an action (BR38): required, forbidden, or optional.
const (
	fieldRequired  = 'R'
	fieldForbidden = 'F'
	fieldOptional  = 'O'
)

// itemRules is the table of api.md endpoint 9. The times are not in it: BR28 and the CHANGE rule check them.
var itemRules = map[string]map[string]byte{
	ActionAdd: {
		"entry_id": fieldForbidden, "entry_date": fieldRequired, "effect": fieldRequired, "day_type_id": fieldRequired,
		"name": fieldRequired, "employee_type_ids": fieldOptional,
	},
	ActionChange: {
		"entry_id": fieldRequired, "entry_date": fieldForbidden, "effect": fieldOptional, "day_type_id": fieldOptional,
		"name": fieldOptional, "employee_type_ids": fieldOptional,
	},
	ActionMove: {
		"entry_id": fieldRequired, "entry_date": fieldRequired, "effect": fieldForbidden, "day_type_id": fieldForbidden,
		"name": fieldForbidden, "employee_type_ids": fieldForbidden,
	},
	ActionRemove: {
		"entry_id": fieldRequired, "entry_date": fieldForbidden, "effect": fieldForbidden, "day_type_id": fieldForbidden,
		"name": fieldForbidden, "employee_type_ids": fieldForbidden,
	},
}

// itemFieldOrder is the order in which the rules are checked, so the first issue is the same on every run.
var itemFieldOrder = []string{"entry_id", "entry_date", "effect", "day_type_id", "name", "employee_type_ids"}

// validateItems checks the shape of every item without reading the database: the count (BR22), the fields of each
// action (BR38), the effect and its times (BR28), the text bounds, and a second item on the same entry.
func validateItems(items []ChangeItemInput) ([]changeItem, error) {
	if len(items) < 1 || len(items) > maxChangeItems {
		return nil, fieldIssue("items", fmt.Sprintf("Permintaan harus berisi 1 sampai %d item", maxChangeItems))
	}
	out := make([]changeItem, 0, len(items))
	seenEntry := map[string]int{}
	for i, in := range items {
		item, err := validateItem(i, in)
		if err != nil {
			return nil, err
		}
		if item.EntryID != "" {
			if first, dup := seenEntry[item.EntryID]; dup {
				return nil, itemIssue(i, "entry_id", fmt.Sprintf("Entri ini sudah ada di item %d", first+1))
			}
			seenEntry[item.EntryID] = i
		}
		out = append(out, item)
	}
	return out, nil
}

func validateItem(i int, in ChangeItemInput) (changeItem, error) {
	rules, ok := itemRules[in.Action]
	if !ok {
		return changeItem{}, itemIssue(i, "action", "Aksi harus ADD, MOVE, REMOVE, atau CHANGE")
	}
	present := map[string]bool{
		"entry_id": in.EntryID != nil, "entry_date": in.EntryDate != nil, "effect": in.Effect != nil,
		"day_type_id": in.DayTypeID != nil, "name": in.Name != nil, "employee_type_ids": len(in.EmployeeTypeIDs) > 0,
	}
	for _, field := range itemFieldOrder {
		switch {
		case rules[field] == fieldRequired && !present[field]:
			return changeItem{}, itemIssue(i, field, fmt.Sprintf("Wajib diisi untuk aksi %s", in.Action))
		case rules[field] == fieldForbidden && present[field]:
			return changeItem{}, itemIssue(i, field, fmt.Sprintf("Tidak boleh diisi untuk aksi %s", in.Action))
		}
	}

	item := changeItem{Action: in.Action}
	if in.EntryID != nil {
		item.EntryID = strings.TrimSpace(*in.EntryID)
		if item.EntryID == "" {
			return changeItem{}, itemIssue(i, "entry_id", "Wajib diisi")
		}
	}
	if in.EntryDate != nil {
		item.EntryDate = civilDate(*in.EntryDate).Format(time.DateOnly)
	}
	if in.DayTypeID != nil {
		item.DayTypeID = strings.TrimSpace(*in.DayTypeID)
		if item.DayTypeID == "" {
			return changeItem{}, itemIssue(i, "day_type_id", "Wajib diisi")
		}
	}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if n := utf8.RuneCountInString(name); n < 1 || n > maxNameRunes {
			return changeItem{}, itemIssue(i, "name", fmt.Sprintf("Nama harus 1 sampai %d karakter", maxNameRunes))
		}
		item.Name = name
	}
	types, err := cleanTypeIDs(i, in.EmployeeTypeIDs)
	if err != nil {
		return changeItem{}, err
	}
	item.EmployeeTypes = types

	if in.Effect != nil {
		item.Effect = *in.Effect
	}
	if err := checkEffectAndTimes(i, in, &item); err != nil {
		return changeItem{}, err
	}
	if in.Action == ActionChange && item.Effect == "" && item.DayTypeID == "" && item.Name == "" && len(item.EmployeeTypes) == 0 {
		return changeItem{}, itemIssue(i, "effect", "Perubahan harus mengubah efek, tipe hari, nama, atau tipe karyawan")
	}
	return item, nil
}

// checkEffectAndTimes applies BR28: HALF has a work-from time, a work-until time, or both, and from is before
// until; OFF and WORK have no time. A time with no effect is refused (a CHANGE sends times only with its effect;
// ADD and CHANGE are the only actions that can send an effect, and MOVE and REMOVE forbid the times too).
func checkEffectAndTimes(i int, in ChangeItemInput, item *changeItem) error {
	hasTime := in.WorkFrom != nil || in.WorkUntil != nil
	if in.Effect == nil {
		if hasTime {
			return itemIssue(i, "work_from", "Jam hanya boleh diisi bersama efek")
		}
		return nil
	}
	switch item.Effect {
	case effectOff, effectWork:
		if hasTime {
			return itemIssue(i, "work_from", fmt.Sprintf("Efek %s tidak memakai jam", item.Effect))
		}
		return nil
	case effectHalf:
	default:
		return itemIssue(i, "effect", "Efek harus OFF, WORK, atau HALF")
	}
	if !hasTime {
		return itemIssue(i, "work_from", "Efek HALF harus punya jam mulai, jam selesai, atau keduanya")
	}
	if in.WorkFrom != nil {
		if !validClock(*in.WorkFrom) {
			return itemIssue(i, "work_from", "Jam harus berformat HH:MM")
		}
		item.WorkFrom = *in.WorkFrom
	}
	if in.WorkUntil != nil {
		if !validClock(*in.WorkUntil) {
			return itemIssue(i, "work_until", "Jam harus berformat HH:MM")
		}
		item.WorkUntil = *in.WorkUntil
	}
	if item.WorkFrom != "" && item.WorkUntil != "" && item.WorkFrom >= item.WorkUntil {
		return itemIssue(i, "work_until", "Jam selesai harus setelah jam mulai")
	}
	return nil
}

// validClock reports whether s is a local time HH:MM. Two digits each make the text order equal the time order.
func validClock(s string) bool {
	if len(s) != len("15:04") {
		return false
	}
	_, err := time.Parse("15:04", s)
	return err == nil
}

// cleanTypeIDs returns the sorted unique ids. The scope key `*` is not an id; the empty list means every type.
func cleanTypeIDs(i int, ids []string) ([]string, error) {
	if len(ids) > maxTypeIDs {
		return nil, itemIssue(i, "employee_type_ids", fmt.Sprintf("Paling banyak %d tipe karyawan", maxTypeIDs))
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || id == allTypesScope {
			return nil, itemIssue(i, "employee_type_ids", "Tipe karyawan tidak valid")
		}
		out = append(out, id)
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// scopeOf is the scope keys of an item: `*` for an empty list of types.
func scopeOf(types []string) []string {
	if len(types) == 0 {
		return []string{allTypesScope}
	}
	return types
}

// scopesOverlap reports whether two scope lists can apply to one employee type (BR10): either one holds `*`, or
// they share a type.
func scopesOverlap(a, b []string) bool {
	if slices.Contains(a, allTypesScope) || slices.Contains(b, allTypesScope) {
		return true
	}
	for _, key := range a {
		if slices.Contains(b, key) {
			return true
		}
	}
	return false
}

// liveEntry is a live entry of the calendar with its live scope keys.
type liveEntry struct {
	ID     string
	Date   time.Time
	Scopes []string
}

// placement is where an item puts an entry: on a date, for a scope list. Item is the index in the request and
// Entry is the id of the entry that the item moves or changes ("" for an ADD).
type placement struct {
	Item   int
	Entry  string
	Date   time.Time
	Scopes []string
}

// findOverlap applies BR10 to the effective state after the request: the live entries of the calendar on the
// dates of the request, less the entries that a MOVE or REMOVE takes away, with the scopes that a CHANGE gives.
// It returns the first conflict as the index of the item and the date, or ok = false when there is none. The
// final approval repeats the check under the calendar lock (BR10); the submit makes it early so that HR sees it.
func findOverlap(items []changeItem, existing []liveEntry) (item int, date time.Time, ok bool) {
	gone := map[string]bool{}
	scopes := map[string][]string{}
	for _, e := range existing {
		scopes[e.ID] = e.Scopes
	}
	var placed []placement
	for i, it := range items {
		switch it.Action {
		case ActionAdd:
			placed = append(placed, placement{Item: i, Date: it.date(), Scopes: scopeOf(it.EmployeeTypes)})
		case ActionMove:
			gone[it.EntryID] = true
			placed = append(placed, placement{Item: i, Entry: it.EntryID, Date: it.date(), Scopes: scopes[it.EntryID]})
		case ActionRemove:
			gone[it.EntryID] = true
		case ActionChange:
			if len(it.EmployeeTypes) > 0 {
				scopes[it.EntryID] = it.EmployeeTypes
				placed = append(placed, placement{Item: i, Entry: it.EntryID, Date: dateOfEntry(existing, it.EntryID), Scopes: it.EmployeeTypes})
			}
		}
	}
	for _, p := range placed {
		for _, e := range existing {
			if gone[e.ID] || e.ID == p.Entry || !e.Date.Equal(p.Date) {
				continue
			}
			if scopesOverlap(p.Scopes, scopes[e.ID]) {
				return p.Item, p.Date, true
			}
		}
	}
	for a := range placed {
		for b := a + 1; b < len(placed); b++ {
			if placed[a].Date.Equal(placed[b].Date) && scopesOverlap(placed[a].Scopes, placed[b].Scopes) {
				return placed[b].Item, placed[b].Date, true
			}
		}
	}
	return 0, time.Time{}, false
}

func dateOfEntry(existing []liveEntry, id string) time.Time {
	for _, e := range existing {
		if e.ID == id {
			return e.Date
		}
	}
	return time.Time{}
}
