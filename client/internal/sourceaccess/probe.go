package sourceaccess

import (
	"context"
	"errors"
	"time"

	"salesdeal/client/internal/localmail"
)

// SourceProbe is the Phase 1 source-access boundary. Implementations return
// metadata-only evidence about one source without scanning message rows.
type SourceProbe interface {
	Source() SourceName
	ProbeAccess(context.Context) (ProbeResult, error)
}

// ProbeChecker runs source probes and classifies their evidence into the
// requirement-defined access states.
type ProbeChecker struct {
	Probes []SourceProbe
	Now    func() time.Time
}

// CheckAccess probes each configured source read-only and records no message
// extraction, display, upload, counting, or mutation work.
func (c ProbeChecker) CheckAccess(ctx context.Context, req CheckRequest) (CheckResult, error) {
	checkedAt := req.Now
	if checkedAt.IsZero() {
		checkedAt = time.Now().UTC()
	}
	if c.Now != nil && req.Now.IsZero() {
		checkedAt = c.Now().UTC()
	}

	result := CheckResult{
		States:    make(map[SourceName]AccessState),
		Probes:    make(map[SourceName]ProbeResult),
		CheckedAt: checkedAt,
	}
	for _, sourceProbe := range c.Probes {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		source := sourceProbe.Source()
		probe, err := sourceProbe.ProbeAccess(ctx)
		probe = normalizeProbeResult(probe)
		if err != nil {
			probe.State = StateForReaderError(err)
			applyStateEvidence(&probe)
			result.Recoverable = true
		}
		if !IsAllowedState(probe.State) {
			probe.State = StateError
			probe.UnexpectedFailure = true
			probe.FailureCategory = "unexpected"
		}
		result.States[source] = probe.State
		result.Probes[source] = probe
	}
	return result, nil
}

// AppleMailCompatibilityProbe is the localmail reader surface Phase 1 needs:
// compatibility plus read-only openability evidence, not scan data.
type AppleMailCompatibilityProbe interface {
	ProbeCompatibility(context.Context, localmail.AppleMailStore) (localmail.AppleMailCompatibilityReport, error)
	OpenTrace(context.Context, localmail.AppleMailStore) (localmail.AppleMailAccessTrace, error)
}

// AppleMailProbe adapts the existing Apple Mail reader probe/open-trace seam to
// source-access states.
type AppleMailProbe struct {
	Reader AppleMailCompatibilityProbe
	Store  localmail.AppleMailStore
}

func (p AppleMailProbe) Source() SourceName {
	return SourceAppleMail
}

func (p AppleMailProbe) ProbeAccess(ctx context.Context) (ProbeResult, error) {
	reader := p.Reader
	if reader == nil {
		reader = localmail.AppleMailReader{}
	}
	probe := ProbeResult{
		SourceDataPresent:     true,
		RequiredSchemaPresent: true,
		ExpectedPathCategory:  "apple_mail_store",
	}

	report, err := reader.ProbeCompatibility(ctx, p.Store)
	probe.Diagnostics = append(probe.Diagnostics, report.Diagnostics...)
	if err != nil {
		probe.State = StateForReaderError(err)
		applyStateEvidence(&probe)
		return probe, nil
	}
	if !report.Supported || !report.EligibleForScan {
		probe.State = StateUnsupportedSourceLayout
		probe.RequiredSchemaPresent = false
		probe.FailureCategory = "unsupported_layout"
		applyStateEvidence(&probe)
		return probe, nil
	}

	trace, err := reader.OpenTrace(ctx, p.Store)
	probe.ReadOnlyOpenAttempted = true
	probe.CanOpenReadOnly = trace.SQLiteReadOnly && trace.MessageFilesReadOnly && len(trace.WriteOperations) == 0
	if err != nil {
		probe.State = StateForReaderError(err)
		applyStateEvidence(&probe)
		return probe, nil
	}
	if !probe.CanOpenReadOnly {
		probe.State = StateError
		probe.FailureCategory = "read_only_open_failed"
		probe.UnexpectedFailure = true
		return probe, nil
	}
	probe.State = StateReady
	applyStateEvidence(&probe)
	return probe, nil
}

// MessagesCompatibilityProbe is the iMessage reader surface Phase 1 needs:
// compatibility plus read-only openability evidence, not scan data.
type MessagesCompatibilityProbe interface {
	ProbeCompatibility(context.Context, localmail.IMessageStore) (localmail.IMessageCompatibilityReport, error)
	OpenTrace(context.Context, localmail.IMessageStore) (localmail.IMessageAccessTrace, error)
}

// MessagesProbe adapts the existing iMessage reader probe/open-trace seam to
// source-access states.
type MessagesProbe struct {
	Reader MessagesCompatibilityProbe
	Store  localmail.IMessageStore
}

func (p MessagesProbe) Source() SourceName {
	return SourceMessages
}

func (p MessagesProbe) ProbeAccess(ctx context.Context) (ProbeResult, error) {
	reader := p.Reader
	if reader == nil {
		reader = localmail.IMessageReader{}
	}
	probe := ProbeResult{
		SourceDataPresent:     true,
		RequiredSchemaPresent: true,
		ExpectedPathCategory:  "messages_database",
	}

	report, err := reader.ProbeCompatibility(ctx, p.Store)
	probe.Diagnostics = append(probe.Diagnostics, report.Diagnostics...)
	if err != nil {
		probe.State = StateForReaderError(err)
		applyStateEvidence(&probe)
		return probe, nil
	}
	if !report.Supported || !report.EligibleForScan {
		probe.State = StateUnsupportedSourceLayout
		probe.RequiredSchemaPresent = false
		probe.FailureCategory = "unsupported_layout"
		applyStateEvidence(&probe)
		return probe, nil
	}

	trace, err := reader.OpenTrace(ctx, p.Store)
	probe.ReadOnlyOpenAttempted = true
	probe.CanOpenReadOnly = trace.SQLiteReadOnly && len(trace.WriteOperations) == 0
	if err != nil {
		probe.State = StateForReaderError(err)
		applyStateEvidence(&probe)
		return probe, nil
	}
	if !probe.CanOpenReadOnly {
		probe.State = StateError
		probe.FailureCategory = "read_only_open_failed"
		probe.UnexpectedFailure = true
		return probe, nil
	}
	probe.State = StateReady
	applyStateEvidence(&probe)
	return probe, nil
}

func AllowedStates() []AccessState {
	return []AccessState{
		StateNotChecked,
		StateChecking,
		StateReady,
		StateNeedsFullDiskAccess,
		StateSourceDataUnavailable,
		StateUnsupportedSourceLayout,
		StateTemporarilyUnavailable,
		StateError,
	}
}

func IsAllowedState(state AccessState) bool {
	for _, allowed := range AllowedStates() {
		if state == allowed {
			return true
		}
	}
	return false
}

func StateForReaderError(err error) AccessState {
	switch {
	case err == nil:
		return StateReady
	case errors.Is(err, localmail.ErrAppleMailPermissionDenied), errors.Is(err, localmail.ErrIMessagePermissionDenied):
		return StateNeedsFullDiskAccess
	case errors.Is(err, ErrSourceDataUnavailable):
		return StateSourceDataUnavailable
	case errors.Is(err, localmail.ErrAppleMailUnsupportedStore), errors.Is(err, localmail.ErrIMessageUnsupportedSchema), errors.Is(err, ErrUnsupportedSourceLayout):
		return StateUnsupportedSourceLayout
	case errors.Is(err, localmail.ErrAppleMailLockedOrBusy), errors.Is(err, ErrTemporaryUnavailable):
		return StateTemporarilyUnavailable
	default:
		return StateError
	}
}

func normalizeProbeResult(probe ProbeResult) ProbeResult {
	if probe.State == "" {
		probe.State = StateReady
	}
	applyStateEvidence(&probe)
	return probe
}

func applyStateEvidence(probe *ProbeResult) {
	probe.GlobalPermissionClaim = false
	probe.ReadOnlyOpenAttempted = true

	switch probe.State {
	case StateReady:
		probe.CanOpenReadOnly = true
		probe.SourceDataPresent = true
		probe.RequiredSchemaPresent = true
	case StateNeedsFullDiskAccess:
		probe.CanOpenReadOnly = false
		probe.SourceDataPresent = true
		probe.FailureCategory = defaultFailureCategory(probe.FailureCategory, "permission_denied")
	case StateSourceDataUnavailable:
		probe.CanOpenReadOnly = false
		probe.SourceDataPresent = false
		probe.FailureCategory = defaultFailureCategory(probe.FailureCategory, "source_data_unavailable")
	case StateUnsupportedSourceLayout:
		probe.CanOpenReadOnly = false
		probe.SourceDataPresent = true
		probe.RequiredSchemaPresent = false
		probe.FailureCategory = defaultFailureCategory(probe.FailureCategory, "unsupported_layout")
	case StateTemporarilyUnavailable:
		probe.CanOpenReadOnly = false
		probe.SourceDataPresent = true
		probe.TransientFailure = true
		probe.FailureCategory = defaultFailureCategory(probe.FailureCategory, "temporary_unavailable")
	case StateError:
		probe.CanOpenReadOnly = false
		probe.UnexpectedFailure = true
		probe.FailureCategory = defaultFailureCategory(probe.FailureCategory, "unexpected")
	}

	probe.ScannedRows = 0
	probe.CountedRows = 0
	probe.ExtractedRows = 0
	probe.DisplayedContentRows = 0
	probe.UploadedRows = 0
	probe.ModifiedSourceDatabase = false
}

func defaultFailureCategory(current, fallback string) string {
	if current != "" {
		return current
	}
	return fallback
}
