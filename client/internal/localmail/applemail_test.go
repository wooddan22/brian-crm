package localmail

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestAppleMailProbeCompatibilitySupportedLayouts(t *testing.T) {
	reader := AppleMailReader{}
	for _, layout := range []string{"macos14-sonoma", "macos15-sequoia"} {
		t.Run(layout, func(t *testing.T) {
			report, err := reader.ProbeCompatibility(context.Background(), AppleMailStore{Layout: layout})
			if err != nil {
				t.Fatalf("ProbeCompatibility() error = %v", err)
			}
			if !report.Supported || !report.EligibleForScan || report.Status != AppleMailStatusSupported {
				t.Fatalf("report = %#v, want supported and eligible", report)
			}
		})
	}
}

func TestAppleMailProbeCompatibilityUnsupportedLayout(t *testing.T) {
	report, err := AppleMailReader{}.ProbeCompatibility(context.Background(), AppleMailStore{Layout: "macos16-future"})
	if err != nil {
		t.Fatalf("ProbeCompatibility() error = %v", err)
	}
	if report.Supported || report.EligibleForScan || report.Status != AppleMailStatusUnsupportedStore {
		t.Fatalf("report = %#v, want explicit unsupported status", report)
	}
}

func TestAppleMailPermissionDeniedProbeAndScanAreRecoverable(t *testing.T) {
	reader := AppleMailReader{}
	store := AppleMailStore{Layout: "macos15-sequoia", PermissionDenied: true}

	report, err := reader.ProbeCompatibility(context.Background(), store)
	if !errors.Is(err, ErrAppleMailPermissionDenied) {
		t.Fatalf("ProbeCompatibility() error = %v, want permission sentinel", err)
	}
	if report.Status != AppleMailStatusPermissionDenied || report.EligibleForScan {
		t.Fatalf("report = %#v, want permission denied and not eligible", report)
	}

	result, err := reader.Scan(context.Background(), AppleMailScanRequest{Store: store})
	if !errors.Is(err, ErrAppleMailPermissionDenied) {
		t.Fatalf("Scan() error = %v, want permission sentinel", err)
	}
	if !result.Recoverable || result.ErrorKind != AppleMailStatusPermissionDenied || result.WatermarkAdvanced {
		t.Fatalf("result = %#v, want recoverable permission failure without watermark advance", result)
	}
}

func TestAppleMailUnsupportedScanStopsBeforeExtraction(t *testing.T) {
	result, err := AppleMailReader{}.Scan(context.Background(), AppleMailScanRequest{
		Store: AppleMailStore{
			Layout: "unknown-layout",
			Messages: []AppleMailRecord{{
				RowID:           1,
				SourceAccount:   "work@example.test",
				SourceMailbox:   "inbox",
				SourceMessageID: "would-not-be-read",
				BodyText:        "body",
			}},
		},
	})
	if !errors.Is(err, ErrAppleMailUnsupportedStore) {
		t.Fatalf("Scan() error = %v, want unsupported sentinel", err)
	}
	if !result.Recoverable || result.ErrorKind != AppleMailStatusUnsupportedStore {
		t.Fatalf("result = %#v, want recoverable unsupported failure", result)
	}
	if len(result.Messages) != 0 || len(result.Chunks) != 0 || result.WatermarkAdvanced {
		t.Fatalf("result = %#v, want no extraction output or watermark advance", result)
	}
}

func TestAppleMailLockedBusyRetryPolicyIsBounded(t *testing.T) {
	result, err := AppleMailReader{}.Scan(context.Background(), AppleMailScanRequest{
		Store: AppleMailStore{Layout: "macos14-sonoma", LockedOrBusy: true},
	})
	if !errors.Is(err, ErrAppleMailLockedOrBusy) {
		t.Fatalf("Scan() error = %v, want locked/busy sentinel", err)
	}
	if !result.Recoverable || result.ErrorKind != AppleMailStatusLockedOrBusy {
		t.Fatalf("result = %#v, want recoverable locked/busy failure", result)
	}
	if result.RetryAttempts <= 0 || result.RetryAttempts > 5 {
		t.Fatalf("RetryAttempts = %d, want bounded nonzero count", result.RetryAttempts)
	}
	if result.BusyTimeout <= 0 || result.BusyTimeout > 10*time.Second {
		t.Fatalf("BusyTimeout = %s, want short timeout", result.BusyTimeout)
	}
	if result.WatermarkAdvanced {
		t.Fatalf("WatermarkAdvanced = true, want false")
	}
}

func TestAppleMailOpenTraceIsReadOnly(t *testing.T) {
	trace, err := AppleMailReader{}.OpenTrace(context.Background(), AppleMailStore{Layout: "macos15-sequoia"})
	if err != nil {
		t.Fatalf("OpenTrace() error = %v", err)
	}
	if !trace.SQLiteReadOnly || !trace.MessageFilesReadOnly {
		t.Fatalf("trace = %#v, want read-only SQLite and message files", trace)
	}
	if len(trace.WriteOperations) != 0 {
		t.Fatalf("WriteOperations = %#v, want none", trace.WriteOperations)
	}
}

func TestAppleMailDiagnosticSanitizer(t *testing.T) {
	inputs := []string{
		"Customer body secret should not appear",
		"Authorization: Bearer raw-token",
		"PAIR-SECRET",
		"Message-ID: <privacy@example.test>",
		"References: <a@example.test> <b@example.test>",
		"In-Reply-To: <a@example.test>",
		"schema column missing",
	}

	got := strings.Join(sanitizeAppleMailDiagnostics(inputs), "\n")
	for _, forbidden := range []string{
		"Customer body secret",
		"Bearer ",
		"raw-token",
		"PAIR-",
		"Message-ID:",
		"References:",
		"In-Reply-To:",
		"<privacy@example.test>",
	} {
		if strings.Contains(got, forbidden) {
			t.Fatalf("sanitized diagnostics leaked %q in %q", forbidden, got)
		}
	}
	if !strings.Contains(got, "schema column missing") {
		t.Fatalf("sanitized diagnostics = %q, want non-sensitive schema diagnostic retained", got)
	}
}
