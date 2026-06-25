package sourceaccess

import (
	"context"
	"errors"
	"slices"
	"testing"

	"salesdeal/client/internal/localmail"
)

func TestAccessStatesAreExactlyAllowedRequirementStates(t *testing.T) {
	got := AllowedStates()
	want := []AccessState{
		StateNotChecked,
		StateChecking,
		StateReady,
		StateNeedsFullDiskAccess,
		StateSourceDataUnavailable,
		StateUnsupportedSourceLayout,
		StateTemporarilyUnavailable,
		StateError,
	}
	if !slices.Equal(got, want) {
		t.Fatalf("AllowedStates() = %#v, want %#v", got, want)
	}
	for _, state := range want {
		if !IsAllowedState(state) {
			t.Fatalf("IsAllowedState(%q) = false, want true", state)
		}
	}
	if IsAllowedState("globally authorized") {
		t.Fatalf("IsAllowedState accepted a non-requirement state")
	}
}

func TestAppleMailProbeClassifiesReaderOutcomes(t *testing.T) {
	tests := []struct {
		name  string
		store localmail.AppleMailStore
		want  AccessState
	}{
		{name: "ready", store: localmail.AppleMailStore{Layout: "macos15-sequoia"}, want: StateReady},
		{name: "permission denied", store: localmail.AppleMailStore{Layout: "macos15-sequoia", PermissionDenied: true}, want: StateNeedsFullDiskAccess},
		{name: "unsupported layout", store: localmail.AppleMailStore{Layout: "future-mail"}, want: StateUnsupportedSourceLayout},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			probe, err := AppleMailProbe{Store: tt.store}.ProbeAccess(context.Background())
			if err != nil {
				t.Fatalf("ProbeAccess() error = %v", err)
			}
			assertProbeStateAndEvidence(t, probe, tt.want)
		})
	}
}

func TestAppleMailProbeRejectsNonReadOnlyOpenEvidence(t *testing.T) {
	reader := &fakeAppleMailReader{
		report: localmail.AppleMailCompatibilityReport{Supported: true, EligibleForScan: true, Status: localmail.AppleMailStatusSupported},
		trace:  localmail.AppleMailAccessTrace{SQLiteReadOnly: true, MessageFilesReadOnly: false, WriteOperations: []string{"write"}},
	}

	probe, err := AppleMailProbe{Reader: reader, Store: localmail.AppleMailStore{Layout: "macos15-sequoia"}}.ProbeAccess(context.Background())
	if err != nil {
		t.Fatalf("ProbeAccess() error = %v", err)
	}
	if probe.State != StateError {
		t.Fatalf("State = %q, want %q for non-read-only evidence", probe.State, StateError)
	}
	if probe.CanOpenReadOnly {
		t.Fatalf("CanOpenReadOnly = true, want false")
	}
	assertProbeDidNoMessageWork(t, probe)
}

func TestMessagesProbeClassifiesReaderOutcomes(t *testing.T) {
	tests := []struct {
		name  string
		store localmail.IMessageStore
		want  AccessState
	}{
		{name: "ready", store: localmail.IMessageStore{Layout: "macos15-sequoia-messages"}, want: StateReady},
		{name: "permission denied", store: localmail.IMessageStore{Layout: "macos15-sequoia-messages", PermissionDenied: true}, want: StateNeedsFullDiskAccess},
		{name: "unsupported schema", store: localmail.IMessageStore{Layout: "macos15-sequoia-messages", MissingRequired: []string{"message.guid"}}, want: StateUnsupportedSourceLayout},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			probe, err := MessagesProbe{Store: tt.store}.ProbeAccess(context.Background())
			if err != nil {
				t.Fatalf("ProbeAccess() error = %v", err)
			}
			assertProbeStateAndEvidence(t, probe, tt.want)
		})
	}
}

func TestMessagesProbeMapsLockedBusyOpenFailureToTemporaryUnavailable(t *testing.T) {
	reader := &fakeMessagesReader{
		report:   localmail.IMessageCompatibilityReport{Supported: true, EligibleForScan: true, Status: localmail.IMessageStatusSupported},
		traceErr: ErrTemporaryUnavailable,
	}

	probe, err := MessagesProbe{Reader: reader, Store: localmail.IMessageStore{Layout: "macos15-sequoia-messages"}}.ProbeAccess(context.Background())
	if err != nil {
		t.Fatalf("ProbeAccess() error = %v", err)
	}
	assertProbeStateAndEvidence(t, probe, StateTemporarilyUnavailable)
}

func TestReaderErrorToStateMapping(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want AccessState
	}{
		{name: "apple mail permission", err: localmail.ErrAppleMailPermissionDenied, want: StateNeedsFullDiskAccess},
		{name: "messages permission", err: localmail.ErrIMessagePermissionDenied, want: StateNeedsFullDiskAccess},
		{name: "missing data", err: ErrSourceDataUnavailable, want: StateSourceDataUnavailable},
		{name: "apple mail unsupported", err: localmail.ErrAppleMailUnsupportedStore, want: StateUnsupportedSourceLayout},
		{name: "messages unsupported", err: localmail.ErrIMessageUnsupportedSchema, want: StateUnsupportedSourceLayout},
		{name: "locked busy", err: localmail.ErrAppleMailLockedOrBusy, want: StateTemporarilyUnavailable},
		{name: "temporary unavailable", err: ErrTemporaryUnavailable, want: StateTemporarilyUnavailable},
		{name: "unexpected", err: errors.New("disk exploded"), want: StateError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := StateForReaderError(tt.err); got != tt.want {
				t.Fatalf("StateForReaderError(%v) = %q, want %q", tt.err, got, tt.want)
			}
		})
	}
}

func TestProbeCheckerReturnsReadOnlyMetadataOnlyEvidence(t *testing.T) {
	probe := recordingProbe{
		source: SourceAppleMail,
		result: ProbeResult{
			State:                 StateReady,
			CanOpenReadOnly:       true,
			ReadOnlyOpenAttempted: true,
		},
	}

	result, err := ProbeChecker{Probes: []SourceProbe{&probe}}.CheckAccess(context.Background(), CheckRequest{Reason: ActionAccessCheck})
	if err != nil {
		t.Fatalf("CheckAccess() error = %v", err)
	}
	got := result.Probes[SourceAppleMail]
	assertProbeStateAndEvidence(t, got, StateReady)
	assertProbeDidNoMessageWork(t, got)
	if probe.scanCalls != 0 || probe.countCalls != 0 || probe.extractCalls != 0 || probe.displayCalls != 0 || probe.uploadCalls != 0 || probe.modifyCalls != 0 {
		t.Fatalf("probe message-work calls = scan:%d count:%d extract:%d display:%d upload:%d modify:%d, want all zero", probe.scanCalls, probe.countCalls, probe.extractCalls, probe.displayCalls, probe.uploadCalls, probe.modifyCalls)
	}
}

func TestProbeCheckerClassifiesProbeErrorsWithoutGlobalPermissionClaim(t *testing.T) {
	probe := recordingProbe{
		source: SourceMessages,
		err:    localmail.ErrIMessagePermissionDenied,
		result: ProbeResult{
			ReadOnlyOpenAttempted: true,
			CanOpenReadOnly:       false,
		},
	}

	result, err := ProbeChecker{Probes: []SourceProbe{&probe}}.CheckAccess(context.Background(), CheckRequest{Reason: ActionAccessCheck})
	if err != nil {
		t.Fatalf("CheckAccess() error = %v", err)
	}
	got := result.Probes[SourceMessages]
	assertProbeStateAndEvidence(t, got, StateNeedsFullDiskAccess)
	if got.GlobalPermissionClaim {
		t.Fatalf("GlobalPermissionClaim = true, want source evidence only")
	}
}

type recordingProbe struct {
	source SourceName
	result ProbeResult
	err    error

	scanCalls    int
	countCalls   int
	extractCalls int
	displayCalls int
	uploadCalls  int
	modifyCalls  int
}

func (p *recordingProbe) Source() SourceName {
	return p.source
}

func (p *recordingProbe) ProbeAccess(context.Context) (ProbeResult, error) {
	return p.result, p.err
}

type fakeAppleMailReader struct {
	report    localmail.AppleMailCompatibilityReport
	reportErr error
	trace     localmail.AppleMailAccessTrace
	traceErr  error
}

func (r *fakeAppleMailReader) ProbeCompatibility(context.Context, localmail.AppleMailStore) (localmail.AppleMailCompatibilityReport, error) {
	return r.report, r.reportErr
}

func (r *fakeAppleMailReader) OpenTrace(context.Context, localmail.AppleMailStore) (localmail.AppleMailAccessTrace, error) {
	return r.trace, r.traceErr
}

type fakeMessagesReader struct {
	report    localmail.IMessageCompatibilityReport
	reportErr error
	trace     localmail.IMessageAccessTrace
	traceErr  error
}

func (r *fakeMessagesReader) ProbeCompatibility(context.Context, localmail.IMessageStore) (localmail.IMessageCompatibilityReport, error) {
	return r.report, r.reportErr
}

func (r *fakeMessagesReader) OpenTrace(context.Context, localmail.IMessageStore) (localmail.IMessageAccessTrace, error) {
	return r.trace, r.traceErr
}

func assertProbeStateAndEvidence(t *testing.T, probe ProbeResult, want AccessState) {
	t.Helper()

	if probe.State != want {
		t.Fatalf("State = %q, want %q in %#v", probe.State, want, probe)
	}
	if !IsAllowedState(probe.State) {
		t.Fatalf("State = %q, want allowed requirement state", probe.State)
	}
	if !probe.ReadOnlyOpenAttempted {
		t.Fatalf("ReadOnlyOpenAttempted = false in %#v", probe)
	}
	if probe.GlobalPermissionClaim {
		t.Fatalf("GlobalPermissionClaim = true, want evidence-based source state")
	}
	assertProbeDidNoMessageWork(t, probe)
}

func assertProbeDidNoMessageWork(t *testing.T, probe ProbeResult) {
	t.Helper()

	if probe.ScannedRows != 0 || probe.CountedRows != 0 || probe.ExtractedRows != 0 || probe.DisplayedContentRows != 0 || probe.UploadedRows != 0 || probe.ModifiedSourceDatabase {
		t.Fatalf("probe performed message work or mutation: %#v", probe)
	}
}
