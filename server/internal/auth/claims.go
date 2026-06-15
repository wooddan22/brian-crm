package auth

import "time"

type Claims struct {
	Subject       string
	Email         string
	EmailVerified bool
	TokenUse      string
	Issuer        string
	Audience      string
	ExpiresAt     time.Time
}
