package push_test

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/push"
)

// vapidKeys returns a base64url P-256 pair, public key first.
func vapidKeys(t *testing.T) (publicKey, privateKey string) {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()), base64.RawURLEncoding.EncodeToString(key.Bytes())
}

// browserSubscription returns a subscription with the keys that a browser makes: a P-256 public key
// (p256dh) and a 16-byte secret (auth), both base64url.
func browserSubscription(t *testing.T, endpoint string) push.Subscription {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	auth := make([]byte, 16)
	if _, err := rand.Read(auth); err != nil {
		t.Fatal(err)
	}
	return push.Subscription{
		Endpoint: endpoint,
		P256dh:   base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()),
		Auth:     base64.RawURLEncoding.EncodeToString(auth),
	}
}

// pushService is a fake push service on loopback. It records the one request it gets.
type pushService struct {
	*httptest.Server
	mu     sync.Mutex
	header http.Header
	body   []byte
	status int
	extra  map[string]string
	hits   int
}

func newPushService(t *testing.T, status int, extra map[string]string) *pushService {
	t.Helper()
	p := &pushService{status: status, extra: extra}
	p.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		p.mu.Lock()
		p.header, p.body, p.hits = r.Header.Clone(), body, p.hits+1
		p.mu.Unlock()
		for k, v := range p.extra {
			w.Header().Set(k, v)
		}
		w.WriteHeader(p.status)
	}))
	t.Cleanup(p.Close)
	return p
}

// newSender returns a sender with a plain client: it reaches the loopback fake. The address check is
// tested with the real client in client_test.go (N4).
func newSender(t *testing.T, subject string) (push.Sender, string) {
	t.Helper()
	pub, priv := vapidKeys(t)
	s, err := push.New(push.Config{PublicKey: pub, PrivateKey: priv, Subject: subject}, &http.Client{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	return s, pub
}

// jwtClaims reads the claims of the VAPID token in the Authorization header.
func jwtClaims(t *testing.T, authorization string) map[string]any {
	t.Helper()
	token := strings.TrimPrefix(strings.SplitN(authorization, ", k=", 2)[0], "vapid t=")
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("Authorization %q has no JWT of three parts", authorization)
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	var claims map[string]any
	if err := json.Unmarshal(raw, &claims); err != nil {
		t.Fatal(err)
	}
	return claims
}

// BR41, flow.md → Jobs: the request carries TTL in seconds, Urgency normal, a VAPID Authorization
// header, and an aes128gcm body.
func TestSendSetsTheHeadersOfTheProtocol(t *testing.T) {
	svc := newPushService(t, http.StatusCreated, nil)
	sender, pub := newSender(t, "mailto:ops@example.com")
	plain := []byte(`{"v":1,"title":"Ada notifikasi baru di HRIS"}`)

	res, err := sender.Send(context.Background(), browserSubscription(t, svc.URL+"/push/abc"), plain, 3600)
	if err != nil {
		t.Fatal(err)
	}

	if res.StatusCode != http.StatusCreated {
		t.Fatalf("StatusCode = %d, want 201", res.StatusCode)
	}
	svc.mu.Lock()
	defer svc.mu.Unlock()
	if got := svc.header.Get("TTL"); got != "3600" {
		t.Errorf("TTL = %q, want 3600", got)
	}
	if got := svc.header.Get("Urgency"); got != "normal" {
		t.Errorf("Urgency = %q, want normal", got)
	}
	if got := svc.header.Get("Content-Encoding"); got != "aes128gcm" {
		t.Errorf("Content-Encoding = %q, want aes128gcm", got)
	}
	auth := svc.header.Get("Authorization")
	if !strings.HasPrefix(auth, "vapid t=") || !strings.HasSuffix(auth, ", k="+pub) {
		t.Errorf("Authorization = %.40q..., want vapid t=<jwt>, k=<public key>", auth)
	}
	if got := svc.header.Get("Topic"); got != "" {
		t.Errorf("Topic = %q, want none: each notification shows on its own", got)
	}
}

// RFC 8188: the body starts with salt (16), record size (4), key id length (1), and the key id (65).
// The plaintext must not appear in it.
func TestSendEncryptsThePayload(t *testing.T) {
	svc := newPushService(t, http.StatusCreated, nil)
	sender, _ := newSender(t, "mailto:ops@example.com")
	plain := []byte(`{"v":1,"title":"teks-rahasia-uji"}`)

	if _, err := sender.Send(context.Background(), browserSubscription(t, svc.URL), plain, 60); err != nil {
		t.Fatal(err)
	}

	svc.mu.Lock()
	defer svc.mu.Unlock()
	if len(svc.body) < 21+65+len(plain) || svc.body[20] != 65 {
		t.Fatalf("body = %d bytes, idlen byte = %d, want an aes128gcm record with a 65-byte key id", len(svc.body), svc.body[min(20, len(svc.body)-1)])
	}
	if bytes.Contains(svc.body, []byte("teks-rahasia-uji")) {
		t.Fatal("the plaintext appears in the request body")
	}
}

// The library adds "mailto:" to any subject that does not start with "https:". The sender must hand
// it the bare address, or the claim becomes "mailto:mailto:...".
func TestSendWritesTheSubjectOnceInTheToken(t *testing.T) {
	cases := map[string]string{
		"mailto:ops@example.com":       "mailto:ops@example.com",
		"https://hris.example.com/ops": "https://hris.example.com/ops",
	}
	for subject, want := range cases {
		svc := newPushService(t, http.StatusCreated, nil)
		sender, _ := newSender(t, subject)

		if _, err := sender.Send(context.Background(), browserSubscription(t, svc.URL), []byte("{}"), 60); err != nil {
			t.Fatalf("subject %q: %v", subject, err)
		}

		svc.mu.Lock()
		claims := jwtClaims(t, svc.header.Get("Authorization"))
		svc.mu.Unlock()
		if claims["sub"] != want {
			t.Errorf("subject %q: sub claim = %v, want %q", subject, claims["sub"], want)
		}
		if claims["aud"] != svc.URL {
			t.Errorf("subject %q: aud claim = %v, want the origin %q", subject, claims["aud"], svc.URL)
		}
	}
}

// flow.md: the TTL header is the seconds left, at least 1.
func TestSendRaisesATTLBelowOneToOne(t *testing.T) {
	for _, ttl := range []int{0, -5} {
		svc := newPushService(t, http.StatusCreated, nil)
		sender, _ := newSender(t, "mailto:ops@example.com")

		if _, err := sender.Send(context.Background(), browserSubscription(t, svc.URL), []byte("{}"), ttl); err != nil {
			t.Fatal(err)
		}

		svc.mu.Lock()
		got := svc.header.Get("TTL")
		svc.mu.Unlock()
		if got != "1" {
			t.Errorf("ttl %d: TTL header = %q, want 1", ttl, got)
		}
	}
}

// BR41: the sender returns the status and Retry-After. It does not decide: the worker maps them.
func TestSendReturnsTheStatusOfTheAnswer(t *testing.T) {
	for _, status := range []int{201, 404, 410, 413, 400, 401, 403, 429, 500, 503} {
		svc := newPushService(t, status, nil)
		sender, _ := newSender(t, "mailto:ops@example.com")

		res, err := sender.Send(context.Background(), browserSubscription(t, svc.URL), []byte("{}"), 60)

		if err != nil {
			t.Fatalf("status %d: err = %v, want a Result and no error", status, err)
		}
		if res.StatusCode != status {
			t.Errorf("status %d: StatusCode = %d", status, res.StatusCode)
		}
	}
}

// AC63: a 429 carries Retry-After in seconds or as an HTTP date.
func TestSendReadsRetryAfter(t *testing.T) {
	cases := map[string]struct {
		header   string
		min, max time.Duration
	}{
		"seconds":     {"120", 120 * time.Second, 120 * time.Second},
		"http date":   {time.Now().Add(90 * time.Second).UTC().Format(http.TimeFormat), 80 * time.Second, 90 * time.Second},
		"missing":     {"", 0, 0},
		"garbage":     {"soon", 0, 0},
		"negative":    {"-5", 0, 0},
		"date passed": {time.Now().Add(-time.Hour).UTC().Format(http.TimeFormat), 0, 0},
	}
	for name, c := range cases {
		extra := map[string]string{}
		if c.header != "" {
			extra["Retry-After"] = c.header
		}
		svc := newPushService(t, http.StatusTooManyRequests, extra)
		sender, _ := newSender(t, "mailto:ops@example.com")

		res, err := sender.Send(context.Background(), browserSubscription(t, svc.URL), []byte("{}"), 60)

		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if res.RetryAfter < c.min || res.RetryAfter > c.max {
			t.Errorf("%s: RetryAfter = %v, want %v to %v", name, res.RetryAfter, c.min, c.max)
		}
	}
}

// AC57: the real client blocks a loopback endpoint. The sender reports ErrBlockedAddress and no
// request leaves.
func TestSendReportsABlockedAddress(t *testing.T) {
	svc := newPushService(t, http.StatusCreated, nil)
	pub, priv := vapidKeys(t)
	sender, err := push.New(push.Config{PublicKey: pub, PrivateKey: priv, Subject: "mailto:ops@example.com"}, push.NewHTTPClient())
	if err != nil {
		t.Fatal(err)
	}

	_, err = sender.Send(context.Background(), browserSubscription(t, svc.URL), []byte("{}"), 60)

	if !errors.Is(err, push.ErrBlockedAddress) {
		t.Fatalf("err = %v, want ErrBlockedAddress", err)
	}
	svc.mu.Lock()
	defer svc.mu.Unlock()
	if svc.hits != 0 {
		t.Fatalf("the push service saw %d requests, want 0", svc.hits)
	}
}

// S03, BR48: an error never carries the endpoint, which is a secret of the device.
func TestSendErrorsDoNotCarryTheEndpoint(t *testing.T) {
	svc := newPushService(t, http.StatusCreated, nil)
	endpoint := svc.URL + "/wpush/secret-token-12345"
	svc.Close() // a closed server gives a network error
	sender, _ := newSender(t, "mailto:ops@example.com")

	_, err := sender.Send(context.Background(), browserSubscription(t, endpoint), []byte("{}"), 60)

	if err == nil {
		t.Fatal("a closed server must give an error")
	}
	if strings.Contains(err.Error(), "secret-token-12345") || strings.Contains(err.Error(), endpoint) {
		t.Fatalf("error %q carries the endpoint", err)
	}
}

func TestSendRefusesAMalformedSubscriptionKey(t *testing.T) {
	svc := newPushService(t, http.StatusCreated, nil)
	sender, _ := newSender(t, "mailto:ops@example.com")
	good := browserSubscription(t, svc.URL)
	for name, sub := range map[string]push.Subscription{
		"p256dh not base64": {Endpoint: good.Endpoint, P256dh: "***", Auth: good.Auth},
		"auth not base64":   {Endpoint: good.Endpoint, P256dh: good.P256dh, Auth: "***"},
		"p256dh off curve":  {Endpoint: good.Endpoint, P256dh: base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{4}, 65)), Auth: good.Auth},
	} {
		if _, err := sender.Send(context.Background(), sub, []byte("{}"), 60); err == nil {
			t.Errorf("%s: Send must fail", name)
		}
	}
	svc.mu.Lock()
	defer svc.mu.Unlock()
	if svc.hits != 0 {
		t.Fatalf("a malformed key still sent %d requests", svc.hits)
	}
}

func TestSendStopsOnACancelledContext(t *testing.T) {
	svc := newPushService(t, http.StatusCreated, nil)
	sender, _ := newSender(t, "mailto:ops@example.com")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := sender.Send(ctx, browserSubscription(t, svc.URL), []byte("{}"), 60); err == nil {
		t.Fatal("a cancelled context must give an error")
	}
}

// The configuration comes from config.Load, which has checked it. New still refuses an empty value,
// so a worker never builds a sender that signs with nothing.
func TestNewRefusesAnIncompleteConfiguration(t *testing.T) {
	pub, priv := vapidKeys(t)
	client := &http.Client{}
	cases := map[string]struct {
		cfg    push.Config
		client push.HTTPClient
	}{
		"no public key":  {push.Config{PrivateKey: priv, Subject: "mailto:a@b.co"}, client},
		"no private key": {push.Config{PublicKey: pub, Subject: "mailto:a@b.co"}, client},
		"no subject":     {push.Config{PublicKey: pub, PrivateKey: priv}, client},
		"no client":      {push.Config{PublicKey: pub, PrivateKey: priv, Subject: "mailto:a@b.co"}, nil},
	}
	for name, c := range cases {
		if _, err := push.New(c.cfg, c.client); err == nil {
			t.Errorf("%s: New must fail", name)
		}
	}
}
