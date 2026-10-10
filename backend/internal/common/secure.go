package common

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"github.com/google/uuid"
)

// RandomToken returns 64 hex characters of crypto randomness.
func RandomToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return uuid.NewString() + uuid.NewString()
	}
	return hex.EncodeToString(b)
}

// HashToken is the stored form of a secret token.
func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// NormalizeEmail lowercases and validates an email address.
func NormalizeEmail(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	at := strings.Index(email, "@")
	if email == "" || at <= 0 || at == len(email)-1 || strings.Contains(email, " ") {
		return "", ErrBadRequest("a valid email address is required")
	}
	if !strings.Contains(email[at:], ".") {
		return "", ErrBadRequest("a valid email address is required")
	}
	if len(email) > 255 {
		return "", ErrBadRequest("that email address is too long")
	}
	return email, nil
}
