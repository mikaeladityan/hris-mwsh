package announcementread

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"time"
)

// maxCursorIDLength bounds the announcement id that a cursor may carry. The ids are 36-character GUIDs.
const maxCursorIDLength = 64

// cursor is the order key of the last row of a page: the pending flag, `published_at`, and the announcement id
// (api.md → Own list query). It holds no personal data. A client never builds it; a cursor of another account only
// moves the start inside the token account's own rows.
type cursor struct {
	Pending     int    `json:"p"`
	PublishedAt int64  `json:"t"` // Unix microseconds
	ID          string `json:"i"`
}

func encodeCursor(c cursor) string {
	raw, _ := json.Marshal(c) // a struct of scalars always marshals
	return base64.RawURLEncoding.EncodeToString(raw)
}

// decodeCursor returns false for text that is not a cursor of this package.
func decodeCursor(text string) (cursor, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(text)
	if err != nil {
		return cursor{}, false
	}
	var c cursor
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return cursor{}, false
	}
	// A second decode must reach the end. More() is not enough: it ignores a closing bracket or brace (qc11-F1).
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return cursor{}, false
	}
	if (c.Pending != 0 && c.Pending != 1) || c.ID == "" || len(c.ID) > maxCursorIDLength {
		return cursor{}, false
	}
	return c, true
}

func (c cursor) publishedAt() time.Time { return time.UnixMicro(c.PublishedAt).UTC() }
