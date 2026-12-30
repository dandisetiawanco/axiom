package security

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// ValidateOutboundURL enforces SSRF protection:
// - Only http/https schemes allowed
// - Resolves host IPs and blocks loopback, RFC1918 private, link-local, cloud metadata, and multicast ranges
// - Explicitly allows loopback/local dev host:port pairs only when present in allowedLocalEndpoints
func ValidateOutboundURL(ctx context.Context, rawURL string, allowedLocalEndpoints []string) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return fmt.Errorf("invalid URL: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("blocked URL scheme %q: only http and https are allowed", u.Scheme)
	}
	host := u.Hostname()
	if host == "" {
		return fmt.Errorf("URL host is required")
	}
	port := u.Port()
	if port == "" {
		if scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	hostPort := strings.ToLower(net.JoinHostPort(host, port))
	hostLower := strings.ToLower(host)

	// Explicitly approved local development endpoints bypass loopback restriction only
	for _, entry := range allowedLocalEndpoints {
		e := strings.ToLower(strings.TrimSpace(entry))
		if e == "" {
			continue
		}
		if e == hostPort || e == hostLower {
			return nil
		}
	}

	if hostLower == "localhost" || strings.HasSuffix(hostLower, ".local") || strings.HasSuffix(hostLower, ".internal") {
		return fmt.Errorf("blocked private/local host %q: add %q to Approved Local Dev Endpoints in Security Center to allow", host, hostPort)
	}

	// Check literal IP first
	if ip := net.ParseIP(host); ip != nil {
		if isBlockedIP(ip) {
			return fmt.Errorf("blocked non-public IP %s (SSRF protection). Approve %s in Security Center if this is a trusted local dev endpoint", ip.String(), hostPort)
		}
		return nil
	}

	lookupCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupIPAddr(lookupCtx, host)
	if err != nil {
		return fmt.Errorf("DNS resolution failed for %q: %w", host, err)
	}
	for _, addr := range ips {
		if isBlockedIP(addr.IP) {
			return fmt.Errorf("host %q resolved to blocked private/internal IP %s (SSRF protection)", host, addr.IP.String())
		}
	}
	return nil
}

func isBlockedIP(ip net.IP) bool {
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return true
	}
	// Block CGNAT 100.64.0.0/10 and cloud metadata 169.254.169.254
	if ip4 := ip.To4(); ip4 != nil {
		if ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
			return true
		}
		if ip4[0] == 169 && ip4[1] == 254 {
			return true
		}
		if ip4[0] == 0 {
			return true
		}
	}
	return false
}

// NewSSRFProtectedClient returns an HTTP client that re-validates every redirect target
// and verifies the dialed IP address before establishing a TCP connection.
func NewSSRFProtectedClient(timeout time.Duration, allowedLocalEndpoints []string) *http.Client {
	dialer := &net.Dialer{
		Timeout:   min(timeout, 10*time.Second),
		KeepAlive: 30 * time.Second,
	}
	allowCopy := slices.Clone(allowedLocalEndpoints)

	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			if err := ValidateOutboundURL(ctx, "http://"+net.JoinHostPort(host, port), allowCopy); err != nil {
				return nil, err
			}
			return dialer.DialContext(ctx, network, addr)
		},
		MaxIdleConns:        16,
		IdleConnTimeout:     30 * time.Second,
		TLSHandshakeTimeout: 8 * time.Second,
	}

	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("stopped after 5 redirects")
			}
			return ValidateOutboundURL(req.Context(), req.URL.String(), allowCopy)
		},
	}
}
