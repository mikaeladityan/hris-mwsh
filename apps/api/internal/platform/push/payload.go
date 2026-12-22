package push

import (
	"encoding/json"
	"fmt"
	"unicode/utf8"
)

// MaxPayloadBytes is the limit of the plaintext. A push service takes 4,096 bytes of ciphertext
// (RFC 8030 §7.2); the record header, padding, and tag need about 100 more, so 3,000 keeps a margin.
const MaxPayloadBytes = 3000

// GenericTitle is the fixed title of a push in mode generic (BR43, AC51).
const GenericTitle = "Ada notifikasi baru di HRIS"

// payloadVersion lets the service worker reject a payload of another shape (AC66).
const payloadVersion = 1

// ContentMode says how much of a notification a push shows.
type ContentMode string

// The content modes of the Settings parameter notification.push_content_mode.
const (
	ModeGeneric ContentMode = "generic"
	ModeFull    ContentMode = "full"
)

// ParseContentMode maps the value of the parameter to a mode. Only the exact value "full" gives
// ModeFull. A missing or unknown value gives ModeGeneric, the privacy-safe mode (AC77).
func ParseContentMode(s string) ContentMode {
	if s == string(ModeFull) {
		return ModeFull
	}
	return ModeGeneric
}

// Content is the text of one notification row.
type Content struct {
	Title   string
	Message string
	// Link is the in-app path, or empty.
	Link string
}

type payload struct {
	V     int    `json:"v"`
	Title string `json:"title"`
	Body  string `json:"body,omitempty"`
	Link  string `json:"link,omitempty"`
}

// BuildPayload returns the JSON plaintext of one push (flow.md → Payload). Mode generic has the fixed
// title and no body; any mode except ModeFull is generic. Mode full has the title and the message of
// the row. The result has at most MaxPayloadBytes bytes: the builder cuts the message first, then the
// title, then drops the link, always on a rune boundary.
func BuildPayload(mode ContentMode, c Content) ([]byte, error) {
	p := payload{V: payloadVersion, Title: GenericTitle, Link: c.Link}
	if mode == ModeFull {
		p.Title, p.Body = c.Title, c.Message
	}
	for _, shrink := range []func(*payload, int){shrinkBody, shrinkTitle, dropLink} {
		raw, err := json.Marshal(p)
		if err != nil {
			return nil, fmt.Errorf("push: build the payload: %w", err)
		}
		if len(raw) <= MaxPayloadBytes {
			return raw, nil
		}
		shrink(&p, len(raw)-MaxPayloadBytes)
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return nil, fmt.Errorf("push: build the payload: %w", err)
	}
	if len(raw) > MaxPayloadBytes {
		return nil, fmt.Errorf("push: the payload has %d bytes, the limit is %d", len(raw), MaxPayloadBytes)
	}
	return raw, nil
}

// The shrink functions take the number of JSON bytes to remove. One text byte makes at least one JSON
// byte, so cutting that many text bytes always removes enough.

func shrinkBody(p *payload, excess int) { p.Body = cutRunes(p.Body, len(p.Body)-excess) }

func shrinkTitle(p *payload, excess int) { p.Title = cutRunes(p.Title, len(p.Title)-excess) }

func dropLink(p *payload, _ int) { p.Link = "" }

// cutRunes returns s cut to at most n bytes without splitting a rune. A negative n gives "".
func cutRunes(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
