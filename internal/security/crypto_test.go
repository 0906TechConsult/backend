package security_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/0906TechConsult/backend/internal/security"
)

func TestArgon2PasswordHashAndVerify(t *testing.T) {
	hash, err := security.HashPassword("EnterprisePass!2026")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}

	ok, err := security.VerifyPassword("EnterprisePass!2026", hash)
	if err != nil || !ok {
		t.Fatalf("expected password verification to succeed, got ok=%v err=%v", ok, err)
	}

	ok, err = security.VerifyPassword("WrongPassword", hash)
	if err != nil || ok {
		t.Fatalf("expected wrong password to fail verification, got ok=%v err=%v", ok, err)
	}
}

func TestJWTSignAndVerify(t *testing.T) {
	secret := "super-secret-enterprise-signing-key-32bytes"
	now := time.Now().UTC()

	token, err := security.SignJWT(secret, security.Claims{
		Sub:  "user-123",
		Role: "admin",
		Iat:  now.Unix(),
		Exp:  now.Add(10 * time.Minute).Unix(),
	})
	if err != nil {
		t.Fatalf("SignJWT failed: %v", err)
	}

	claims, err := security.VerifyJWT(secret, token)
	if err != nil {
		t.Fatalf("VerifyJWT failed: %v", err)
	}
	if claims.Sub != "user-123" || claims.Role != "admin" {
		t.Fatalf("unexpected claims: %+v", claims)
	}

	expiredToken, err := security.SignJWT(secret, security.Claims{
		Sub: "user-123",
		Exp: now.Add(-1 * time.Minute).Unix(),
	})
	if err != nil {
		t.Fatalf("SignJWT expired failed: %v", err)
	}
	if _, err := security.VerifyJWT(secret, expiredToken); err == nil {
		t.Fatal("expected expired JWT to fail verification")
	}
}

func TestAESGCMEncryptDecrypt(t *testing.T) {
	hexKey := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	plaintext := []byte("sensitive-investor-tax-id")

	encrypted, err := security.EncryptAESGCM(hexKey, plaintext)
	if err != nil {
		t.Fatalf("EncryptAESGCM failed: %v", err)
	}

	decrypted, err := security.DecryptAESGCM(hexKey, encrypted)
	if err != nil {
		t.Fatalf("DecryptAESGCM failed: %v", err)
	}
	if !bytes.Equal(plaintext, decrypted) {
		t.Fatalf("expected %q, got %q", plaintext, decrypted)
	}
}
