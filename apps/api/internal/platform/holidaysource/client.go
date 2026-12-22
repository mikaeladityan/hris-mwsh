// Package holidaysource fetches the public holiday file and reads it into days. It is module-free (A08): the
// worker of the calendar module holds a Client and passes the years in.
//
// The URL is process configuration (S21, D01). No user, request, or Settings value reaches it. The client allows
// https only, refuses a non-public address at the dialer (so DNS rebinding fails too), follows no redirect, and
// bounds the time and the size of the response (S23).
package holidaysource

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/push"
)

// Errors of the client. A run stores a short code for each.
var (
	// ErrNotConfigured means the URL is empty. The run ends SKIPPED.
	ErrNotConfigured = errors.New("holidaysource: the source is not configured")
	// ErrUnsafeURL means the URL is not an https URL with a host and no user information.
	ErrUnsafeURL = errors.New("holidaysource: the source URL must be an https URL with a host")
	// ErrBlockedAddress means the host resolves to a non-public address.
	ErrBlockedAddress = push.ErrBlockedAddress
	// ErrRedirect means the source answered with a redirect. The client follows none.
	ErrRedirect = push.ErrRedirectRefused
	// ErrStatus means the source answered with a status other than 200.
	ErrStatus = errors.New("holidaysource: the source answered with an unexpected status")
	// ErrTooLarge means the body is larger than the cap.
	ErrTooLarge = errors.New("holidaysource: the response is larger than the size cap")
)

const dialTimeout = 5 * time.Second

// Config is the process configuration of the source.
type Config struct {
	URL      string
	Timeout  time.Duration
	MaxBytes int64
}

// Client fetches the one file.
type Client struct {
	url      string
	maxBytes int64
	http     *http.Client
}

// New checks the configuration and builds the client. An empty URL gives ErrNotConfigured.
func New(cfg Config) (*Client, error) {
	return newWithHTTP(cfg, newHTTPClient(cfg.Timeout))
}

// newHTTPClient is the client of the source: no proxy, a public-only dialer, no redirect, and a total time limit.
func newHTTPClient(timeout time.Duration) *http.Client {
	dialer := &net.Dialer{Timeout: dialTimeout, Control: push.ControlPublicOnly}
	return &http.Client{
		Timeout:       timeout,
		CheckRedirect: push.RefuseRedirect,
		Transport: &http.Transport{
			Proxy:               nil,
			DialContext:         dialer.DialContext,
			TLSHandshakeTimeout: dialTimeout,
			MaxIdleConns:        2,
			IdleConnTimeout:     30 * time.Second,
			ForceAttemptHTTP2:   true,
		},
	}
}

func newWithHTTP(cfg Config, hc *http.Client) (*Client, error) {
	if cfg.URL == "" {
		return nil, ErrNotConfigured
	}
	u, err := url.Parse(cfg.URL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return nil, ErrUnsafeURL
	}
	if cfg.Timeout <= 0 || cfg.MaxBytes <= 0 {
		return nil, fmt.Errorf("holidaysource: timeout and size cap must be positive")
	}
	return &Client{url: u.String(), maxBytes: cfg.MaxBytes, http: hc}, nil
}

// Host is the host name of the source, for the status screen. It never holds the path.
func (c *Client) Host() string {
	u, err := url.Parse(c.url)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// Fetch downloads the file. The request carries no header that holds user data.
func (c *Client) Fetch(ctx context.Context) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return nil, fmt.Errorf("holidaysource: build request: %w", err)
	}
	req.Header.Set("Accept", "text/calendar, text/plain;q=0.5")
	req.Header.Set("User-Agent", "holiday-sync")
	resp, err := c.http.Do(req)
	if err != nil {
		if errors.Is(err, push.ErrRedirectRefused) {
			return nil, ErrRedirect
		}
		if errors.Is(err, push.ErrBlockedAddress) {
			return nil, ErrBlockedAddress
		}
		return nil, fmt.Errorf("holidaysource: fetch: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: %s", ErrStatus, strconv.Itoa(resp.StatusCode))
	}
	if resp.ContentLength > c.maxBytes {
		return nil, ErrTooLarge
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, c.maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("holidaysource: read body: %w", err)
	}
	if int64(len(body)) > c.maxBytes {
		return nil, ErrTooLarge
	}
	return body, nil
}
