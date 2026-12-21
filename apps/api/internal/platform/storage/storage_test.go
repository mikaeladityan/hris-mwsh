package storage_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/storage"
)

// S3 is the Storage of deps: the modules take the interface, cmd/api builds this type.
var _ deps.Storage = (*storage.S3)(nil)

// call is one request that the fake S3 server saw.
type call struct {
	method      string
	path        string
	contentType string
	body        string
}

// fakeS3 answers like an S3 endpoint on loopback. No test here calls the network.
type fakeS3 struct {
	srv    *httptest.Server
	mu     sync.Mutex
	calls  []call
	status int
}

func newFakeS3(t *testing.T, status int) *fakeS3 {
	t.Helper()
	f := &fakeS3{status: status}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.calls = append(f.calls, call{r.Method, r.URL.Path, r.Header.Get("Content-Type"), string(raw)})
		f.mu.Unlock()
		if f.status >= 400 {
			w.Header().Set("Content-Type", "application/xml")
			w.WriteHeader(f.status)
			_, _ = w.Write([]byte(`<?xml version="1.0"?><Error><Code>AccessDenied</Code><Message>denied</Message></Error>`))
			return
		}
		w.WriteHeader(f.status)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeS3) seen() []call {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]call(nil), f.calls...)
}

func newStore(t *testing.T, endpoint string) *storage.S3 {
	t.Helper()
	s, err := storage.New(storage.Config{
		Endpoint: endpoint, Region: "auto", Bucket: "hris", AccessKeyID: "AKIATEST", SecretAccessKey: "secret-test-key",
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestGenerateKeyHasModuleEntityAndRandomName(t *testing.T) {
	a := storage.GenerateKey("accounts", "acc-1", ".webp")
	b := storage.GenerateKey("accounts", "acc-1", "webp")

	for _, key := range []string{a, b} {
		parts := strings.Split(key, "/")
		if len(parts) != 3 || parts[0] != "accounts" || parts[1] != "acc-1" || !strings.HasSuffix(parts[2], ".webp") {
			t.Fatalf("key = %q, want accounts/acc-1/<uuid>.webp", key)
		}
		if len(strings.TrimSuffix(parts[2], ".webp")) != 36 {
			t.Fatalf("name part of %q is not a UUID", key)
		}
	}
	if a == b {
		t.Fatal("two keys are equal: the name must be random")
	}
}

func TestNewRefusesAnEmptyBucketAndABadEndpoint(t *testing.T) {
	if _, err := storage.New(storage.Config{Bucket: "", Region: "auto"}); err == nil {
		t.Fatal("New accepted an empty bucket")
	}
	if _, err := storage.New(storage.Config{Bucket: "hris", Region: "auto", Endpoint: "://bad"}); err == nil {
		t.Fatal("New accepted an endpoint that is not a URL")
	}
}

func TestPresignGetSignsTheKeyForTheTTLWithoutANetworkCall(t *testing.T) {
	s := newStore(t, "http://127.0.0.1:1") // nothing listens here: a network call would fail

	raw, err := s.PresignGet(context.Background(), "accounts/acc-1/key.webp", 90*time.Second)
	if err != nil {
		t.Fatal(err)
	}

	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if u.Host != "127.0.0.1:1" || u.Path != "/hris/accounts/acc-1/key.webp" {
		t.Fatalf("url = %s, want path-style bucket and key on the endpoint", raw)
	}
	q := u.Query()
	if q.Get("X-Amz-Expires") != "90" || q.Get("X-Amz-Signature") == "" || q.Get("X-Amz-Credential") == "" {
		t.Fatalf("query = %v, want X-Amz-Expires=90 and a signature", q)
	}
}

func TestPresignGetOnAWSUsesTheBucketHost(t *testing.T) {
	s := newStore(t, "")

	raw, err := s.PresignGet(context.Background(), "signatures/a/b.png", time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	u, _ := url.Parse(raw)
	if u.Scheme != "https" || !strings.HasSuffix(u.Host, "amazonaws.com") || !strings.HasSuffix(u.Path, "/signatures/a/b.png") {
		t.Fatalf("url = %s, want an https AWS URL for the key", raw)
	}
}

func TestPutSendsTheBytesWithTheContentType(t *testing.T) {
	f := newFakeS3(t, http.StatusOK)
	s := newStore(t, f.srv.URL)

	if err := s.Put(context.Background(), "accounts/acc-1/key.png", []byte("png-bytes"), "image/png"); err != nil {
		t.Fatal(err)
	}

	calls := f.seen()
	if len(calls) != 1 {
		t.Fatalf("calls = %+v, want one PUT", calls)
	}
	got := calls[0]
	// Over plain HTTP the client signs the body in aws-chunked frames, so the test checks that the bytes are inside.
	if got.method != http.MethodPut || got.path != "/hris/accounts/acc-1/key.png" || got.contentType != "image/png" || !strings.Contains(got.body, "png-bytes") {
		t.Fatalf("call = %+v", got)
	}
}

func TestDeleteSendsADeleteForTheKey(t *testing.T) {
	f := newFakeS3(t, http.StatusNoContent)
	s := newStore(t, f.srv.URL)

	if err := s.Delete(context.Background(), "accounts/acc-1/old.webp"); err != nil {
		t.Fatal(err)
	}

	calls := f.seen()
	if len(calls) != 1 || calls[0].method != http.MethodDelete || calls[0].path != "/hris/accounts/acc-1/old.webp" {
		t.Fatalf("calls = %+v, want one DELETE of the key", calls)
	}
}

func TestPutAndDeleteReturnTheErrorOfTheServer(t *testing.T) {
	f := newFakeS3(t, http.StatusForbidden)
	s := newStore(t, f.srv.URL)

	if err := s.Put(context.Background(), "k", []byte("x"), "image/png"); err == nil {
		t.Fatal("Put hid a 403")
	}
	if err := s.Delete(context.Background(), "k"); err == nil {
		t.Fatal("Delete hid a 403")
	}
}
