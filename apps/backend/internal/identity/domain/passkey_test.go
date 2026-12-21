package domain_test

import (
	"strings"
	"testing"

	"opentoggl/backend/apps/backend/internal/identity/domain"
)

func TestParseWebAuthnRP(t *testing.T) {
	cases := []struct {
		input      string
		wantID     string
		wantOrigin string
		wantOK     bool
	}{
		{"https://track.example.com", "track.example.com", "https://track.example.com", true},
		{"https://Track.Example.com:8443/app", "track.example.com", "https://track.example.com:8443", true},
		{"http://localhost:5173", "localhost", "http://localhost:5173", true},
		{"http://localhost", "localhost", "http://localhost", true},
		{"", "", "", false},
		{"http://track.example.com", "", "", false},
		{"http://127.0.0.1:5173", "", "", false},
		{"https://192.168.1.10", "", "", false},
		{"https://user:pass@track.example.com", "", "", false},
		{"ftp://track.example.com", "", "", false},
	}

	for _, tc := range cases {
		gotID, gotOrigin, gotOK := domain.ParseWebAuthnRP(tc.input)
		if gotOK != tc.wantOK || gotID != tc.wantID || gotOrigin != tc.wantOrigin {
			t.Errorf("ParseWebAuthnRP(%q) = (%q, %q, %v), want (%q, %q, %v)",
				tc.input, gotID, gotOrigin, gotOK, tc.wantID, tc.wantOrigin, tc.wantOK)
		}
	}
}

func TestNormalizePasskeyName(t *testing.T) {
	if got, err := domain.NormalizePasskeyName("   ", true); err != nil || got != domain.DefaultPasskeyName {
		t.Fatalf("allowDefault empty = (%q, %v), want (%q, nil)", got, err, domain.DefaultPasskeyName)
	}
	if _, err := domain.NormalizePasskeyName("   ", false); err != domain.ErrPasskeyNameInvalid {
		t.Fatalf("disallowDefault empty err = %v, want ErrPasskeyNameInvalid", err)
	}
	if got, err := domain.NormalizePasskeyName("  MacBook Touch ID  ", false); err != nil || got != "MacBook Touch ID" {
		t.Fatalf("trimmed name = (%q, %v)", got, err)
	}
	if _, err := domain.NormalizePasskeyName(strings.Repeat("a", 101), true); err != domain.ErrPasskeyNameInvalid {
		t.Fatalf("overlong name err = %v, want ErrPasskeyNameInvalid", err)
	}
}

func TestWebAuthnUserHandleRoundTrip(t *testing.T) {
	handle := domain.WebAuthnUserHandle(42)
	id, ok := domain.ParseWebAuthnUserHandle(handle)
	if !ok || id != 42 {
		t.Fatalf("round-trip = (%d, %v), want (42, true)", id, ok)
	}
	if _, ok := domain.ParseWebAuthnUserHandle([]byte("short")); ok {
		t.Fatal("expected short handle to fail")
	}
	if _, ok := domain.ParseWebAuthnUserHandle(domain.WebAuthnUserHandle(0)); ok {
		t.Fatal("expected zero handle to fail")
	}
}
