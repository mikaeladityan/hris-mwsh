package csvimport

import "testing"

func TestLimitsCheck(t *testing.T) {
	cases := []struct {
		name    string
		lim     Limits
		wantErr bool
	}{
		{"defaults inside the ceilings", Limits{MaxBytes: 5 << 20, MaxRows: 1000}, false},
		{"at the ceilings", Limits{MaxBytes: CeilingBytes, MaxRows: CeilingRows}, false},
		{"zero bytes", Limits{MaxBytes: 0, MaxRows: 10}, true},
		{"negative bytes", Limits{MaxBytes: -1, MaxRows: 10}, true},
		{"zero rows", Limits{MaxBytes: 10, MaxRows: 0}, true},
		{"negative rows", Limits{MaxBytes: 10, MaxRows: -5}, true},
		// AB6: a Settings value above the ceiling fails the module, never the user.
		{"rows above the ceiling", Limits{MaxBytes: 10, MaxRows: 10_000_000}, true},
		{"bytes above the ceiling", Limits{MaxBytes: CeilingBytes + 1, MaxRows: 10}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.lim.Check()
			if (err != nil) != tc.wantErr {
				t.Fatalf("Check() error = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}
