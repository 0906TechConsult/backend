package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

func TestSignMonitorPayload(t *testing.T) {
	secret := "test-secret"
	ts := "1700000000"
	body := []byte(`{"event_type":"platform.metrics","platform_id":"abc"}`)

	got := signMonitorPayload(secret, ts, body)
	if !strings.HasPrefix(got, "sha256=") {
		t.Fatalf("expected sha256= prefix, got %q", got)
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(ts + "."))
	_, _ = mac.Write(body)
	want := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if got != want {
		t.Fatalf("signature mismatch: got %q want %q", got, want)
	}
}

func TestClassifyProbeStatus(t *testing.T) {
	if ok, _, _ := classifyProbeStatus(200, nil, 120); !ok {
		t.Fatal("expected 200 OK to be healthy")
	}
	if ok, sev, _ := classifyProbeStatus(503, nil, 120); ok || sev != "P1" {
		t.Fatalf("expected 503 to be P1 failure, got ok=%v sev=%q", ok, sev)
	}
	if ok, sev, _ := classifyProbeStatus(404, nil, 120); ok || sev != "P2" {
		t.Fatalf("expected 404 to be P2 failure, got ok=%v sev=%q", ok, sev)
	}
	if ok, sev, _ := classifyProbeStatus(0, errors.New("timeout"), 10000); ok || sev != "P1" {
		t.Fatalf("expected timeout to be P1 failure, got ok=%v sev=%q", ok, sev)
	}
}
