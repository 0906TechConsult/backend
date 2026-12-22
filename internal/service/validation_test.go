package service

import "testing"

func TestValidateStrictEmail(t *testing.T) {
	if _, err := ValidateStrictEmail("founder@0906tech.com"); err != "" {
		t.Fatalf("expected valid business email, got %q", err)
	}
	if _, err := ValidateStrictEmail("user@mailinator.com"); err == "" {
		t.Fatalf("expected disposable email to be rejected")
	}
	if _, err := ValidateStrictEmail("a@b.c"); err == "" {
		t.Fatalf("expected short/invalid TLD email to be rejected")
	}
}

func TestValidateStrictPhone(t *testing.T) {
	if normalized, err := ValidateStrictPhone("+234 808 639 2101", true); err != "" || normalized != "+2348086392101" {
		t.Fatalf("expected valid normalized phone, got (%q, %q)", normalized, err)
	}
	if _, err := ValidateStrictPhone("0000000000", true); err == "" {
		t.Fatalf("expected repeated-digit dummy phone to be rejected")
	}
	if _, err := ValidateStrictPhone("12345", true); err == "" {
		t.Fatalf("expected short phone to be rejected")
	}
	if _, err := ValidateStrictPhone("1234567890", true); err == "" {
		t.Fatalf("expected sequential dummy phone to be rejected")
	}
}
