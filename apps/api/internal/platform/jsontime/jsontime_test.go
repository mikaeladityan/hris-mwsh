package jsontime_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
)

// The TypeScript API wrote Date.toISOString(): UTC, exactly three fraction digits, a Z suffix.
// Go's time.Time drops trailing zeros in JSON, so a whole second would become "…:00Z".
func TestTimeMarshalsWithExactlyThreeFractionDigits(t *testing.T) {
	jakarta := time.FixedZone("WIB", 7*3600)
	for _, tc := range []struct {
		name string
		in   time.Time
		want string
	}{
		{"whole second", time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), `"2026-01-02T03:04:05.000Z"`},
		{"milliseconds", time.Date(2026, 1, 2, 3, 4, 5, 120_000_000, time.UTC), `"2026-01-02T03:04:05.120Z"`},
		{"microseconds are cut, not rounded", time.Date(2026, 1, 2, 3, 4, 5, 999_999_999, time.UTC), `"2026-01-02T03:04:05.999Z"`},
		{"another zone is written in UTC", time.Date(2026, 1, 2, 10, 4, 5, 0, jakarta), `"2026-01-02T03:04:05.000Z"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := json.Marshal(jsontime.Time(tc.in))
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tc.want {
				t.Fatalf("got %s, want %s", got, tc.want)
			}
		})
	}
}

func TestFormatIsTheSameText(t *testing.T) {
	at := time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC)
	if got := jsontime.Format(at); got != "2026-12-21T08:00:00.000Z" {
		t.Fatalf("Format = %q", got)
	}
}

type payload struct {
	Created jsontime.Time  `json:"created_at"`
	Deleted *jsontime.Time `json:"deleted_at"`
}

func TestAFieldAndANullablePointerInAStruct(t *testing.T) {
	at := time.Date(2026, 5, 6, 7, 8, 9, 0, time.UTC)
	del := jsontime.Time(at)
	raw, err := json.Marshal(payload{Created: jsontime.Time(at), Deleted: &del})
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `{"created_at":"2026-05-06T07:08:09.000Z","deleted_at":"2026-05-06T07:08:09.000Z"}` {
		t.Fatalf("both set: %s", raw)
	}
	raw, err = json.Marshal(payload{Created: jsontime.Time(at)})
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `{"created_at":"2026-05-06T07:08:09.000Z","deleted_at":null}` {
		t.Fatalf("nil pointer: %s", raw)
	}
}

func TestUnmarshalReadsRFC3339WithOrWithoutFraction(t *testing.T) {
	for _, in := range []string{`"2026-05-06T07:08:09Z"`, `"2026-05-06T07:08:09.000Z"`, `"2026-05-06T14:08:09+07:00"`} {
		var got jsontime.Time
		if err := json.Unmarshal([]byte(in), &got); err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		if want := time.Date(2026, 5, 6, 7, 8, 9, 0, time.UTC); !time.Time(got).Equal(want) {
			t.Fatalf("%s = %v, want %v", in, time.Time(got), want)
		}
	}
	var bad jsontime.Time
	if err := json.Unmarshal([]byte(`"yesterday"`), &bad); err == nil {
		t.Fatal("a text that is not a time must fail")
	}
}
