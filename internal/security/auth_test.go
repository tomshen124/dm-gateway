package security

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"dm-gateway/internal/config"
)

func resetWhitelist() {
	whitelist.mu.Lock()
	whitelist.cidrs = nil
	whitelist.ips = nil
	whitelist.allowAll = false
	whitelist.rawConfig = "\x00" // Use sentinel value to force re-parse
	whitelist.mu.Unlock()
}

func TestValidateAPIKey_ReadKey(t *testing.T) {
	cfg := config.Config{
		APIKey:      "read-key",
		APIKeyWrite: "write-key",
	}

	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("X-API-Key", "read-key")

	if !ValidateAPIKey(cfg, req) {
		t.Error("expected valid for read key")
	}
}

func TestValidateAPIKey_WriteKey(t *testing.T) {
	cfg := config.Config{
		APIKey:      "read-key",
		APIKeyWrite: "write-key",
	}

	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("X-API-Key", "write-key")

	if !ValidateAPIKey(cfg, req) {
		t.Error("expected valid for write key")
	}
}

func TestValidateAPIKey_InvalidKey(t *testing.T) {
	cfg := config.Config{
		APIKey:      "read-key",
		APIKeyWrite: "write-key",
	}

	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("X-API-Key", "invalid-key")

	if ValidateAPIKey(cfg, req) {
		t.Error("expected invalid for wrong key")
	}
}

func TestValidateAPIKey_EmptyKey(t *testing.T) {
	cfg := config.Config{
		APIKey: "read-key",
	}

	req := httptest.NewRequest("GET", "/", nil)
	// No X-API-Key header

	if ValidateAPIKey(cfg, req) {
		t.Error("expected invalid for missing key")
	}
}

func TestValidateAPIKey_NoWriteKeyConfigured(t *testing.T) {
	cfg := config.Config{
		APIKey:      "main-key",
		APIKeyWrite: "", // no write key
	}

	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("X-API-Key", "main-key")

	if !ValidateAPIKey(cfg, req) {
		t.Error("expected valid when using main key with no write key configured")
	}
}

func TestIPAllowed_EmptyWhitelist(t *testing.T) {
	resetWhitelist()
	cfg := config.Config{
		AllowedIPs: "", // empty = allow all
	}

	// Parse explicitly
	parseAllowedIPs(cfg.AllowedIPs)

	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "192.168.1.100:12345"

	if !ipAllowed(cfg, req) {
		t.Error("expected allowed when whitelist is empty")
	}
}

func TestIPAllowed_SpecificIP(t *testing.T) {
	resetWhitelist()
	cfg := config.Config{
		AllowedIPs: "192.168.1.100",
	}

	// Allowed IP
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "192.168.1.100:12345"
	if !ipAllowed(cfg, req) {
		t.Error("expected allowed for whitelisted IP")
	}

	// Reset to test different IP
	resetWhitelist()
	cfg.AllowedIPs = "192.168.1.100"

	// Not allowed IP
	req2 := httptest.NewRequest("GET", "/", nil)
	req2.RemoteAddr = "192.168.1.200:12345"
	if ipAllowed(cfg, req2) {
		t.Error("expected denied for non-whitelisted IP")
	}
}

func TestIPAllowed_CIDR(t *testing.T) {
	resetWhitelist()
	cfg := config.Config{
		AllowedIPs: "192.168.1.0/24",
	}

	// IP in range
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "192.168.1.50:12345"
	if !ipAllowed(cfg, req) {
		t.Error("expected allowed for IP in CIDR range")
	}

	// Reset to test different IP
	resetWhitelist()
	cfg.AllowedIPs = "192.168.1.0/24"

	// IP out of range
	req2 := httptest.NewRequest("GET", "/", nil)
	req2.RemoteAddr = "192.168.2.50:12345"
	if ipAllowed(cfg, req2) {
		t.Error("expected denied for IP outside CIDR range")
	}
}

func TestIPAllowed_MultipleEntries(t *testing.T) {
	resetWhitelist()
	cfg := config.Config{
		AllowedIPs: "192.168.1.100, 10.0.0.0/8, 172.16.0.1",
	}

	tests := []struct {
		remoteAddr string
		allowed    bool
	}{
		{"192.168.1.100:12345", true},
		{"10.5.5.5:12345", true},
		{"172.16.0.1:12345", true},
		{"192.168.1.200:12345", false},
		{"11.0.0.1:12345", false},
	}

	for _, tt := range tests {
		resetWhitelist()
		cfg.AllowedIPs = "192.168.1.100, 10.0.0.0/8, 172.16.0.1"

		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = tt.remoteAddr

		got := ipAllowed(cfg, req)
		if got != tt.allowed {
			t.Errorf("ipAllowed for %s = %v, want %v", tt.remoteAddr, got, tt.allowed)
		}
	}
}

func TestIPAllowed_TrustProxy_XForwardedFor(t *testing.T) {
	resetWhitelist()
	cfg := config.Config{
		AllowedIPs: "192.168.1.100",
		TrustProxy: true,
	}

	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "10.0.0.1:12345" // proxy IP
	req.Header.Set("X-Forwarded-For", "192.168.1.100, 10.0.0.1")

	if !ipAllowed(cfg, req) {
		t.Error("expected allowed when X-Forwarded-For contains whitelisted IP")
	}
}

func TestIPAllowed_TrustProxy_XRealIP(t *testing.T) {
	resetWhitelist()
	cfg := config.Config{
		AllowedIPs: "192.168.1.100",
		TrustProxy: true,
	}

	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "10.0.0.1:12345"
	req.Header.Set("X-Real-IP", "192.168.1.100")

	if !ipAllowed(cfg, req) {
		t.Error("expected allowed when X-Real-IP is whitelisted")
	}
}

func TestIPAllowed_NoTrustProxy(t *testing.T) {
	resetWhitelist()
	cfg := config.Config{
		AllowedIPs: "192.168.1.100",
		TrustProxy: false, // don't trust proxy headers
	}

	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "10.0.0.1:12345" // actual client
	req.Header.Set("X-Forwarded-For", "192.168.1.100") // should be ignored

	if ipAllowed(cfg, req) {
		t.Error("expected denied when TrustProxy=false and RemoteAddr doesn't match")
	}
}

func TestReloadIPWhitelist(t *testing.T) {
	resetWhitelist()

	// Initial config
	parseAllowedIPs("192.168.1.100")

	cfg := config.Config{
		AllowedIPs: "192.168.1.100",
	}

	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "192.168.1.100:12345"
	if !ipAllowed(cfg, req) {
		t.Error("initial whitelist should allow IP")
	}

	// Reload with new config
	ReloadIPWhitelist("10.0.0.0/8")

	cfg.AllowedIPs = "10.0.0.0/8"

	req2 := httptest.NewRequest("GET", "/", nil)
	req2.RemoteAddr = "10.5.5.5:12345"
	if !ipAllowed(cfg, req2) {
		t.Error("reloaded whitelist should allow new IP")
	}

	req3 := httptest.NewRequest("GET", "/", nil)
	req3.RemoteAddr = "192.168.1.100:12345"
	if ipAllowed(cfg, req3) {
		t.Error("reloaded whitelist should deny old IP")
	}
}

func TestRequireAuth_ValidRequest(t *testing.T) {
	resetWhitelist()
	cfg := config.Config{
		APIKey:     "test-key",
		AllowedIPs: "",
	}

	// Pre-parse to ensure allowAll is set
	parseAllowedIPs(cfg.AllowedIPs)

	handler := RequireAuth(cfg, func(w http.ResponseWriter, r *http.Request) {
		ai := GetAuthInfo(r.Context())
		if ai.KeyType != "read" {
			t.Errorf("expected KeyType='read', got %q", ai.KeyType)
		}
		w.WriteHeader(http.StatusOK)
	})

	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("X-API-Key", "test-key")
	req.RemoteAddr = "192.168.1.100:12345"
	w := httptest.NewRecorder()

	handler(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}
}

func TestRequireAuth_InvalidAPIKey(t *testing.T) {
	resetWhitelist()
	cfg := config.Config{
		APIKey:     "test-key",
		AllowedIPs: "",
	}

	// Pre-parse to ensure allowAll is set
	parseAllowedIPs(cfg.AllowedIPs)

	handler := RequireAuth(cfg, func(w http.ResponseWriter, r *http.Request) {
		t.Error("handler should not be called for invalid key")
	})

	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("X-API-Key", "wrong-key")
	req.RemoteAddr = "192.168.1.100:12345"
	w := httptest.NewRecorder()

	handler(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected status 401, got %d", w.Code)
	}
}

func TestRequireAuth_IPForbidden(t *testing.T) {
	resetWhitelist()
	cfg := config.Config{
		APIKey:     "test-key",
		AllowedIPs: "10.0.0.1",
	}

	handler := RequireAuth(cfg, func(w http.ResponseWriter, r *http.Request) {
		t.Error("handler should not be called for forbidden IP")
	})

	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("X-API-Key", "test-key")
	req.RemoteAddr = "192.168.1.100:12345" // not in whitelist
	w := httptest.NewRecorder()

	handler(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("expected status 403, got %d", w.Code)
	}
}

func TestGetAuthInfo_Empty(t *testing.T) {
	ctx := context.Background()
	ai := GetAuthInfo(ctx)

	if ai.KeyID != "" || ai.KeyType != "" {
		t.Error("expected empty AuthInfo for context without auth")
	}
}

func TestKeyFingerprint(t *testing.T) {
	// Same key should produce same fingerprint
	fp1 := keyFingerprint("test-key")
	fp2 := keyFingerprint("test-key")
	if fp1 != fp2 {
		t.Error("same key should produce same fingerprint")
	}

	// Different keys should produce different fingerprints
	fp3 := keyFingerprint("other-key")
	if fp1 == fp3 {
		t.Error("different keys should produce different fingerprints")
	}

	// Empty key
	fp4 := keyFingerprint("")
	if fp4 != "" {
		t.Error("empty key should produce empty fingerprint")
	}

	// Fingerprint should be 12 chars
	if len(fp1) != 12 {
		t.Errorf("expected fingerprint length 12, got %d", len(fp1))
	}
}

func TestClientIP_RemoteAddr(t *testing.T) {
	cfg := config.Config{TrustProxy: false}

	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "192.168.1.100:12345"

	ip := clientIP(cfg, req)
	if ip == nil || ip.String() != "192.168.1.100" {
		t.Errorf("expected IP 192.168.1.100, got %v", ip)
	}
}

func TestClientIP_RemoteAddrNoPort(t *testing.T) {
	cfg := config.Config{TrustProxy: false}

	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "192.168.1.100" // no port

	ip := clientIP(cfg, req)
	if ip == nil || ip.String() != "192.168.1.100" {
		t.Errorf("expected IP 192.168.1.100, got %v", ip)
	}
}
