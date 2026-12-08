package auth

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestPasswordHashRoundTrip(t *testing.T) {
	h := NewHasher(1000)
	hash, err := h.Hash("correct horse battery")
	if err != nil {
		t.Fatalf("Hash: %v", err)
	}
	if !h.Verify("correct horse battery", hash) {
		t.Error("correct password should verify")
	}
	if h.Verify("wrong password", hash) {
		t.Error("wrong password should not verify")
	}
	again, _ := h.Hash("correct horse battery")
	if again == hash {
		t.Error("hashes of the same password should differ because of the random salt")
	}
	if !strings.HasPrefix(hash, "pbkdf2_sha256$1000$") {
		t.Errorf("unexpected hash format: %s", hash)
	}
}

func TestVerifyRejectsMalformedHashes(t *testing.T) {
	h := NewHasher(1000)
	for _, bad := range []string{"", "plain", "md5$1$abc$def", "pbkdf2_sha256$x$abc$def", "pbkdf2_sha256$1000$!!$!!"} {
		if h.Verify("password", bad) {
			t.Errorf("Verify accepted malformed hash %q", bad)
		}
	}
}

func TestTokenRoundTrip(t *testing.T) {
	s, err := NewSigner("0123456789abcdef0123", time.Hour)
	if err != nil {
		t.Fatalf("NewSigner: %v", err)
	}
	tok, err := s.Sign(42, "dispatcher")
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	claims, err := s.Verify(tok)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if claims.Subject != 42 || claims.Role != "dispatcher" {
		t.Errorf("claims = %+v", claims)
	}
}

func TestNewSignerRejectsShortSecret(t *testing.T) {
	if _, err := NewSigner("short", time.Hour); err == nil {
		t.Error("expected error for a short secret")
	}
}

func TestTamperedPayloadRejected(t *testing.T) {
	s, _ := NewSigner("0123456789abcdef0123", time.Hour)
	tok, _ := s.Sign(7, "technician")
	parts := strings.Split(tok, ".")
	forged := encoding.EncodeToString([]byte(`{"sub":1,"role":"administrator","iat":0,"exp":9999999999}`))
	if _, err := s.Verify(parts[0] + "." + forged + "." + parts[2]); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("forged payload: err = %v, want ErrInvalidToken", err)
	}
}

func TestUnsignedAlgorithmRejected(t *testing.T) {
	s, _ := NewSigner("0123456789abcdef0123", time.Hour)
	none := encoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	payload := encoding.EncodeToString([]byte(`{"sub":1,"role":"administrator","iat":0,"exp":9999999999}`))
	if _, err := s.Verify(none + "." + payload + "."); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("alg none token: err = %v, want ErrInvalidToken", err)
	}
}

func TestExpiredTokenRejected(t *testing.T) {
	s, _ := NewSigner("0123456789abcdef0123", time.Hour)
	start := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return start }
	tok, _ := s.Sign(3, "dispatcher")
	s.now = func() time.Time { return start.Add(2 * time.Hour) }
	if _, err := s.Verify(tok); !errors.Is(err, ErrExpiredToken) {
		t.Errorf("expired token: err = %v, want ErrExpiredToken", err)
	}
}
