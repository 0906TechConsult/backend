package security

import (
	"strings"
	"testing"
	"time"
)

func TestTOTPRoundtripAndDrift(t *testing.T) {
	secret, err := GenerateTOTPSecret()
	if err != nil {
		t.Fatalf("GenerateTOTPSecret error: %v", err)
	}
	now := time.Now().UTC()
	code, err := TOTPCode(secret, now)
	if err != nil {
		t.Fatalf("TOTPCode error: %v", err)
	}
	if !VerifyTOTP(secret, code, now) {
		t.Fatal("expected current TOTP code to verify")
	}
	if !VerifyTOTP(secret, code, now.Add(29*time.Second)) {
		t.Fatal("expected drift tolerance to verify code")
	}
	if VerifyTOTP(secret, "000000", now) && code != "000000" {
		t.Fatal("expected wrong code to fail verification")
	}
}

func TestBuildOTPAuthURI(t *testing.T) {
	uri := BuildOTPAuthURI("0906 Technologies", "ceo@0906tech.com", "JBSWY3DPEHPK3PXP")
	if !strings.HasPrefix(uri, "otpauth://totp/") {
		t.Fatalf("invalid uri: %s", uri)
	}
	if !strings.Contains(uri, "secret=JBSWY3DPEHPK3PXP") {
		t.Fatalf("missing secret in uri: %s", uri)
	}
}

func TestEncryptDecryptSecret(t *testing.T) {
	key := "super-secret-jwt-key"
	plain := "JBSWY3DPEHPK3PXP"
	enc, err := EncryptSecret(key, plain)
	if err != nil {
		t.Fatalf("EncryptSecret error: %v", err)
	}
	if enc == plain {
		t.Fatal("ciphertext must not equal plaintext")
	}
	dec, err := DecryptSecret(key, enc)
	if err != nil {
		t.Fatalf("DecryptSecret error: %v", err)
	}
	if dec != plain {
		t.Fatalf("expected %q, got %q", plain, dec)
	}
}

func TestGenerateRecoveryCodes(t *testing.T) {
	plain, hashes, err := GenerateRecoveryCodes(8)
	if err != nil {
		t.Fatalf("GenerateRecoveryCodes error: %v", err)
	}
	if len(plain) != 8 || len(hashes) != 8 {
		t.Fatalf("expected 8 codes and 8 hashes, got %d / %d", len(plain), len(hashes))
	}
	if HashToken(plain[0]) != hashes[0] {
		t.Fatal("recovery code hash mismatch")
	}
}
