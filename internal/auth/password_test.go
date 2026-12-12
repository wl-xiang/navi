package auth

import "testing"

func TestPasswordRoundTrip(t *testing.T) {
	hash, err := HashPassword("correct-horse")
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyPassword(hash, "correct-horse") {
		t.Fatal("正确密码未通过")
	}
	if VerifyPassword(hash, "wrong-password") {
		t.Fatal("错误密码不应通过")
	}
	if VerifyPassword("invalid", "correct-horse") {
		t.Fatal("非法哈希不应通过")
	}
}
func TestShortPassword(t *testing.T) {
	if _, err := HashPassword("short"); err == nil {
		t.Fatal("短密码应被拒绝")
	}
}
func TestTokenHash(t *testing.T) {
	token, err := RandomToken()
	if err != nil || len(token) != 64 {
		t.Fatalf("令牌无效：%v", err)
	}
	if HashToken(token) == token {
		t.Fatal("数据库令牌不应是明文")
	}
}
