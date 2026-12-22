package push_test

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/push"
)

func decodePayload(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("payload is not JSON: %v", err)
	}
	return m
}

// AC51: mode generic has the fixed title and no message, whatever the row holds.
func TestBuildPayloadGenericHasTheFixedTitleAndNoBody(t *testing.T) {
	row := push.Content{Title: "Perubahan disetujui", Message: "Gaji pokok Budi naik", Link: "/settings/changes"}

	raw, err := push.BuildPayload(push.ModeGeneric, row)
	if err != nil {
		t.Fatal(err)
	}

	got := decodePayload(t, raw)
	if got["v"] != float64(1) || got["title"] != "Ada notifikasi baru di HRIS" || got["link"] != "/settings/changes" {
		t.Fatalf("payload = %v, want v 1, the fixed title, and the link", got)
	}
	if _, has := got["body"]; has {
		t.Fatalf("payload = %v, want no body key in mode generic", got)
	}
	if strings.Contains(string(raw), "Gaji pokok") || strings.Contains(string(raw), "Perubahan disetujui") {
		t.Fatalf("payload %s leaks row text in mode generic", raw)
	}
}

// AC51: mode full has the title and the message of the row.
func TestBuildPayloadFullHasTheTitleAndTheMessage(t *testing.T) {
	row := push.Content{Title: "Perubahan disetujui", Message: "Gaji pokok Budi naik", Link: "/settings/changes"}

	raw, err := push.BuildPayload(push.ModeFull, row)
	if err != nil {
		t.Fatal(err)
	}

	got := decodePayload(t, raw)
	if got["v"] != float64(1) || got["title"] != "Perubahan disetujui" || got["body"] != "Gaji pokok Budi naik" || got["link"] != "/settings/changes" {
		t.Fatalf("payload = %v, want the row title, message, and link", got)
	}
}

func TestBuildPayloadOmitsAnEmptyLink(t *testing.T) {
	for _, mode := range []push.ContentMode{push.ModeGeneric, push.ModeFull} {
		raw, err := push.BuildPayload(mode, push.Content{Title: "T", Message: "M"})
		if err != nil {
			t.Fatal(err)
		}
		if _, has := decodePayload(t, raw)["link"]; has {
			t.Fatalf("mode %s: payload %s has a link key, want none", mode, raw)
		}
	}
}

// AC51, BR43: the plaintext stays at most 3,000 bytes and the cut falls on a rune boundary.
func TestBuildPayloadCutsALongMessageOnARuneBoundary(t *testing.T) {
	// "é" has two bytes: a cut at an odd offset would split a rune.
	long := strings.Repeat("é", 4000)
	row := push.Content{Title: "Judul", Message: long, Link: "/settings/changes"}

	raw, err := push.BuildPayload(push.ModeFull, row)
	if err != nil {
		t.Fatal(err)
	}

	if len(raw) > push.MaxPayloadBytes || push.MaxPayloadBytes != 3000 {
		t.Fatalf("payload = %d bytes, limit %d, want at most 3000", len(raw), push.MaxPayloadBytes)
	}
	if !utf8.Valid(raw) {
		t.Fatal("payload is not valid UTF-8: the cut split a rune")
	}
	body, _ := decodePayload(t, raw)["body"].(string)
	if body == "" || !strings.HasPrefix(long, body) {
		t.Fatalf("body = %.30q..., want a non-empty prefix of the message", body)
	}
	if len(body) < 2800 {
		t.Fatalf("body = %d bytes, want the cut to keep most of the message", len(body))
	}
}

func TestBuildPayloadKeepsAMessageThatFits(t *testing.T) {
	raw, err := push.BuildPayload(push.ModeFull, push.Content{Title: "T", Message: strings.Repeat("a", 1000)})
	if err != nil {
		t.Fatal(err)
	}
	if body, _ := decodePayload(t, raw)["body"].(string); len(body) != 1000 {
		t.Fatalf("body = %d bytes, want the whole 1000", len(body))
	}
}

// The limit holds also when the title or the link is the long part.
func TestBuildPayloadStaysUnderTheLimitForAnOversizedTitleOrLink(t *testing.T) {
	cases := map[string]push.Content{
		"long title":        {Title: strings.Repeat("T", 5000), Message: "m"},
		"long title, multi": {Title: strings.Repeat("é", 3000), Message: strings.Repeat("m", 100)},
		"long link":         {Title: "T", Message: "m", Link: "/" + strings.Repeat("l", 5000)},
	}
	for name, row := range cases {
		raw, err := push.BuildPayload(push.ModeFull, row)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(raw) > push.MaxPayloadBytes || !utf8.Valid(raw) {
			t.Fatalf("%s: payload = %d bytes, valid UTF-8 = %v, want at most 3000 and valid", name, len(raw), utf8.Valid(raw))
		}
	}
}

// AC77: a missing mode value gives generic. Only the exact value "full" opens the text.
func TestParseContentModeFallsBackToGeneric(t *testing.T) {
	cases := map[string]push.ContentMode{
		"":         push.ModeGeneric,
		"generic":  push.ModeGeneric,
		"full":     push.ModeFull,
		"FULL":     push.ModeGeneric,
		" full":    push.ModeGeneric,
		"verbose":  push.ModeGeneric,
		"\"full\"": push.ModeGeneric,
	}
	for in, want := range cases {
		if got := push.ParseContentMode(in); got != want {
			t.Errorf("ParseContentMode(%q) = %q, want %q", in, got, want)
		}
	}
}

// AC77: an unknown mode builds the generic payload, never the full one.
func TestBuildPayloadTreatsAnUnknownModeAsGeneric(t *testing.T) {
	raw, err := push.BuildPayload(push.ContentMode(""), push.Content{Title: "Rahasia", Message: "Isi rahasia"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "rahasia") || strings.Contains(string(raw), "Rahasia") {
		t.Fatalf("payload %s leaks row text for a missing mode", raw)
	}
}
