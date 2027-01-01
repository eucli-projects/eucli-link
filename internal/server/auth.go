package server

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"eucli-link/internal/exitcode"
	"eucli-link/internal/identity"
	"eucli-link/internal/protocol"
)

const (
	bearerPrefix      = "Bearer "
	pbkdf2Scheme      = "pbkdf2-sha256"
	pbkdf2Iterations  = 210000
	pbkdf2SaltBytes   = 16
	pbkdf2KeyBytes    = 32
	minAdminPassChars = 6
)

type ctxKey string

const (
	ctxAccountKey ctxKey = "account"
	ctxSessionKey ctxKey = "sessionToken"
)

// VerifyBearerHeader performs constant-time validation of an Authorization Bearer header.
func VerifyBearerHeader(expectedKey, authHeader string) bool {
	if expectedKey == "" || !strings.HasPrefix(authHeader, bearerPrefix) {
		return false
	}
	provided := authHeader[len(bearerPrefix):]
	if len(provided) != len(expectedKey) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(provided), []byte(expectedKey)) == 1
}

// HashPassword hashes an admin password with salted PBKDF2-HMAC-SHA256 (stdlib crypto/pbkdf2).
func HashPassword(password string) (string, error) {
	if len(strings.TrimSpace(password)) < minAdminPassChars {
		return "", exitcode.InvalidArg(fmt.Sprintf("管理员密码长度不得少于 %d 位", minAdminPassChars))
	}
	salt := make([]byte, pbkdf2SaltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", exitcode.InternalErr("生成密码盐失败", err)
	}
	derived, err := pbkdf2.Key(sha256.New, password, salt, pbkdf2Iterations, pbkdf2KeyBytes)
	if err != nil {
		return "", exitcode.InternalErr("派生密码哈希失败", err)
	}
	return fmt.Sprintf("%s$%d$%s$%s", pbkdf2Scheme, pbkdf2Iterations, hex.EncodeToString(salt), hex.EncodeToString(derived)), nil
}

// VerifyPassword verifies a plaintext password against a stored PBKDF2-SHA256 hash in constant time.
func VerifyPassword(storedHash, candidate string) bool {
	parts := strings.Split(storedHash, "$")
	if len(parts) != 4 || parts[0] != pbkdf2Scheme {
		return false
	}
	iters, err := strconv.Atoi(parts[1])
	if err != nil || iters < 10000 {
		return false
	}
	salt, err := hex.DecodeString(parts[2])
	if err != nil || len(salt) < 8 {
		return false
	}
	expected, err := hex.DecodeString(parts[3])
	if err != nil || len(expected) == 0 {
		return false
	}
	actual, err := pbkdf2.Key(sha256.New, candidate, salt, iters, len(expected))
	if err != nil || len(actual) != len(expected) {
		return false
	}
	return subtle.ConstantTimeCompare(actual, expected) == 1
}

func requireDynamicBearer(holder *ConfigHolder, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !VerifyBearerHeader(holder.AuthKey(), r.Header.Get("Authorization")) {
			writeJSONError(w, http.StatusUnauthorized, "UNAUTHORIZED", "缺少有效服务端 Bearer 接入密钥")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func requireAccount(st *Store, requireAdmin bool, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimSpace(r.Header.Get(identity.SessionTokenHeader))
		if token == "" {
			writeJSONError(w, http.StatusUnauthorized, "SESSION_REQUIRED", "缺少账号会话令牌（"+identity.SessionTokenHeader+"）")
			return
		}
		acc, err := st.AuthenticateSession(token)
		if err != nil {
			writeAppError(w, err)
			return
		}
		if requireAdmin && acc.Role != protocol.RoleAdmin {
			writeJSONError(w, http.StatusForbidden, "ADMIN_REQUIRED", "该操作仅限管理员账号执行")
			return
		}
		ctx := context.WithValue(r.Context(), ctxAccountKey, acc)
		ctx = context.WithValue(ctx, ctxSessionKey, token)
		next(w, r.WithContext(ctx))
	}
}

func accountFromCtx(ctx context.Context) protocol.Account {
	acc, _ := ctx.Value(ctxAccountKey).(protocol.Account)
	return acc
}

func sessionTokenFromCtx(ctx context.Context) string {
	tok, _ := ctx.Value(ctxSessionKey).(string)
	return tok
}
