package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"

	"github.com/google/uuid"
)

// NewID generates a time-ordered UUIDv7.
func NewID() uuid.UUID {
	return uuid.Must(uuid.NewV7())
}

// SHA256Hex computes a lowercase hex-encoded SHA-256 digest.
func SHA256Hex(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// RandomToken creates a prefixed random token along with its visible prefix and SHA-256 hash.
func RandomToken(prefix string, numBytes int) (plaintext string, visiblePrefix string, hash string, err error) {
	buf := make([]byte, numBytes)
	if _, err = io.ReadFull(rand.Reader, buf); err != nil {
		return "", "", "", err
	}
	encoded := base64.RawURLEncoding.EncodeToString(buf)
	plaintext = prefix + encoded
	if len(plaintext) >= 16 {
		visiblePrefix = plaintext[:16]
	} else {
		visiblePrefix = plaintext
	}
	hash = SHA256Hex(plaintext)
	return plaintext, visiblePrefix, hash, nil
}

// KeyHint formats a safe display hint showing only the last 4 characters of a secret.
func KeyHint(secret string) string {
	if len(secret) <= 4 {
		return "••••"
	}
	return "••••" + secret[len(secret)-4:]
}

// EncryptAESGCM encrypts plaintext using a 32-byte AES-256-GCM key.
func EncryptAESGCM(key []byte, plaintext string) ([]byte, error) {
	if len(key) != 32 {
		return nil, errors.New("AES-256-GCM requires a 32-byte key")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, []byte(plaintext), nil), nil
}

// DecryptAESGCM decrypts ciphertext produced by EncryptAESGCM.
func DecryptAESGCM(key []byte, ciphertext []byte) (string, error) {
	if len(key) != 32 {
		return "", errors.New("AES-256-GCM requires a 32-byte key")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonceSize := gcm.NonceSize()
	if len(ciphertext) < nonceSize {
		return "", fmt.Errorf("ciphertext too short")
	}
	nonce, data := ciphertext[:nonceSize], ciphertext[nonceSize:]
	plain, err := gcm.Open(nil, nonce, data, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}
