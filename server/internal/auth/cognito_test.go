package auth

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestCognitoValidatorRejectsInvalidClaims(t *testing.T) {
	now := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
	valid := map[string]any{
		"iss":            "https://issuer.example",
		"aud":            "client-id",
		"exp":            now.Add(time.Hour).Unix(),
		"token_use":      "id",
		"sub":            "cognito-sub",
		"email":          "User@Example.COM",
		"email_verified": true,
	}

	tests := []struct {
		name   string
		patch  func(map[string]any)
		verify error
	}{
		{name: "invalid issuer", patch: func(c map[string]any) { c["iss"] = "https://wrong.example" }},
		{name: "invalid audience", patch: func(c map[string]any) { c["aud"] = "other-client" }},
		{name: "expired", patch: func(c map[string]any) { c["exp"] = now.Add(-time.Second).Unix() }},
		{name: "bad signature", verify: errors.New("signature verification failed")},
		{name: "wrong token use", patch: func(c map[string]any) { c["token_use"] = "access" }},
		{name: "missing sub", patch: func(c map[string]any) { delete(c, "sub") }},
		{name: "missing email", patch: func(c map[string]any) { delete(c, "email") }},
		{name: "email not verified", patch: func(c map[string]any) { c["email_verified"] = false }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			payload := cloneClaims(valid)
			if tt.patch != nil {
				tt.patch(payload)
			}
			validator := NewCognitoValidator("https://issuer.example", "client-id", verifierReturning(payload, tt.verify), func() time.Time { return now })
			_, err := validator.ValidateIDToken(context.Background(), "raw-token")
			if !errors.Is(err, ErrInvalidToken) {
				t.Fatalf("ValidateIDToken() error = %v, want %v", err, ErrInvalidToken)
			}
		})
	}
}

func TestCognitoValidatorAcceptsValidIDToken(t *testing.T) {
	now := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
	validator := NewCognitoValidator("https://issuer.example", "client-id", verifierReturning(map[string]any{
		"iss":            "https://issuer.example",
		"aud":            "client-id",
		"exp":            now.Add(time.Hour).Unix(),
		"token_use":      "id",
		"sub":            "cognito-sub",
		"email":          "User@Example.COM",
		"email_verified": true,
	}, nil), func() time.Time { return now })

	claims, err := validator.ValidateIDToken(context.Background(), "raw-token")
	if err != nil {
		t.Fatalf("ValidateIDToken() error = %v", err)
	}
	if claims.Subject != "cognito-sub" || claims.Email != "user@example.com" || !claims.EmailVerified {
		t.Fatalf("claims = %#v, want normalized verified Cognito claims", claims)
	}
}

func cloneClaims(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}

func verifierReturning(payload map[string]any, err error) TokenVerifierFunc {
	return func(context.Context, string) ([]byte, error) {
		if err != nil {
			return nil, err
		}
		return json.Marshal(payload)
	}
}
