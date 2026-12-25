package permohonan

import (
	"math"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// The document rule of the wire is derived from the three attachment fields of the leave type (BR13, leave BR11).
func TestTypeOptionDocumentRule(t *testing.T) {
	cases := []struct {
		name     string
		typ      timeoffports.LeaveType
		rule     contract.LeaveDocumentRule
		fromDay  *int
		wantDays int
	}{
		{"always", timeoffports.LeaveType{AttachmentRequired: true}, contract.ALWAYS, nil, 0},
		{"from nth day", timeoffports.LeaveType{AttachmentFromDay: 2}, contract.FROMNTHDAY, new(2), 2},
		{"never", timeoffports.LeaveType{}, contract.NEVER, nil, 0},
		{"always wins over the day", timeoffports.LeaveType{AttachmentRequired: true, AttachmentFromDay: 3}, contract.ALWAYS, nil, 0},
	}
	for _, c := range cases {
		got := typeOption(c.typ)
		if got.DocumentRule != c.rule {
			t.Errorf("%s: rule = %q, want %q", c.name, got.DocumentRule, c.rule)
		}
		if (got.AttachmentFromDay == nil) != (c.fromDay == nil) || (c.fromDay != nil && *got.AttachmentFromDay != c.wantDays) {
			t.Errorf("%s: attachment_from_day = %v, want %v", c.name, got.AttachmentFromDay, c.fromDay)
		}
	}
}

func TestTypeOptionCopiesTheLimits(t *testing.T) {
	got := typeOption(timeoffports.LeaveType{
		ID: "t1", Code: "ANNUAL", Name: "Cuti Tahunan", Deducts: timeoffports.DeductsAnnual, AllowsHalfDay: true,
		MaxDaysPerRequest: 12, BackdateMaxWorkDays: 3,
	})
	if got.Id != "t1" || got.Code != "ANNUAL" || got.Name != "Cuti Tahunan" || !got.AllowsHalfDay ||
		got.MaxDaysPerRequest != 12 || got.BackdateLimitWorkDays != 3 || got.Deducts != contract.LeaveDeductsANNUAL {
		t.Fatalf("option = %+v", got)
	}
}

// A form never offers OUT_OF_ZONE_REVIEW: only the punch opens that kind.
func TestFormAttendanceKindsExcludeOutOfZone(t *testing.T) {
	kinds := formAttendanceKinds()
	if len(kinds) != len(attendanceports.RequestKinds())-1 {
		t.Fatalf("kinds = %v", kinds)
	}
	for _, k := range kinds {
		if string(k) == string(attendanceports.RequestOutOfZoneReview) {
			t.Fatalf("OUT_OF_ZONE_REVIEW is offered: %v", kinds)
		}
	}
}

func TestClockText(t *testing.T) {
	if got := clockText(pgtype.Time{Microseconds: (8*60 + 5) * 60 * 1_000_000, Valid: true}); got == nil || *got != "08:05" {
		t.Fatalf("clockText = %v, want 08:05", got)
	}
	if got := clockText(pgtype.Time{}); got != nil {
		t.Fatalf("clockText of null = %v, want nil", got)
	}
}

func TestListWindow(t *testing.T) {
	page, take, offset, beyond := listWindow(nil, nil)
	if page != 1 || take != 25 || offset != 0 || beyond {
		t.Fatalf("defaults = %d %d %d %v", page, take, offset, beyond)
	}
	p, n := 3, 40
	page, take, offset, beyond = listWindow(&p, &n)
	if page != 3 || take != 40 || offset != 80 || beyond {
		t.Fatalf("window = %d %d %d %v", page, take, offset, beyond)
	}
	big := 500
	if _, take, _, _ = listWindow(nil, &big); take != 100 {
		t.Fatalf("take = %d, want the cap 100", take)
	}
}

// The offset goes to a 32-bit SQL parameter. page 67108865 with take 64 gives 2^32: it must not wrap to 0, which would
// answer the first page (tobp2-r1 s40). A page beyond the 32-bit range sets beyond: the caller answers an empty page
// (tobp2-r2-r2-s12-F1). The cases fit a 32-bit int, so the package compiles on a 32-bit target (tobp2-r2-r2-s12-F2).
func TestListWindowOffsetDoesNotWrap(t *testing.T) {
	for _, tc := range []struct{ page, take int }{{67108865, 64}, {math.MaxInt, 100}, {math.MaxInt32, 2}} {
		page, take := tc.page, tc.take
		gotPage, _, offset, beyond := listWindow(&page, &take)
		if gotPage != tc.page || offset != math.MaxInt32 || !beyond {
			t.Fatalf("page %d take %d: page %d offset %d beyond %v, want the page back, the offset %d, and beyond", tc.page, tc.take, gotPage, offset, beyond, math.MaxInt32)
		}
	}
	// A page inside the range keeps the exact offset.
	p, n := 1000, 100
	if _, _, offset, beyond := listWindow(&p, &n); offset != 99900 || beyond {
		t.Fatalf("offset = %d beyond %v, want 99900 and false", offset, beyond)
	}
}

// A cancellable day is a live claim after today (BR17). A claim of today is not cancellable.
func TestCancellableAfterToday(t *testing.T) {
	today := time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC)
	if cancellableDay(today, today) || cancellableDay(today.AddDate(0, 0, -1), today) {
		t.Fatal("today and the past are not cancellable")
	}
	if !cancellableDay(today.AddDate(0, 0, 1), today) {
		t.Fatal("tomorrow is cancellable")
	}
}
