package applemail

import (
	"context"

	"salesdeal/client/internal/localmail"
)

// SchemaDetector decides whether a Mail root has the required runtime table
// and column capabilities for one known Apple Mail schema.
type SchemaDetector interface {
	Detect(context.Context, MailRoot) (SchemaReport, error)
}

// SchemaExtractor reads supported SQLite metadata into the existing localmail
// Apple Mail store boundary without reading message body files.
type SchemaExtractor interface {
	ExtractStore(context.Context, ExtractRequest) (localmail.AppleMailStore, error)
}

// SonomaDetector is the scaffold slot for the macOS 14 compatible schema.
type SonomaDetector struct{}

// Detect probes a Mail root for macOS 14 Sonoma compatible capabilities.
func (SonomaDetector) Detect(ctx context.Context, root MailRoot) (SchemaReport, error) {
	if err := ctx.Err(); err != nil {
		return SchemaReport{}, err
	}
	return SchemaReport{}, ErrNotImplemented
}

// SonomaExtractor is the scaffold slot for macOS 14 metadata extraction.
type SonomaExtractor struct{}

// ExtractStore reads supported Sonoma metadata into localmail.AppleMailStore.
func (SonomaExtractor) ExtractStore(ctx context.Context, request ExtractRequest) (localmail.AppleMailStore, error) {
	if err := ctx.Err(); err != nil {
		return localmail.AppleMailStore{}, err
	}
	return localmail.AppleMailStore{}, ErrNotImplemented
}

// SequoiaDetector is the scaffold slot for the macOS 15 compatible schema.
type SequoiaDetector struct{}

// Detect probes a Mail root for macOS 15 Sequoia compatible capabilities.
func (SequoiaDetector) Detect(ctx context.Context, root MailRoot) (SchemaReport, error) {
	if err := ctx.Err(); err != nil {
		return SchemaReport{}, err
	}
	return SchemaReport{}, ErrNotImplemented
}

// SequoiaExtractor is the scaffold slot for macOS 15 metadata extraction.
type SequoiaExtractor struct{}

// ExtractStore reads supported Sequoia metadata into localmail.AppleMailStore.
func (SequoiaExtractor) ExtractStore(ctx context.Context, request ExtractRequest) (localmail.AppleMailStore, error) {
	if err := ctx.Err(); err != nil {
		return localmail.AppleMailStore{}, err
	}
	return localmail.AppleMailStore{}, ErrNotImplemented
}
