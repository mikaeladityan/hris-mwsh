package leave

import (
	"encoding/base64"
	"testing"
)

// The cursor id must have the shape of the id that the ledger makes: a UUID text. A NUL byte or another shape gives 422
// before any query runs (s23-F4).
func TestLeaveDecodeCursor(t *testing.T) {
	const id = "0b8f2c6e-1d4a-4c52-9a77-3f5e8a1b2c3d"
	raw := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
	valid := encodeCursor(day("2027-03-01"), id)
	if got, gotID, err := decodeCursor(valid); err != nil || !got.Equal(day("2027-03-01")) || gotID != id {
		t.Fatalf("decodeCursor(valid) = %v, %q, %v", got, gotID, err)
	}
	for name, cursor := range map[string]string{
		"nul byte in the id": raw("2027-03-01|0b8f2c6e-1d4a-4c52-9a77-3f5e8a1b2c\x00d"),
		"short id":           raw("2027-03-01|abc"),
		"not hex":            raw("2027-03-01|zzzzzzzz-1d4a-4c52-9a77-3f5e8a1b2c3d"),
		"no separator":       raw("2027-03-01"),
		"bad date":           raw("2027-13-01|" + id),
		"not base64":         "not-a-cursor!",
	} {
		if _, _, err := decodeCursor(cursor); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
