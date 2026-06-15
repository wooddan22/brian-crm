package config

import (
	"errors"
	"testing"
)

func TestValidateAuthFailsClosedForProduction(t *testing.T) {
	err := (Config{Environment: "production"}).ValidateAuth()
	if !errors.Is(err, ErrInvalidAuthConfig) {
		t.Fatalf("ValidateAuth() error = %v, want %v", err, ErrInvalidAuthConfig)
	}

	err = (Config{
		Environment:              "production",
		CognitoIssuer:            "https://cognito-idp.us-east-1.amazonaws.com/us-east-1_example",
		CognitoClientID:          "client-id",
		BootstrapSuperAdminEmail: "admin@example.com",
	}).ValidateAuth()
	if err != nil {
		t.Fatalf("ValidateAuth() with production Cognito config error = %v", err)
	}
}

func TestValidateAuthRequiresExplicitDevAuthFlags(t *testing.T) {
	err := (Config{Environment: "production", DevAuthEnabled: true, DevAuthUserEmail: "dev@example.com"}).ValidateAuth()
	if !errors.Is(err, ErrInvalidAuthConfig) {
		t.Fatalf("production dev auth error = %v, want %v", err, ErrInvalidAuthConfig)
	}

	err = (Config{Environment: "development", DevAuthEnabled: true}).ValidateAuth()
	if !errors.Is(err, ErrInvalidAuthConfig) {
		t.Fatalf("missing dev auth email error = %v, want %v", err, ErrInvalidAuthConfig)
	}

	err = (Config{Environment: "development", DevAuthEnabled: true, DevAuthUserEmail: "dev@example.com"}).ValidateAuth()
	if err != nil {
		t.Fatalf("explicit development auth error = %v", err)
	}
}
