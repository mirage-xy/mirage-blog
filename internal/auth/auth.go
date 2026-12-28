// Package auth 管密码、会话 ID 和 CSRF。
// 它不碰 HTTP。Cookie 怎么写由 web 层决定。
package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// bcryptCost 至少 12。个人站登录不频繁，慢一点换更难撞库。
const bcryptCost = 12

// CSRFTTL 是表单令牌的有效期。
const CSRFTTL = 4 * time.Hour

// HashPassword 生成密码哈希。
func HashPassword(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return string(b), nil
}

// CheckPassword 比对密码。用户不存在时也该走一次比对，避免响应时间把用户名泄出去。
func CheckPassword(hash, password string) bool {
	if hash == "" {
		hash = dummyHash
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// dummyHash 是一个固定哈希，只用来在用户不存在时消耗同等时间。
var dummyHash = func() string {
	h, err := bcrypt.GenerateFromPassword([]byte("mirage-dummy-password"), bcryptCost)
	if err != nil {
		panic(err)
	}
	return string(h)
}()

// NewID 返回 32 字节的十六进制随机串，给会话和分享 token 用。
func NewID() (string, error) {
	var buf [32]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", fmt.Errorf("random id: %w", err)
	}
	return hex.EncodeToString(buf[:]), nil
}

// CSRFToken 计算登录用户的表单令牌。
// 材料是 session|action|签发时间，所以换一个表单地址或过期都不能复用。
func CSRFToken(secret []byte, sessionID, action string, issuedAt int64) string {
	mac := hmac.New(sha256.New, secret)
	fmt.Fprintf(mac, "%s|%s|%d", sessionID, action, issuedAt)
	return hex.EncodeToString(mac.Sum(nil))
}

// ValidCSRF 检查登录用户提交的令牌。超过 CSRFTTL 算过期。
func ValidCSRF(secret []byte, sessionID, action, token string, issuedAt, now int64) bool {
	if sessionID == "" || token == "" || issuedAt <= 0 {
		return false
	}
	if now-issuedAt > int64(CSRFTTL/time.Second) || issuedAt > now+60 {
		return false
	}
	want := CSRFToken(secret, sessionID, action, issuedAt)
	return hmac.Equal([]byte(want), []byte(token))
}

// AnonCSRFToken 给还没有会话的表单用，例如分享页的密码。
// 它挡的是别的站直接 POST，挡不住同一浏览器里的伪造。
func AnonCSRFToken(secret []byte, anonID, action string) string {
	mac := hmac.New(sha256.New, secret)
	fmt.Fprintf(mac, "anon:%s|%s", anonID, action)
	return hex.EncodeToString(mac.Sum(nil))
}

// ValidAnonCSRF 检查匿名表单令牌。
func ValidAnonCSRF(secret []byte, anonID, action, token string) bool {
	if anonID == "" || token == "" {
		return false
	}
	want := AnonCSRFToken(secret, anonID, action)
	return subtle.ConstantTimeCompare([]byte(want), []byte(token)) == 1
}

// SignShare 给「已经通过某条分享链接的密码」签一个 Cookie 值。
// 签名内容带 token，所以这条 Cookie 打不开另一条链接。
func SignShare(secret []byte, token string, expiresAt int64) string {
	mac := hmac.New(sha256.New, secret)
	fmt.Fprintf(mac, "share:%s:%d", token, expiresAt)
	return "v1." + token + "." + strconv.FormatInt(expiresAt, 10) + "." + hex.EncodeToString(mac.Sum(nil))
}

// ValidShareCookie 检查分享授权 Cookie 是否对这条 token、在 now 仍然有效。
func ValidShareCookie(secret []byte, cookie, token string, now int64) bool {
	parts := strings.Split(cookie, ".")
	if len(parts) != 4 || parts[0] != "v1" || parts[1] != token {
		return false
	}
	exp, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil || exp <= now {
		return false
	}
	want := SignShare(secret, token, exp)
	return hmac.Equal([]byte(want), []byte(cookie))
}
