package api

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/netmonitor/netmonitor/internal/auth"
)

var errBlockedTarget = errors.New("destino no permitido")

var blockedToolCIDRs = mustParseCIDRs(
	"169.254.0.0/16",     // link-local (incluye metadata 169.254.169.254)
	"100.100.100.200/32", // metadata Alibaba Cloud
	"fd00:ec2::254/128",  // metadata IPv6 AWS
	"fe80::/10",          // link-local IPv6
)

func mustParseCIDRs(values ...string) []*net.IPNet {
	out := make([]*net.IPNet, 0, len(values))
	for _, raw := range values {
		_, ipnet, err := net.ParseCIDR(raw)
		if err == nil {
			out = append(out, ipnet)
		}
	}
	return out
}

func isBlockedToolIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		ip = v4
	}
	if ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
		return true
	}
	for _, cidr := range blockedToolCIDRs {
		if cidr.Contains(ip) {
			return true
		}
	}
	return false
}

func resolveAllowedIPs(ctx context.Context, host string) ([]net.IP, error) {
	host = strings.TrimSpace(host)
	if host == "" {
		return nil, fmt.Errorf("host vacío")
	}
	if ip := net.ParseIP(host); ip != nil {
		if isBlockedToolIP(ip) {
			return nil, errBlockedTarget
		}
		return []net.IP{ip}, nil
	}
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	ips := make([]net.IP, 0, len(addrs))
	for _, addr := range addrs {
		if isBlockedToolIP(addr.IP) {
			return nil, errBlockedTarget
		}
		ips = append(ips, addr.IP)
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("sin direcciones para %s", host)
	}
	return ips, nil
}

func validateToolURL(ctx context.Context, raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil {
		return err
	}
	host := parsed.Hostname()
	if host == "" {
		return fmt.Errorf("URL sin host")
	}
	_, err = resolveAllowedIPs(ctx, host)
	return err
}

// safeToolDialContext re-resolves and validates every address right before
// connecting, protecting against redirects and DNS rebinding to metadata IPs.
func safeToolDialContext(timeout time.Duration) func(ctx context.Context, network, addr string) (net.Conn, error) {
	dialer := &net.Dialer{Timeout: timeout}
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		ips, err := resolveAllowedIPs(ctx, host)
		if err != nil {
			return nil, err
		}
		var lastErr error
		for _, ip := range ips {
			conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
			if err == nil {
				return conn, nil
			}
			lastErr = err
		}
		if lastErr != nil {
			return nil, lastErr
		}
		return nil, fmt.Errorf("no se pudo conectar a %s", host)
	}
}

func (s *Server) allowToolRequest(w http.ResponseWriter, r *http.Request) bool {
	user, _ := auth.UserFrom(r.Context())
	limit := 60
	if user.Role == "admin" {
		limit = 240
	}
	key := user.Username
	if key == "" {
		key = loginClientIP(r)
	}
	if ok, retry := s.tools.Allow("tool:"+key, limit, time.Minute); !ok {
		secs := int(retry.Seconds()) + 1
		if secs < 1 {
			secs = 1
		}
		w.Header().Set("Retry-After", fmt.Sprintf("%d", secs))
		writeError(w, http.StatusTooManyRequests, "demasiadas peticiones a herramientas; inténtalo de nuevo más tarde")
		return false
	}
	return true
}
