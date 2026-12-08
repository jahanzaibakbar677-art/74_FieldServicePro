// Package auth provides password hashing and signed access tokens using only the standard library.
package auth

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
)

const (
	hashAlgorithm     = "pbkdf2_sha256"
	saltLength        = 16
	derivedKeyLength  = 32
	DefaultIterations = 600000
)

var encoding = base64.RawStdEncoding

// Hasher hashes and verifies passwords with PBKDF2-SHA256.
type Hasher struct {
	Iterations int
}

// NewHasher returns a Hasher; a non-positive iteration count falls back to DefaultIterations.
func NewHasher(iterations int) Hasher {
	if iterations < 1 {
		iterations = DefaultIterations
	}
	return Hasher{Iterations: iterations}
}

// Hash returns a self-describing string: algorithm$iterations$salt$key.
func (h Hasher) Hash(password string) (string, error) {
	salt := make([]byte, saltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate salt: %w", err)
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, h.Iterations, derivedKeyLength)
	if err != nil {
		return "", fmt.Errorf("derive key: %w", err)
	}
	return fmt.Sprintf("%s$%d$%s$%s", hashAlgorithm, h.Iterations,
		encoding.EncodeToString(salt), encoding.EncodeToString(key)), nil
}

// Verify checks a password against a stored hash in constant time.
func (h Hasher) Verify(password, stored string) bool {
	parts := strings.Split(stored, "$")
	if len(parts) != 4 || parts[0] != hashAlgorithm {
		return false
	}
	iterations, err := strconv.Atoi(parts[1])
	if err != nil || iterations < 1 {
		return false
	}
	salt, err := encoding.DecodeString(parts[2])
	if err != nil {
		return false
	}
	want, err := encoding.DecodeString(parts[3])
	if err != nil || len(want) == 0 {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, iterations, len(want))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(got, want) == 1
}
