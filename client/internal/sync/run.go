package sync

import (
	"context"
	"fmt"

	"salesdeal/client/internal/api"
	"salesdeal/client/internal/auth"
	"salesdeal/client/internal/localmail"
	"salesdeal/client/internal/watermark"
)

type Config struct {
	APIBaseURL          string
	DryRun              bool
	TokenStore          auth.TokenStore
	AppleMailStore      localmail.AppleMailStore
	AppleMailCursor     *localmail.AppleMailCursor
	MailboxID           string
	InitialLookbackDays int
	BatchSize           int
	AccountIdentities   []string
	WatermarkStore      watermark.Store
	Reader              appleMailReader
	Uploader            messageUploader
}

type appleMailReader interface {
	ProbeCompatibility(context.Context, localmail.AppleMailStore) (localmail.AppleMailCompatibilityReport, error)
	Scan(context.Context, localmail.AppleMailScanRequest) (localmail.AppleMailScanResult, error)
}

type messageUploader interface {
	UploadMessages([]localmail.Message) ([]api.UploadResult, error)
}

func Run(cfg Config) error {
	return RunWithContext(context.Background(), cfg)
}

func RunWithContext(ctx context.Context, cfg Config) error {
	reader := cfg.Reader
	if reader == nil {
		reader = localmail.AppleMailReader{}
	}
	report, err := reader.ProbeCompatibility(ctx, cfg.AppleMailStore)
	if err != nil {
		return err
	}
	if !report.EligibleForScan {
		return fmt.Errorf("apple mail not eligible for scan: %s", report.Status)
	}

	scan, err := reader.Scan(ctx, localmail.AppleMailScanRequest{
		Store:               cfg.AppleMailStore,
		Cursor:              cfg.AppleMailCursor,
		MailboxID:           cfg.MailboxID,
		InitialLookbackDays: cfg.InitialLookbackDays,
		BatchSize:           cfg.BatchSize,
		AccountIdentities:   cfg.AccountIdentities,
	})
	if err != nil {
		return err
	}
	if cfg.DryRun {
		fmt.Printf("dry run: would upload %d messages to %s\n", len(scan.Messages), cfg.APIBaseURL)
		return nil
	}
	if len(scan.Messages) == 0 {
		return nil
	}
	if cfg.WatermarkStore == nil {
		return ErrAppleMailSyncMissingWatermarkStore
	}
	if cfg.MailboxID == "" && len(scan.ScannedMailboxIDs) > 1 {
		return fmt.Errorf("%w: top-level apple mail sync requires one mailbox stream per run", watermark.ErrRecoverableLocalState)
	}

	uploader := cfg.Uploader
	if uploader == nil {
		tokenStore := cfg.TokenStore
		if tokenStore == nil {
			tokenStore = auth.KeychainTokenStore{}
		}
		uploader = api.Client{BaseURL: cfg.APIBaseURL, TokenStore: tokenStore}
	}

	chunks := scan.Chunks
	if len(chunks) == 0 {
		chunks = [][]localmail.Message{scan.Messages}
	}
	var uploadResults []api.UploadResult
	for _, chunk := range chunks {
		results, uploadErr := uploader.UploadMessages(chunk)
		if uploadErr != nil {
			_, _ = RunAppleMailSyncChunk(ctx, AppleMailSyncChunkRequest{
				Store:          cfg.WatermarkStore,
				SourceAccount:  appleMailRunSourceAccount(scan.Messages),
				SourceStreamID: appleMailRunMailboxID(cfg, scan),
				Messages:       scan.Messages,
				PreviousCursor: appleMailRunPreviousCursor(cfg, scan),
				ProposedCursor: scan.CursorProposal,
				Cloud:          AppleMailCloudOutcomeFromUploadResults(scan.Messages, nil, uploadErr),
			})
			return uploadErr
		}
		uploadResults = append(uploadResults, results...)
	}

	_, err = RunAppleMailSyncChunk(ctx, AppleMailSyncChunkRequest{
		Store:          cfg.WatermarkStore,
		SourceAccount:  appleMailRunSourceAccount(scan.Messages),
		SourceStreamID: appleMailRunMailboxID(cfg, scan),
		Messages:       scan.Messages,
		PreviousCursor: appleMailRunPreviousCursor(cfg, scan),
		ProposedCursor: scan.CursorProposal,
		Cloud:          AppleMailCloudOutcomeFromUploadResults(scan.Messages, uploadResults, nil),
	})
	return err
}

func appleMailRunPreviousCursor(cfg Config, scan localmail.AppleMailScanResult) localmail.AppleMailCursor {
	if cfg.AppleMailCursor != nil {
		return *cfg.AppleMailCursor
	}
	return scan.CursorProposal
}

func appleMailRunMailboxID(cfg Config, scan localmail.AppleMailScanResult) string {
	if cfg.MailboxID != "" {
		return cfg.MailboxID
	}
	if scan.CursorProposal.MailboxID != "" {
		return scan.CursorProposal.MailboxID
	}
	if len(scan.ScannedMailboxIDs) == 1 {
		return scan.ScannedMailboxIDs[0]
	}
	return ""
}

func appleMailRunSourceAccount(messages []localmail.Message) string {
	for _, message := range messages {
		if message.SourceAccount != "" {
			return message.SourceAccount
		}
	}
	return ""
}
