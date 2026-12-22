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
var specialUsePrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),          // RFC 1122 "this network"
	netip.MustParsePrefix("100.64.0.0/10"),      // RFC 6598 carrier-grade NAT
	netip.MustParsePrefix("192.0.0.0/24"),       // RFC 6890 IETF protocol assignments
	netip.MustParsePrefix("198.18.0.0/15"),      // RFC 2544 benchmarking
	netip.MustParsePrefix("240.0.0.0/4"),        // RFC 1112 reserved
	netip.MustParsePrefix("255.255.255.255/32"), // RFC 919 limited broadcast
	netip.MustParsePrefix("2001:db8::/32"),      // RFC 3849 documentation
	netip.MustParsePrefix("::/96"),              // RFC 4291 IPv4-compatible, deprecated
}

var (
	nat64Prefix = netip.MustParsePrefix("64:ff9b::/96") // RFC 6052 well-known NAT64 prefix
	sixToFour   = netip.MustParsePrefix("2002::/16")    // RFC 3056 6to4
)

// embeddedIPv4 returns the IPv4 address that a NAT64 or 6to4 address carries. A gateway for these
// prefixes sends the packet to that IPv4 address, so it must be public too (S21).
func embeddedIPv4(addr netip.Addr) (netip.Addr, bool) {
	b := addr.As16()
	switch {
	case nat64Prefix.Contains(addr):
		return netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]}), true
	case sixToFour.Contains(addr):
		return netip.AddrFrom4([4]byte{b[2], b[3], b[4], b[5]}), true
	}
	return netip.Addr{}, false
}

// nonPublic reports whether the address is outside the public internet.
func nonPublic(addr netip.Addr) bool {
	if addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() ||
		addr.IsInterfaceLocalMulticast() || addr.IsMulticast() || addr.IsUnspecified() {
		return true
	}
	for _, p := range specialUsePrefixes {
		if p.Contains(addr) {
			return true
		}
	}
	if v4, ok := embeddedIPv4(addr); ok {
		return nonPublic(v4)
	}
	return false
}

// ControlPublicOnly is a net.Dialer Control function. The dialer calls it after name resolution with
// the address that the socket will use, so it also stops DNS rebinding (BR37). It refuses loopback,
// private (RFC 1918), link-local, unique-local, unspecified, multicast, and the special-use ranges of
// specialUsePrefixes. An address of the NAT64 prefix 64:ff9b::/96 or of 6to4 2002::/16 is refused when its
// embedded IPv4 address is not public. An address it cannot read is refused too (fail closed).
func ControlPublicOnly(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return fmt.Errorf("%w: unreadable address", ErrBlockedAddress)
	}
	addr := ap.Addr().Unmap()
	if addr.Zone() != "" {
		addr = addr.WithZone("")
	}
	if nonPublic(addr) {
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
