package domain

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"github.com/samber/lo"
)

func TestTOTPSecretBox(t *testing.T) {
	box, err := NewTOTPSecretBox(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}
	ciphertext, err := box.Seal(42, "shared-secret")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := box.Open(42, ciphertext); err != nil || got != "shared-secret" {
		t.Fatalf("round trip returned an unexpected result: %v", err)
	}
	if _, err := box.Open(41, ciphertext); err == nil {
		t.Fatal("ciphertext accepted for a different user")
	}
	ciphertext[len(ciphertext)-1] ^= 1
	if _, err := box.Open(42, ciphertext); err == nil {
		t.Fatal("tampered ciphertext accepted")
	}
	if _, err := NewTOTPSecretBox("malformed"); err == nil {
		t.Fatal("malformed key accepted")
	}
}

func TestTOTPSkewAndReplay(t *testing.T) {
	const secret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	now := time.Unix(1234567890, 0)
	for _, offset := range []int64{-2, -1, 0, 1, 2} {
		at := now.Add(time.Duration(offset) * 30 * time.Second)
		code, err := totp.GenerateCode(secret, at)
		if err != nil {
			t.Fatal(err)
		}
		step, ok := MatchTOTPStep(secret, code, now, nil)
		if offset == -2 || offset == 2 {
			if ok {
				t.Fatalf("accepted offset %d", offset)
			}
			continue
		}
		if !ok || step != at.Unix()/30 {
			t.Fatalf("failed to match offset %d", offset)
		}
		if _, ok := MatchTOTPStep(secret, code, now, lo.ToPtr(step)); ok {
			t.Fatalf("accepted replay at offset %d", offset)
		}
	}
}

func TestRecoveryCodeNormalization(t *testing.T) {
	codes := NewRecoveryCodes()
	if len(codes) != 10 {
		t.Fatalf("generated %d recovery codes", len(codes))
	}
	hashes := map[string]bool{}
	for _, code := range codes {
		if len(code) != 11 || code[5] != '-' {
			t.Fatal("unexpected recovery code format")
		}
		hash := RecoveryCodeHash(code)
		input := " " + strings.ToUpper(strings.ReplaceAll(code, "-", " - ")) + " "
		if hash != RecoveryCodeHash(input) || hashes[hash] {
			t.Fatal("recovery code failed normalization or was duplicated")
		}
		hashes[hash] = true
	}
}
