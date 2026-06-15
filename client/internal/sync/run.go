package sync

import (
	"fmt"

	"salesdeal/client/internal/api"
	"salesdeal/client/internal/auth"
	"salesdeal/client/internal/localmail"
)

type Config struct {
	APIBaseURL string
	DryRun     bool
	TokenStore auth.TokenStore
}

func Run(cfg Config) error {
	scanner := localmail.AppleMailScanner{}
	messages, _, err := scanner.Scan(localmail.ScanCursor{})
	if err != nil {
		return err
	}

	if cfg.DryRun {
		fmt.Printf("dry run: would upload %d messages to %s\n", len(messages), cfg.APIBaseURL)
		return nil
	}

	tokenStore := cfg.TokenStore
	if tokenStore == nil {
		tokenStore = auth.KeychainTokenStore{}
	}
	client := api.Client{BaseURL: cfg.APIBaseURL, TokenStore: tokenStore}
	_, err = client.UploadMessages(messages)
	return err
}
