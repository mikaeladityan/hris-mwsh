// Package push sends Web Push messages (RFC 8030, RFC 8291, RFC 8292) and builds their payload.
// It is module-free (A08): the workers of a module hold a Sender and pass the data in.
//
// The endpoint of a subscription comes from a browser, so it is untrusted. NewHTTPClient builds the
// client that reaches it: a dialer that refuses a non-public address and no redirect (BR37).
package push

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"
)

// ErrBlockedAddress means the host of an endpoint resolved to a non-public address. The send did not
// leave the server. The worker deletes the subscription (AC57).
var ErrBlockedAddress = errors.New("push: the endpoint resolves to a non-public address")

// ErrRedirectRefused means the push service answered with a redirect. The client follows none.
var ErrRedirectRefused = errors.New("push: the push service answered with a redirect")

const (
	requestTimeout = 10 * time.Second
	dialTimeout    = 5 * time.Second
)

// Address ranges that the Go classifiers do not cover.
var (
	sharedAddressSpace = netip.MustParsePrefix("100.64.0.0/10") // RFC 6598 carrier-grade NAT
	thisNetwork        = netip.MustParsePrefix("0.0.0.0/8")     // RFC 1122 "this network"
)

// ControlPublicOnly is a net.Dialer Control function. The dialer calls it after name resolution with
// the address that the socket will use, so it also stops DNS rebinding (BR37). It refuses loopback,
// private (RFC 1918), link-local, unique-local, unspecified, multicast, and 100.64.0.0/10 addresses.
// An address it cannot read is refused too (fail closed).
func ControlPublicOnly(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return fmt.Errorf("%w: unreadable address", ErrBlockedAddress)
	}
	addr := ap.Addr().Unmap()
	if addr.Zone() != "" {
		addr = addr.WithZone("")
	}
	if addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() ||
		addr.IsInterfaceLocalMulticast() || addr.IsMulticast() || addr.IsUnspecified() ||
		sharedAddressSpace.Contains(addr) || thisNetwork.Contains(addr) {
		return ErrBlockedAddress
	}
	return nil
}

// RefuseRedirect is the CheckRedirect function of the push client. It refuses every redirect.
func RefuseRedirect(*http.Request, []*http.Request) error { return ErrRedirectRefused }

// NewHTTPClient builds the one client that the process uses for push services (A06). The transport
// has no proxy: a proxy would hide the real address from the dialer.
func NewHTTPClient() *http.Client {
	dialer := &net.Dialer{Timeout: dialTimeout, Control: ControlPublicOnly}
	return &http.Client{
		Timeout:       requestTimeout,
		CheckRedirect: RefuseRedirect,
		Transport: &http.Transport{
			Proxy:               nil,
			DialContext:         dialer.DialContext,
			TLSHandshakeTimeout: dialTimeout,
			MaxIdleConns:        20,
			IdleConnTimeout:     30 * time.Second,
			ForceAttemptHTTP2:   true,
		},
	}
}
