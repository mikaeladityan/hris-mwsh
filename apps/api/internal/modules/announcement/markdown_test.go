package announcement_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// target builds an https link target of exactly n characters.
func target(n int) string {
	const prefix = "https://x.id/"
	return prefix + strings.Repeat("a", n-len(prefix))
}

// The test vectors V1 to V11 of data.md → Text format (server column), plus the exact bodies of AC52.
func TestCheckBodyVectors(t *testing.T) {
	cases := []struct {
		name   string
		body   string
		accept bool
	}{
		{"V1 bold", "Halo **tim**", true},
		{"V2 list", "- satu\n- dua", true},
		{"V3 https link", "[situs](https://x.id/p?q=1)", true},
		{"V4 http link", "[a](http://x.id)", false},
		{"V5 javascript link", "[a](javascript:alert(1))", false},
		{"V6 data link", "[a](data:text/html,x)", false},
		{"V7 image", "![i](https://x.id/i.png)", false},
		{"V8 html tag", "<b>x</b>", true},
		{"V8 html image tag", "<img src=x onerror=alert(1)>", true},
		{"V9 heading", "# judul", true},
		{"V9 emphasis", "*miring*", true},
		{"V10 target of 2049 characters", "[a](" + target(2049) + ")", false},
		{"V11 target with a space", "[a](https://x.id/a b)", false},
		{"AC52 mailto", "[a](mailto:a@x.id)", false},
		{"AC52 relative", "[a](/relatif)", false},
		{"AC52 bold accepted", "**tebal**", true},
		{"AC52 list accepted", "- satu", true},
		{"target of exactly 2048 characters", "[a](" + target(2048) + ")", true},
		{"no host", "[a](https://)", false},
		{"no host before a path", "[a](https:///path)", false},
		{"no host before a query", "[a](https://?x)", false},
		{"no host before a fragment", "[a](https://#x)", false},
		{"upper-case scheme is not https", "[a](HTTPS://x.id)", false},
		{"control character in the target", "[a](https://x.id/a\tb)", false},
		{"newline in the target", "[a](https://x.id/a\nb)", false},
		{"empty target", "[a]()", false},
		{"a link among valid text", "Lihat [situs](https://x.id/p) dan **tebal**.\n\n- satu\n- dua", true},
		{"one bad link among good links", "[a](https://x.id/1) [b](http://x.id/2)", false},
		{"image after text", "teks ![i](https://x.id/i.png) teks", false},
		{"brackets that are not a link", "[a] (https://x.id)", true},
		{"bracket without a target", "[a]", true},
		{"unclosed link is literal", "[a](https://x.id", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := announcement.CheckBody(tc.body)
			if tc.accept {
				if err != nil {
					t.Fatalf("CheckBody(%q) = %v, want nil", tc.body, err)
				}
				return
			}
			var app *httpx.AppError
			if !errors.As(err, &app) {
				t.Fatalf("CheckBody(%q) = %v, want a 422 AppError", tc.body, err)
			}
			if app.Status != 422 {
				t.Fatalf("status = %d, want 422", app.Status)
			}
			issues, ok := app.Details.([]httpx.Issue)
			if !ok || len(issues) != 1 || len(issues[0].Path) != 1 || issues[0].Path[0] != "body" {
				t.Fatalf("details = %#v, want one issue on the field body", app.Details)
			}
		})
	}
}

// S22: the Go regexp engine has no backtracking, so a long body made of many links finishes at once.
func TestCheckBodyFinishesOnABodyOfManyLinks(t *testing.T) {
	var b strings.Builder
	for b.Len() < 20000 {
		b.WriteString("[a](https://x.id/p)")
	}
	body := b.String()[:20000]
	// Cut inside a link: the tail is literal text, so the body stays valid.
	done := make(chan error, 1)
	go func() { done <- announcement.CheckBody(body) }()
	select {
	case err := <-done:
		_ = err // the result depends on the cut; only the time matters here
	case <-time.After(2 * time.Second):
		t.Fatal("CheckBody did not finish in 2 seconds")
	}

	// A body of 20,000 characters of unclosed brackets finishes too.
	hostile := strings.Repeat("[", 10000) + strings.Repeat("](", 5000)
	go func() { done <- announcement.CheckBody(hostile) }()
	select {
	case verdict := <-done:
		_ = verdict // only the end matters here, not the verdict
	case <-time.After(2 * time.Second):
		t.Fatal("CheckBody did not finish on unclosed brackets")
	}
}

// The title is plain text: this function takes a body only, and a link in a title is not its concern (BR28).
func TestCheckBodyIgnoresNothingButTheBody(t *testing.T) {
	if err := announcement.CheckBody(""); err != nil {
		t.Fatalf("an empty body has no link to refuse (the length rule is another check): %v", err)
	}
}
