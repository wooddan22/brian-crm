package auth

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/golang-jwt/jwt/v5"
)

// NewJWKSVerifier returns a TokenVerifier that checks JWT signatures against
// the issuer's JWKS endpoint (Cognito publishes it at
// <issuer>/.well-known/jwks.json). Keys are fetched eagerly and refreshed in
// the background for the lifetime of ctx.
//
// The verifier only proves the token was signed by the issuer; claim
// validation (iss, aud, exp, token_use) stays in CognitoValidator.
func NewJWKSVerifier(ctx context.Context, issuer string) (TokenVerifier, error) {
	jwksURL := strings.TrimRight(issuer, "/") + "/.well-known/jwks.json"
	keys, err := keyfunc.NewDefaultCtx(ctx, []string{jwksURL})
	if err != nil {
		return nil, err
	}
	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{"RS256"}),
		jwt.WithoutClaimsValidation(),
	)
	return TokenVerifierFunc(func(_ context.Context, raw string) ([]byte, error) {
		if _, err := parser.Parse(raw, keys.Keyfunc); err != nil {
			return nil, err
		}
		parts := strings.Split(raw, ".")
		if len(parts) != 3 {
			return nil, errors.New("malformed token")
		}
		return base64.RawURLEncoding.DecodeString(parts[1])
	}), nil
}
