package announcement

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// maxLinkTargetChars is the longest valid link target (data.md → Text format, BR28).
const maxLinkTargetChars = 2048

// linkSyntax finds every `[text](target)` and `![text](target)`. The text holds no `[` or `]`. The target is
// everything up to the first `)`. Go regexp has no backtracking, so the cost is linear in the body (S22).
var linkSyntax = regexp.MustCompile(`(!?)\[[^\[\]]*\]\(([^)]*)\)`)

// CheckBody checks a body against the closed Markdown subset of data.md → Text format. It is validation only: the
// server stores the raw text. It answers a 422 on the field `body` for an image, or for a link whose target is not
// valid. Everything else (bold, lists, HTML, headings) is accepted as text; the web renderer shows it as literal text.
// The renderer in apps/web/src/lib/markdown-lite holds the second copy of these rules (the test vectors V1 to V11).
func CheckBody(body string) error {
	for _, m := range linkSyntax.FindAllStringSubmatch(body, -1) {
		if m[1] == "!" {
			return bodyIssue("Gambar tidak didukung di isi pengumuman")
		}
		if !validLinkTarget(m[2]) {
			return bodyIssue("Tautan harus diawali https:// dan tanpa spasi, maksimal 2048 karakter")
		}
	}
	return nil
}

func bodyIssue(message string) error {
	return httpx.Validation("Validasi gagal", []httpx.Issue{{Code: "invalid_link", Path: []any{"body"}, Message: message}})
}

// validLinkTarget: starts with `https://`, has a non-empty host, is at most 2,048 characters, and has no space and
// no control character.
func validLinkTarget(target string) bool {
	if utf8.RuneCountInString(target) > maxLinkTargetChars {
		return false
	}
	rest, ok := strings.CutPrefix(target, "https://")
	if !ok {
		return false
	}
	for _, r := range target {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}
	host, _, _ := strings.Cut(rest, "/")
	host, _, _ = strings.Cut(host, "?")
	host, _, _ = strings.Cut(host, "#")
	return host != ""
}
