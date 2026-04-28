package middleware

import (
	"context"
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/gorilla/csrf"
)

type TransportSecurityConfig struct {
	ForceHTTPS        bool
	HSTSMaxAge        int
	TrustedProxyCIDRs []string
}

func TransportSecurity(config TransportSecurityConfig) func(http.Handler) http.Handler {
	trustedProxyNets := parseCIDRList(config.TrustedProxyCIDRs)
	hstsValue := buildHSTSValue(config.HSTSMaxAge)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			isSecure := requestIsHTTPS(r, trustedProxyNets)
			if config.ForceHTTPS && !isSecure {
				target := "https://" + requestHost(r) + r.URL.RequestURI()
				http.Redirect(w, r, target, http.StatusPermanentRedirect)
				return
			}

			if !isSecure {
				r = r.WithContext(context.WithValue(r.Context(), csrf.PlaintextHTTPContextKey, true))
			}

			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("X-Frame-Options", "SAMEORIGIN")
			w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
			w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
			w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
			w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
			if isSecure && hstsValue != "" {
				w.Header().Set("Strict-Transport-Security", hstsValue)
			}

			next.ServeHTTP(w, r)
		})
	}
}

func requestIsHTTPS(r *http.Request, trustedProxyNets []*net.IPNet) bool {
	if r.TLS != nil {
		return true
	}

	remoteIP := extractIP(r.RemoteAddr)
	if remoteIP == nil || !ipInNetworks(remoteIP, trustedProxyNets) {
		return false
	}

	forwardedProto := strings.TrimSpace(r.Header.Get("X-Forwarded-Proto"))
	if forwardedProto == "" {
		return false
	}

	return strings.EqualFold(strings.TrimSpace(strings.Split(forwardedProto, ",")[0]), "https")
}

func buildHSTSValue(maxAge int) string {
	if maxAge <= 0 {
		return ""
	}
	return "max-age=" + strconv.Itoa(maxAge) + "; includeSubDomains"
}

func requestHost(r *http.Request) string {
	host := strings.TrimSpace(r.Host)
	if host != "" {
		return host
	}
	return strings.TrimSpace(r.URL.Host)
}
