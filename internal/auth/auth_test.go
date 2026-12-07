package auth

import "testing"

import "time"

func TestCSRFRoundTripAndExpiry(t *testing.T) {
	secret := []byte("test-secret")
	issued := int64(1_700_000_000)
	token := CSRFToken(secret, "sess", "/admin/posts", issued)
	if !ValidCSRF(secret, "sess", "/admin/posts", token, issued, issued+10) {
		t.Fatal("刚签发的令牌应该有效")
	}
	if ValidCSRF(secret, "sess", "/admin/posts", token, issued, issued+int64(CSRFTTL/time.Second)+1) {
		t.Fatal("过期令牌不该通过")
	}
	if ValidCSRF(secret, "other", "/admin/posts", token, issued, issued+10) {
		t.Fatal("换了会话不该通过")
	}
}

func TestShareCookieIsBoundToToken(t *testing.T) {
	secret := []byte("test-secret")
	cookie := SignShare(secret, "abc", 1_700_000_100)
	if !ValidShareCookie(secret, cookie, "abc", 1_700_000_000) {
		t.Fatal("匹配的分享 Cookie 应该有效")
	}
	if ValidShareCookie(secret, cookie, "other", 1_700_000_000) {
		t.Fatal("Cookie 不该打开另一条链接")
	}
	if ValidShareCookie(secret, cookie, "abc", 1_700_000_100) {
		t.Fatal("到期后不该有效")
	}
}

func TestPassword(t *testing.T) {
	hash, err := HashPassword("correct-horse")
	if err != nil {
		t.Fatal(err)
	}
	if !CheckPassword(hash, "correct-horse") {
		t.Fatal("正确密码没通过")
	}
	if CheckPassword(hash, "nope") {
		t.Fatal("错误密码不该通过")
	}
	if CheckPassword("", "whatever") {
		t.Fatal("空哈希不该通过")
	}
}
