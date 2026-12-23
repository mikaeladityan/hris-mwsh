package calendar

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// Source day kinds (the enum calendar_source_day_kind). The day type codes that they map to are not here: they are
// the Settings parameter calendar.source_day_types (BR23, BR21).
const (
	SourceKindNational   = "NATIONAL_HOLIDAY"
	SourceKindCollective = "COLLECTIVE_LEAVE"
)

// sourceDayTypeCodes reads the Settings parameter that maps a source kind to a day type code (BR23). A parameter with
// no value gives an empty map.
func (s *Service) sourceDayTypeCodes(ctx context.Context) (map[string]string, error) {
	reader := settings.NewReader()
	if s.source != nil && s.source.reader != nil {
		reader = s.source.reader
	}
	got, err := reader.Resolve(ctx, s.pool, hrsettings.KeyCalendarSourceDayTypes, settings.Subject{}, s.businessToday())
	if errors.Is(err, settings.ErrNoValue) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", hrsettings.KeyCalendarSourceDayTypes, err)
	}
	codes := map[string]string{}
	if err := json.Unmarshal(got.Value, &codes); err != nil {
		return nil, fmt.Errorf("read %s: %w", hrsettings.KeyCalendarSourceDayTypes, err)
	}
	// Two kinds on one code would make the kind of an entry depend on the map order. Fail closed (BR23).
	seen := map[string]string{}
	for kind, code := range codes {
		if code == "" {
			continue
		}
		if other, dup := seen[code]; dup {
			return nil, syncFail(SyncCodeDayTypeMissing, "the kinds %s and %s map to the same day type code", other, kind)
		}
		seen[code] = kind
	}
	return codes, nil
}

// sourceKindsByDayTypeCode is the inverse of the map: a day type code to the source kind that it stands for. A code
// that no kind maps to is not in it.
func (s *Service) sourceKindsByDayTypeCode(ctx context.Context) (map[string]string, error) {
	codes, err := s.sourceDayTypeCodes(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(codes))
	for kind, code := range codes {
		if code != "" {
			out[code] = kind
		}
	}
	return out, nil
}

// syncDayTypes reads the ids of the day types that the two kinds map to. A kind with no code, or a code that is no
// active day type, fails the run (BR23).
func (s *Service) syncDayTypes(ctx context.Context, q *store.Queries) (map[string]string, error) {
	codes, err := s.sourceDayTypeCodes(ctx)
	if err != nil {
		return nil, err
	}
	kinds := []string{SourceKindNational, SourceKindCollective}
	want := make([]string, 0, len(kinds))
	for _, kind := range kinds {
		if codes[kind] == "" {
			return nil, syncFail(SyncCodeDayTypeMissing, "no day type code is mapped to %s", kind)
		}
		want = append(want, codes[kind])
	}
	rows, err := q.ListDayTypeIDsByCode(ctx, want)
	if err != nil {
		return nil, fmt.Errorf("list day types: %w", err)
	}
	byCode := map[string]string{}
	for _, r := range rows {
		byCode[r.Code] = r.ID
	}
	out := map[string]string{}
	for _, kind := range kinds {
		id := byCode[codes[kind]]
		if id == "" {
			return nil, syncFail(SyncCodeDayTypeMissing, "no active day type for %s", kind)
		}
		out[kind] = id
	}
	return out, nil
}

// sourceKindOfDayType is the source kind that a day type code stands for (BR23). Another code has no source kind.
func sourceKindOfDayType(kindOf map[string]string, code string) store.NullCalendarSourceDayKind {
	switch kindOf[code] {
	case SourceKindNational:
		return store.NullCalendarSourceDayKind{CalendarSourceDayKind: store.CalendarSourceDayKindNATIONALHOLIDAY, Valid: true}
	case SourceKindCollective:
		return store.NullCalendarSourceDayKind{CalendarSourceDayKind: store.CalendarSourceDayKindCOLLECTIVELEAVE, Valid: true}
	}
	return store.NullCalendarSourceDayKind{}
}
