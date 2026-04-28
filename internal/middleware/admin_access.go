package middleware

import (
	"log"
	"net"
	"net/http"
	"strings"
)

func AdminAccessGuard(allowedCIDRs []string, trustedProxyCIDRs []string) func(http.Handler) http.Handler {
	allowedNets := parseCIDRList(allowedCIDRs)
	trustedProxyNets := parseCIDRList(trustedProxyCIDRs)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			clientIP := resolveClientIP(r, trustedProxyNets)
			if clientIP == nil || !isAdminClientAllowed(clientIP, allowedNets) {
				if prefersHTML(r) {
					http.NotFound(w, r)
					return
				}

				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`{"error":"后台访问受限"}`))
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func parseCIDRList(values []string) []*net.IPNet {
	result := make([]*net.IPNet, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}

		if !strings.Contains(value, "/") {
			if parsedIP := net.ParseIP(value); parsedIP != nil {
				if parsedIP.To4() != nil {
					value += "/32"
				} else {
					value += "/128"
				}
			}
		}

		_, network, err := net.ParseCIDR(value)
		if err != nil {
			log.Printf("skip invalid CIDR %q: %v", value, err)
			continue
		}
		result = append(result, network)
	}
	return result
}

func resolveClientIP(r *http.Request, trustedProxyNets []*net.IPNet) net.IP {
	remoteIP := extractIP(r.RemoteAddr)
	if remoteIP == nil {
		return nil
	}

	if !ipInNetworks(remoteIP, trustedProxyNets) {
		return remoteIP
	}

	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		parts := strings.Split(forwarded, ",")
		for _, part := range parts {
			if candidate := net.ParseIP(strings.TrimSpace(part)); candidate != nil {
				return candidate
			}
		}
	}

	if realIP := net.ParseIP(strings.TrimSpace(r.Header.Get("X-Real-IP"))); realIP != nil {
		return realIP
	}

	return remoteIP
}

func extractIP(remoteAddr string) net.IP {
	host, _, err := net.SplitHostPort(strings.TrimSpace(remoteAddr))
	if err == nil {
		return net.ParseIP(host)
	}
	return net.ParseIP(strings.TrimSpace(remoteAddr))
}

func ipInNetworks(ip net.IP, networks []*net.IPNet) bool {
	for _, network := range networks {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}

func isAdminClientAllowed(ip net.IP, allowedNets []*net.IPNet) bool {
	if ip == nil {
		return false
	}
	if ip.IsLoopback() || ip.IsPrivate() {
		return true
	}
	return ipInNetworks(ip, allowedNets)
}
