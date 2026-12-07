package crypto

import (
	"bytes"
	"strings"
	"testing"
)

func TestAESGCMRoundtrip(t *testing.T) {
	key := bytes.Repeat([]byte("a"), 32)
	secret := "sk-ant-api03-super-secret-value-1234"

	cipherText, err := EncryptAESGCM(key, secret)
	if err != nil {
		t.Fatalf("encrypt failed: %v", err)
	}
	if bytes.Contains(cipherText, []byte(secret)) {
		t.Fatal("ciphertext must not contain plaintext")
	}

	plain, err := DecryptAESGCM(key, cipherText)
	if err != nil {
		t.Fatalf("decrypt failed: %v", err)
	}
	if plain != secret {
		t.Fatalf("got %q, want %q", plain, secret)
	}
}

func TestAESGCMRejectsWrongKey(t *testing.T) {
	key1 := bytes.Repeat([]byte("a"), 32)
	key2 := bytes.Repeat([]byte("b"), 32)

	cipherText, err := EncryptAESGCM(key1, "hello-world")
	if err != nil {
		t.Fatalf("encrypt failed: %v", err)
	}
	if _, err := DecryptAESGCM(key2, cipherText); err == nil {
		t.Fatal("expected decryption failure with wrong key")
	}
	if _, err := EncryptAESGCM([]byte("short"), "hello"); err == nil {
		t.Fatal("expected key length error")
	}
}

func TestRandomTokenAndHint(t *testing.T) {
	plain, prefix, hash, err := RandomToken("tf_live_", 24)
	if err != nil {
		t.Fatalf("RandomToken failed: %v", err)
	}
	if !strings.HasPrefix(plain, "tf_live_") {
		t.Fatalf("expected tf_live_ prefix, got %q", plain)
	}
	if len(prefix) != 16 {
		t.Fatalf("expected 16-char visible prefix, got %d", len(prefix))
	}
	if hash != SHA256Hex(plain) {
		t.Fatal("hash mismatch")
	}
	if got := KeyHint("sk-123456abcd"); got != "••••abcd" {
		t.Fatalf("unexpected hint: %q", got)
	}
}
