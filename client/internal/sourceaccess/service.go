package sourceaccess

import "context"

// Service is the app-facing source-access facade. It coordinates checker,
// store, settings opener, sync gate, and presenter projection contracts.
type Service struct {
	Checker        Checker
	Store          Store
	SettingsOpener SettingsOpener
	SyncGate       SyncGate
	Projector      Projector
}

// CheckAccess refreshes local source access state for startup, retry,
// foreground, and explicit check actions.
func (s Service) CheckAccess(ctx context.Context, req CheckRequest) (Outcome, error) {
	if s.Checker == nil {
		return Outcome{}, ErrNotImplemented
	}
	result, err := s.Checker.CheckAccess(ctx, req)
	if err != nil {
		return Outcome{}, err
	}
	return Outcome{
		SourceStates:   result.States,
		ProbeResults:   result.Probes,
		CheckStarted:   true,
		CheckFinished:  true,
		ExtractionWork: 0,
		UploadWork:     0,
	}, nil
}

// OpenSystemSettings attempts to open Privacy & Security > Full Disk Access or
// returns fallback instructions when direct opening is unavailable.
func (s Service) OpenSystemSettings(context.Context) (Outcome, error) {
	return Outcome{}, ErrNotImplemented
}

// RunSyncWithAccessGate refreshes stale access state before sync and admits
// only sources whose latest state is Ready.
func (s Service) RunSyncWithAccessGate(context.Context, SyncGateRequest) (Outcome, error) {
	return Outcome{}, ErrNotImplemented
}

// Diagnostics returns sanitized source-access diagnostics for support and copy
// actions.
func (s Service) Diagnostics(ctx context.Context) (Outcome, error) {
	return s.diagnostics(ctx, DiagnosticIdentity{})
}

// Render projects the latest source-access state into UI copy and actions.
func (s Service) Render(context.Context, ProjectRequest) (Outcome, error) {
	return Outcome{}, ErrNotImplemented
}
