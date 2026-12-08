package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrInvalidToken is returned for malformed, tampered or wrongly signed tokens.
var ErrInvalidToken = errors.New("invalid token")

// ErrExpiredToken is returned once a token's expiry time has passed.
var ErrExpiredToken = errors.New("token expired")

// headerSegment is the only header this service issues or accepts (HS256 JWT).
var headerSegment = encoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))

// Claims are the values carried inside a token.
type Claims struct {
	Subject   int64  `json:"sub"`
	Role      string `json:"role"`
	IssuedAt  int64  `json:"iat"`
	ExpiresAt int64  `json:"exp"`
}

// Signer issues and verifies HS256 JSON Web Tokens.
type Signer struct {
	secret []byte
	ttl    time.Duration
	now    func() time.Time
}

// NewSigner builds a Signer. The secret must be at least 16 characters.
func NewSigner(secret string, ttl time.Duration) (*Signer, error) {
	if len(secret) < 16 {
		return nil, errors.New("JWT secret must be at least 16 characters")
	}
	if ttl <= 0 {
		return nil, errors.New("token TTL must be positive")
	}
	return &Signer{secret: []byte(secret), ttl: ttl, now: time.Now}, nil
}

// Sign issues a token for the given user.
func (s *Signer) Sign(userID int64, role string) (string, error) {
	now := s.now()
	payload, err := json.Marshal(Claims{
		Subject:   userID,
		Role:      role,
		IssuedAt:  now.Unix(),
		ExpiresAt: now.Add(s.ttl).Unix(),
	})
	if err != nil {
		return "", fmt.Errorf("encode claims: %w", err)
	}
	signingInput := headerSegment + "." + encoding.EncodeToString(payload)
	return signingInput + "." + encoding.EncodeToString(s.mac(signingInput)), nil
}

// Verify checks the signature and expiry of a token and returns its claims.
func (s *Signer) Verify(token string) (Claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[0] != headerSegment {
		return Claims{}, ErrInvalidToken
	}
	signature, err := encoding.DecodeString(parts[2])
	if err != nil {
		return Claims{}, ErrInvalidToken
	}
	if !hmac.Equal(signature, s.mac(parts[0]+"."+parts[1])) {
		return Claims{}, ErrInvalidToken
	}
	payload, err := encoding.DecodeString(parts[1])
	if err != nil {
		return Claims{}, ErrInvalidToken
	}
	var claims Claims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return Claims{}, ErrInvalidToken
	}
	if s.now().Unix() >= claims.ExpiresAt {
		return Claims{}, ErrExpiredToken
	}
	return claims, nil
}

func (s *Signer) mac(input string) []byte {
	h := hmac.New(sha256.New, s.secret)
	h.Write([]byte(input))
	return h.Sum(nil)
}
