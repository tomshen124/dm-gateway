package security

import (
	"net"
	"net/http"
	"strings"
	"sync"

	"dm-gateway/internal/config"
	"dm-gateway/internal/logging"
)

// ipWhitelist holds parsed IP whitelist configuration with thread-safe reloading support
type ipWhitelist struct {
	mu         sync.RWMutex
	cidrs      []*net.IPNet
	ips        []net.IP
	allowAll   bool
	rawConfig  string // track config string to detect changes
}

var whitelist ipWhitelist

// parseAllowedIPs parses the allowed IPs configuration string.
// It's safe to call multiple times - will only re-parse if config changes.
func parseAllowedIPs(allowed string) {
	whitelist.mu.Lock()
	defer whitelist.mu.Unlock()

	// Skip parsing if config hasn't changed
	if whitelist.rawConfig == allowed {
		return
	}

	// Reset state for new config
	whitelist.cidrs = nil
	whitelist.ips = nil
	whitelist.allowAll = false
	whitelist.rawConfig = allowed

	s := strings.TrimSpace(allowed)
	if s == "" {
		whitelist.allowAll = true
		return
	}

	parts := strings.Split(s, ",")
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if ip := net.ParseIP(p); ip != nil {
			whitelist.ips = append(whitelist.ips, ip)
			continue
		}
		if _, cidr, err := net.ParseCIDR(p); err == nil {
			whitelist.cidrs = append(whitelist.cidrs, cidr)
		}
	}
}

// ReloadIPWhitelist forces a reload of the IP whitelist from the given config.
// This can be called to trigger a hot reload of IP whitelist settings.
func ReloadIPWhitelist(allowed string) {
	// Clear the rawConfig to force re-parse
	whitelist.mu.Lock()
	whitelist.rawConfig = ""
	whitelist.mu.Unlock()

	parseAllowedIPs(allowed)
	logging.Infow("ip_whitelist_reloaded", "ips", len(whitelist.ips), "cidrs", len(whitelist.cidrs), "allow_all", whitelist.allowAll)
}

func clientIP(cfg config.Config, r *http.Request) net.IP {
	if cfg.TrustProxy {
		// X-Forwarded-For: client, proxy1, proxy2
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			first := strings.TrimSpace(strings.Split(xff, ",")[0])
			if ip := net.ParseIP(first); ip != nil {
				return ip
			}
		}
		if xr := strings.TrimSpace(r.Header.Get("X-Real-IP")); xr != "" {
			if ip := net.ParseIP(xr); ip != nil {
				return ip
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		// In case RemoteAddr is not host:port
		return net.ParseIP(r.RemoteAddr)
	}
	return net.ParseIP(host)
}

func ipAllowed(cfg config.Config, r *http.Request) bool {
	parseAllowedIPs(cfg.AllowedIPs)

	whitelist.mu.RLock()
	defer whitelist.mu.RUnlock()

	if whitelist.allowAll {
		return true
	}

	cip := clientIP(cfg, r)
	if cip == nil {
		return false
	}

	for _, ip := range whitelist.ips {
		if ip.Equal(cip) {
			return true
		}
	}
	for _, c := range whitelist.cidrs {
		if c.Contains(cip) {
			return true
		}
	}
	return false
}

func ValidateAPIKey(cfg config.Config, r *http.Request) bool {
	apiKey := strings.TrimSpace(r.Header.Get("X-API-Key"))
	if apiKey == "" {
		return false
	}
	// Any valid key (read or write) authenticates the caller; authorization for writes is handled at handler level
	if apiKey == cfg.APIKey {
		return true
	}
	if cfg.APIKeyWrite != "" && apiKey == cfg.APIKeyWrite {
		return true
	}
	return false
}

func RequireAuth(cfg config.Config, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !ipAllowed(cfg, r) {
			logging.Warnw("ip_forbidden", "remote", r.RemoteAddr, "xff", r.Header.Get("X-Forwarded-For"))
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		providedKey := strings.TrimSpace(r.Header.Get("X-API-Key"))
		if !ValidateAPIKey(cfg, r) {
			logging.Warnw("invalid_api_key", "remote", r.RemoteAddr)
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		// attach minimal auth info into context for downstream logging
		keyType := "unknown"
		if cfg.APIKeyWrite != "" && providedKey == cfg.APIKeyWrite {
			keyType = "write"
		} else if providedKey == cfg.APIKey {
			keyType = "read"
		} else if cfg.APIKeyWrite == "" && providedKey == cfg.APIKey {
			keyType = "read"
		}
		ai := AuthInfo{KeyID: keyFingerprint(providedKey), KeyType: keyType}
		ctx := withAuthInfo(r.Context(), ai)
		next(w, r.WithContext(ctx))
	}
}
