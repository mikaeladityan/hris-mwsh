package authsettings

import "testing"

// Retro s12-F2, SP-BR3: a stored value that is no integer fails closed. JSON null is no integer and must not decode to 0.

func TestDecodeDaysAcceptsAnInteger(t *testing.T) {
	got, err := decodeDays(KeySessionAbsoluteDays, []byte("30"))
	if err != nil || got != 30 {
		t.Fatalf("decodeDays(30) = %d, %v; want 30, nil", got, err)
	}
}

func TestDecodeDaysRejectsNullAndOtherShapes(t *testing.T) {
	for _, raw := range []string{"null", `"seven"`, "7.5", "[]", "{}", "true"} {
		if got, err := decodeDays(KeySessionAbsoluteDays, []byte(raw)); err == nil {
			t.Fatalf("decodeDays(%s) = %d, nil; want an error", raw, got)
		}
	}
}
