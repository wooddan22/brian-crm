package devices

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strings"
)

type TokenGenerator interface {
	GenerateToken() (string, error)
}

type TokenHasher interface {
	HashToken(raw string) (string, error)
}

type NotImplementedTokenGenerator struct{}

func (NotImplementedTokenGenerator) GenerateToken() (string, error) {
	return "", ErrNotImplemented
}

type NotImplementedTokenHasher struct{}

func (NotImplementedTokenHasher) HashToken(string) (string, error) {
	return "", ErrNotImplemented
}

type RandomTokenGenerator struct {
	bytes int
}

func NewRandomTokenGenerator(bytes int) RandomTokenGenerator {
	if bytes <= 0 {
		bytes = 32
	}
	return RandomTokenGenerator{bytes: bytes}
}

func (g RandomTokenGenerator) GenerateToken() (string, error) {
	buffer := make([]byte, g.bytes)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buffer), nil
}

type HMACTokenHasher struct {
	secret []byte
}

func NewHMACTokenHasher(secret string) (HMACTokenHasher, error) {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return HMACTokenHasher{}, ErrValidation
	}
	return HMACTokenHasher{secret: []byte(secret)}, nil
}

func (h HMACTokenHasher) HashToken(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(h.secret) == 0 {
		return "", ErrValidation
	}
	mac := hmac.New(sha256.New, h.secret)
	mac.Write([]byte(raw))
	return hex.EncodeToString(mac.Sum(nil)), nil
}
