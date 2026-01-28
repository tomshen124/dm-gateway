package security

import (
    "context"
    "crypto/sha256"
    "encoding/hex"
)

type ctxKey string

const authInfoKey ctxKey = "dm-gateway-authinfo"

// AuthInfo carries minimal authentication info for logging.
type AuthInfo struct {
    KeyID   string // short fingerprint of API key
    KeyType string // read|write|unknown
}

func keyFingerprint(k string) string {
    if k == "" {
        return ""
    }
    sum := sha256.Sum256([]byte(k))
    // use first 12 hex chars as short id
    h := hex.EncodeToString(sum[:])
    if len(h) > 12 {
        return h[:12]
    }
    return h
}

func withAuthInfo(ctx context.Context, info AuthInfo) context.Context {
    return context.WithValue(ctx, authInfoKey, info)
}

// GetAuthInfo returns AuthInfo stored in request context.
func GetAuthInfo(ctx context.Context) AuthInfo {
    v := ctx.Value(authInfoKey)
    if v == nil {
        return AuthInfo{}
    }
    if ai, ok := v.(AuthInfo); ok {
        return ai
    }
    return AuthInfo{}
}

