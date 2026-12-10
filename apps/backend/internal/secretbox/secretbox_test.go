package secretbox

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
)

func TestBoxSealsWithContextAndRejectsTampering(t *testing.T) {
	box, err := New("EXAMPLE_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}
	ciphertext, err := box.Seal("shared-secret", "row-1")
	if err != nil || bytes.Contains(ciphertext, []byte("shared-secret")) {
		t.Fatalf("seal: %v %q", err, ciphertext)
	}
	if got, err := box.Open(ciphertext, "row-1"); err != nil || got != "shared-secret" {
		t.Fatalf("open: %q %v", got, err)
	}
	if _, err := box.Open(ciphertext, "row-2"); err == nil {
		t.Fatal("ciphertext opened under another context")
	}
	ciphertext[len(ciphertext)-1] ^= 1
	if _, err := box.Open(ciphertext, "row-1"); err == nil {
		t.Fatal("tampered ciphertext opened")
	}
	if _, err := box.Open([]byte("short"), "row-1"); err == nil {
		t.Fatal("truncated ciphertext opened")
	}
}

func TestNewRequiresCanonicalBase64Of32Bytes(t *testing.T) {
	if box, err := New("EXAMPLE_KEY", ""); box != nil || err != nil {
		t.Fatalf("empty key must disable the box: %v %v", box, err)
	}
	for _, encoded := range []string{"malformed", base64.StdEncoding.EncodeToString(make([]byte, 16))} {
		_, err := New("EXAMPLE_KEY", encoded)
		if err == nil || !strings.Contains(err.Error(), "EXAMPLE_KEY") {
			t.Fatalf("key %q: %v", encoded, err)
		}
	}
}
