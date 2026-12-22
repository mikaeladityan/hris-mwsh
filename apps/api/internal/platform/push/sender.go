package push

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
)

// Subscription is the data of a browser subscription that a send needs. The endpoint and the keys
// are secrets of the device: never log them (BR48, S03).
type Subscription struct {
	Endpoint string
	// P256dh is the base64url public key of the browser. Auth is its base64url 16-byte secret.
	P256dh string
	Auth   string
}

// Result is the answer of a push service. The sender does not judge it: the worker maps the status
// to an action (flow.md → Send result table).
type Result struct {
	StatusCode int
	// RetryAfter is the delay that the push service asked for, or 0 when the header is missing or unreadable.
	RetryAfter time.Duration
}

// Sender sends one encrypted push message. It wraps external IO, so tests of a worker pass a fake (A07).
type Sender interface {
	// Send encrypts plaintext for the subscription and posts it. ttlSeconds is the seconds that the push
	// service may hold the message; a value below 1 is sent as 1. A network error returns an error
	// without the endpoint. A blocked address returns ErrBlockedAddress.
	Send(ctx context.Context, sub Subscription, plaintext []byte, ttlSeconds int) (Result, error)
}

// HTTPClient is the part of *http.Client that the sender uses.
type HTTPClient interface {
	Do(*http.Request) (*http.Response, error)
}

// Config holds the VAPID settings of config.Config (BR42).
type Config struct {
	PublicKey  string
	PrivateKey string
	// Subject is a mailto: or https: URI (RFC 8292 §2.1).
	Subject string
}

type sender struct {
	cfg    Config
	client HTTPClient
}

// New returns the Sender that signs with the VAPID pair. Pass NewHTTPClient() in production.
func New(cfg Config, client HTTPClient) (Sender, error) {
	if cfg.PublicKey == "" || cfg.PrivateKey == "" || cfg.Subject == "" {
		return nil, errors.New("push: the VAPID public key, private key, and subject are all required")
	}
	if client == nil {
		return nil, errors.New("push: an HTTP client is required")
	}
	return &sender{cfg: cfg, client: client}, nil
}

// maxAnswerBytes bounds what the sender reads of an answer: it needs the status and one header only.
const maxAnswerBytes = 4096

func (s *sender) Send(ctx context.Context, sub Subscription, plaintext []byte, ttlSeconds int) (Result, error) {
	// The library adds "mailto:" to every subject that does not start with "https:".
	subject := strings.TrimPrefix(s.cfg.Subject, "mailto:")
	resp, err := webpush.SendNotificationWithContext(ctx, plaintext,
		&webpush.Subscription{Endpoint: sub.Endpoint, Keys: webpush.Keys{P256dh: sub.P256dh, Auth: sub.Auth}},
		&webpush.Options{
			HTTPClient:      s.client,
			Subscriber:      subject,
			VAPIDPublicKey:  s.cfg.PublicKey,
			VAPIDPrivateKey: s.cfg.PrivateKey,
			TTL:             max(ttlSeconds, 1),
			Urgency:         webpush.UrgencyNormal,
		})
	if err != nil {
		return Result{}, withoutEndpoint(err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxAnswerBytes))
	return Result{StatusCode: resp.StatusCode, RetryAfter: retryAfter(resp.Header.Get("Retry-After"), time.Now())}, nil
}

// withoutEndpoint strips the request URL that *url.Error carries: the endpoint is a secret.
func withoutEndpoint(err error) error {
	if errors.Is(err, ErrBlockedAddress) {
		return ErrBlockedAddress
	}
	var uerr *url.Error
	if errors.As(err, &uerr) {
		if errors.Is(uerr.Err, ErrRedirectRefused) {
			return ErrRedirectRefused
		}
		if errors.Is(uerr.Err, context.Canceled) || errors.Is(uerr.Err, context.DeadlineExceeded) {
			return fmt.Errorf("push: request stopped: %w", uerr.Err)
		}
		return fmt.Errorf("push: request failed: %s", uerr.Err.Error())
	}
	return fmt.Errorf("push: send failed: %w", err)
}

// retryAfter reads the Retry-After header: whole seconds or an HTTP date (RFC 9110 §10.2.3).
// A missing, unreadable, negative, or past value gives 0.
func retryAfter(v string, now time.Time) time.Duration {
	if v == "" {
		return 0
	}
	if secs, err := strconv.Atoi(v); err == nil {
		return time.Duration(max(secs, 0)) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		return max(t.Sub(now), 0)
	}
	return 0
}
