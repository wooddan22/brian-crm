package auth

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"salesdeal/server/internal/domain"
)

type Validator interface {
	ValidateIDToken(ctx context.Context, raw string) (Claims, error)
}

type TokenVerifier interface {
	Verify(ctx context.Context, raw string) ([]byte, error)
}

type TokenVerifierFunc func(ctx context.Context, raw string) ([]byte, error)

func (f TokenVerifierFunc) Verify(ctx context.Context, raw string) ([]byte, error) {
	return f(ctx, raw)
}

type CognitoValidator struct {
	issuer   string
	audience string
	verifier TokenVerifier
	now      func() time.Time
}

func NewCognitoValidator(issuer, audience string, verifier TokenVerifier, now func() time.Time) *CognitoValidator {
	return &CognitoValidator{issuer: issuer, audience: audience, verifier: verifier, now: now}
}

func (v *CognitoValidator) ValidateIDToken(ctx context.Context, raw string) (Claims, error) {
	if v == nil || v.verifier == nil {
		return Claims{}, ErrInvalidToken
	}
	payload, err := v.verifier.Verify(ctx, raw)
	if err != nil {
		return Claims{}, ErrInvalidToken
	}
	var rawClaims cognitoTokenClaims
	if err := json.Unmarshal(payload, &rawClaims); err != nil {
		return Claims{}, ErrInvalidToken
	}
	expiresAt := time.Unix(rawClaims.ExpiresAt, 0).UTC()
	now := time.Now().UTC()
	if v.now != nil {
		now = v.now().UTC()
	}
	claims := Claims{
		Subject:       rawClaims.Subject,
		Email:         domain.NormalizeEmail(rawClaims.Email),
		EmailVerified: rawClaims.EmailVerified,
		TokenUse:      rawClaims.TokenUse,
		Issuer:        rawClaims.Issuer,
		Audience:      rawClaims.Audience.stringValue(),
		ExpiresAt:     expiresAt,
	}
	if claims.Issuer != v.issuer ||
		claims.Audience != v.audience ||
		!claims.ExpiresAt.After(now) ||
		claims.TokenUse != "id" ||
		claims.Subject == "" ||
		claims.Email == "" ||
		!claims.EmailVerified {
		return Claims{}, ErrInvalidToken
	}
	return claims, nil
}

type cognitoTokenClaims struct {
	Subject       string        `json:"sub"`
	Email         string        `json:"email"`
	EmailVerified bool          `json:"email_verified"`
	TokenUse      string        `json:"token_use"`
	Issuer        string        `json:"iss"`
	Audience      tokenAudience `json:"aud"`
	ExpiresAt     int64         `json:"exp"`
}

type tokenAudience string

func (a *tokenAudience) UnmarshalJSON(data []byte) error {
	var single string
	if err := json.Unmarshal(data, &single); err == nil {
		*a = tokenAudience(single)
		return nil
	}
	var many []string
	if err := json.Unmarshal(data, &many); err == nil {
		if len(many) > 0 {
			*a = tokenAudience(many[0])
		}
		return nil
	}
	return errors.New("invalid audience")
}

func (a tokenAudience) stringValue() string {
	return string(a)
}
