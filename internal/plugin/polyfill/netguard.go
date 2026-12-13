package polyfill

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// IsBlockedIP reports whether ip refers to a local, private, link-local,
// multicast, unspecified, or carrier-grade NAT address that external plugin or
// artwork requests must not reach.
func IsBlockedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return true
	}
	if ip4 := ip.To4(); ip4 != nil {
		// Carrier-grade NAT 100.64.0.0/10 and benchmark/reserved blocks.
		if ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
			return true
		}
		if ip4[0] == 0 {
			return true
		}
	}
	return false
}

// ValidateExternalURL verifies that rawURL uses an allowed scheme (http/https
// or https-only when requireHTTPS is true) and does not directly target a
// loopback, local, or private host.
func ValidateExternalURL(rawURL string, requireHTTPS bool) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, fmt.Errorf("invalid URL: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if requireHTTPS {
		if scheme != "https" {
			return nil, fmt.Errorf("disallowed URL scheme %q (https required)", u.Scheme)
		}
	} else if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("disallowed URL scheme %q", u.Scheme)
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "" {
		return nil, fmt.Errorf("missing URL host")
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") ||
		strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return nil, fmt.Errorf("disallowed local host %q", host)
	}
	if ip := net.ParseIP(host); ip != nil && IsBlockedIP(ip) {
		return nil, fmt.Errorf("disallowed private or local IP %q", host)
	}
	return u, nil
}

// SafeDialContext resolves hostnames and refuses to connect to blocked IPs,
// dialing the verified IP directly to prevent DNS rebinding.
func SafeDialContext(dialer *net.Dialer) func(ctx context.Context, network, addr string) (net.Conn, error) {
	if dialer == nil {
		dialer = &net.Dialer{
			Timeout:   15 * time.Second,
			KeepAlive: 30 * time.Second,
		}
	}
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		if ip := net.ParseIP(host); ip != nil {
			if IsBlockedIP(ip) {
				return nil, fmt.Errorf("blocked connection to %s", ip.String())
			}
			return dialer.DialContext(ctx, network, addr)
		}
		ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, err
		}
		if len(ips) == 0 {
			return nil, fmt.Errorf("no IP addresses resolved for %q", host)
		}
		for _, ipAddr := range ips {
			if IsBlockedIP(ipAddr.IP) {
				return nil, fmt.Errorf("blocked connection to %q (%s)", host, ipAddr.IP.String())
			}
		}
		var lastErr error
		for _, ipAddr := range ips {
			target := net.JoinHostPort(ipAddr.IP.String(), port)
			conn, dialErr := dialer.DialContext(ctx, network, target)
			if dialErr == nil {
				return conn, nil
			}
			lastErr = dialErr
		}
		if lastErr == nil {
			lastErr = fmt.Errorf("failed to dial %q", host)
		}
		return nil, lastErr
	}
}

// NewSafeTransport creates an http.Transport that rejects connections to local
// and private IP ranges when dialing directly.
func NewSafeTransport() *http.Transport {
	base := http.DefaultTransport.(*http.Transport).Clone()
	base.DialContext = SafeDialContext(&net.Dialer{
		Timeout:   15 * time.Second,
		KeepAlive: 30 * time.Second,
	})
	return base
}

// SafeCheckRedirect enforces a maximum redirect count and validates every
// redirect hop against ValidateExternalURL.
func SafeCheckRedirect(maxRedirects int, requireHTTPS bool) func(req *http.Request, via []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		if maxRedirects >= 0 && len(via) > maxRedirects {
			return http.ErrUseLastResponse
		}
		if maxRedirects < 0 && len(via) >= 10 {
			return fmt.Errorf("stopped after 10 redirects")
		}
		if _, err := ValidateExternalURL(req.URL.String(), requireHTTPS); err != nil {
			return err
		}
		return nil
	}
}
