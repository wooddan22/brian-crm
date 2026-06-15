package config

import (
	"errors"
	"os"
	"strings"
)

var ErrInvalidAuthConfig = errors.New("invalid auth config")

type Config struct {
	HTTPAddr                 string
	DatabaseURL              string
	RedisURL                 string
	SMTP2GOAPIKey            string
	SMTPFromEmail            string
	SMTPFromName             string
	InviteBaseURL            string
	Environment              string
	CognitoIssuer            string
	CognitoClientID          string
	CognitoUserPoolID        string
	CognitoRegion            string
	DevAuthEnabled           bool
	DevAuthUserEmail         string
	BootstrapSuperAdminEmail string
}

func FromEnv() Config {
	return Config{
		HTTPAddr:                 envOrDefault("HTTP_ADDR", ":8080"),
		DatabaseURL:              os.Getenv("DATABASE_URL"),
		RedisURL:                 os.Getenv("REDIS_URL"),
		SMTP2GOAPIKey:            os.Getenv("SMTP2GO_API_KEY"),
		SMTPFromEmail:            os.Getenv("SMTP_FROM_EMAIL"),
		SMTPFromName:             os.Getenv("SMTP_FROM_NAME"),
		InviteBaseURL:            os.Getenv("INVITE_BASE_URL"),
		Environment:              envOrDefault("APP_ENV", "development"),
		CognitoIssuer:            os.Getenv("COGNITO_ISSUER"),
		CognitoClientID:          os.Getenv("COGNITO_CLIENT_ID"),
		CognitoUserPoolID:        os.Getenv("COGNITO_USER_POOL_ID"),
		CognitoRegion:            os.Getenv("COGNITO_REGION"),
		DevAuthEnabled:           boolEnv("DEV_AUTH_ENABLED"),
		DevAuthUserEmail:         os.Getenv("DEV_AUTH_USER_EMAIL"),
		BootstrapSuperAdminEmail: os.Getenv("BOOTSTRAP_SUPER_ADMIN_EMAIL"),
	}
}

func (c Config) ValidateAuth() error {
	environment := strings.ToLower(strings.TrimSpace(c.Environment))
	if environment == "" {
		environment = "development"
	}
	if c.DevAuthEnabled {
		if environment == "production" || strings.TrimSpace(c.DevAuthUserEmail) == "" {
			return ErrInvalidAuthConfig
		}
		return nil
	}
	if strings.TrimSpace(c.CognitoIssuer) == "" ||
		strings.TrimSpace(c.CognitoClientID) == "" ||
		strings.TrimSpace(c.BootstrapSuperAdminEmail) == "" {
		return ErrInvalidAuthConfig
	}
	return nil
}

func envOrDefault(key, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}

func boolEnv(key string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
