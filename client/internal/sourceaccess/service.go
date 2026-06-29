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
	if req.PreviousStates == nil && s.Store != nil {
		snapshot, err := s.Store.LoadAccessSnapshot(ctx)
		if err != nil {
			return recoverableAccessCheckOutcome(req), err
		}
		req.PreviousStates = cloneStates(snapshot.LatestStates)
	}
	result, err := s.Checker.CheckAccess(ctx, req)
	if err != nil {
		return recoverableAccessCheckOutcome(req), err
	}
	if s.Store != nil {
		if err := s.Store.SaveAccessResult(ctx, result); err != nil {
			outcome := outcomeFromCheckResult(req, result)
			outcome.RecoverableErrorShown = true
			outcome.Crashed = false
			return outcome, err
		}
	}
	return outcomeFromCheckResult(req, result), nil
}

// OpenSystemSettings attempts to open Privacy & Security > Full Disk Access or
// returns fallback instructions when direct opening is unavailable.
func (s Service) OpenSystemSettings(ctx context.Context) (Outcome, error) {
	if s.SettingsOpener == nil {
		return Outcome{}, ErrNotImplemented
	}
	result, err := s.SettingsOpener.OpenFullDiskAccessSettings(ctx)
	outcome := outcomeFromSettingsOpenResult(result)
	if err != nil {
		outcome.RecoverableErrorShown = true
		outcome.Crashed = false
		if !outcome.FallbackInstructionsShown {
			outcome.FallbackInstructionsShown = true
		}
		return outcome, err
	}
	return outcome, nil
}

// RunSyncWithAccessGate refreshes stale access state before sync and admits
// only sources whose latest state is Ready.
func (s Service) RunSyncWithAccessGate(ctx context.Context, req SyncGateRequest) (Outcome, error) {
	states := cloneStates(req.SourceStates)
	var probes map[SourceName]ProbeResult
	checked := false

	if states == nil && s.Store != nil {
		snapshot, err := s.Store.LoadAccessSnapshot(ctx)
		if err != nil {
			return recoverableSyncGateOutcome(), err
		}
		states = cloneStates(snapshot.LatestStates)
	}

	if req.Stale {
		if s.Checker == nil {
			return Outcome{}, ErrNotImplemented
		}
		result, err := s.Checker.CheckAccess(ctx, CheckRequest{
			Reason:         req.Action,
			PreviousStates: states,
		})
		if err != nil {
			return recoverableSyncGateOutcome(), err
		}
		if s.Store != nil {
			if err := s.Store.SaveAccessResult(ctx, result); err != nil {
				outcome := recoverableSyncGateOutcome()
				outcome.SourceStates = cloneStates(result.States)
				outcome.ProbeResults = cloneProbes(result.Probes)
				return outcome, err
			}
		}
		states = cloneStates(result.States)
		probes = cloneProbes(result.Probes)
		checked = true
	}

	if states == nil {
		states = map[SourceName]AccessState{}
	}
	gate := s.SyncGate
	if gate == nil {
		gate = DefaultSyncGate{}
	}
	req.SourceStates = states
	result, err := gate.GateSync(ctx, req)
	if err != nil {
		return recoverableSyncGateOutcome(), err
	}

	outcome := Outcome{
		SourceStates:        cloneStates(states),
		ProbeResults:        probes,
		CheckStarted:        checked,
		CheckFinished:       checked,
		CheckBeforeSync:     result.CheckBeforeSync,
		TopLevelStatus:      result.TopLevelStatus,
		SyncedSources:       append([]SourceName(nil), result.ReadySources...),
		SkippedSources:      cloneSkippedSources(result.SkippedSources),
		ExtractionWork:      len(result.ReadySources),
		UploadWork:          len(result.ReadySources),
		NetworkCalls:        0,
		CloudConfigRequired: false,
		Crashed:             false,
	}
	return outcome, nil
}

// Diagnostics returns sanitized source-access diagnostics for support and copy
// actions.
func (s Service) Diagnostics(ctx context.Context) (Outcome, error) {
	return s.diagnostics(ctx, DiagnosticIdentity{})
}

// Render projects the latest source-access state into UI copy and actions.
func (s Service) Render(ctx context.Context, req ProjectRequest) (Outcome, error) {
	if req.States == nil && s.Store != nil {
		snapshot, err := s.Store.LoadAccessSnapshot(ctx)
		if err != nil {
			return Outcome{RecoverableErrorShown: true, Crashed: false}, err
		}
		req.States = cloneStates(snapshot.LatestStates)
		req.LastSuccessfulAccessCheck = cloneTimes(snapshot.LastSuccessfulCheck)
		req.PersistedLatestStates = cloneStates(snapshot.LatestStates)
	}
	projector := s.Projector
	if projector == nil {
		projector = DefaultProjector{}
	}
	return projector.Project(ctx, req)
}

func outcomeFromCheckResult(req CheckRequest, result CheckResult) Outcome {
	updatedAt := result.CheckedAt
	if updatedAt.IsZero() {
		updatedAt = req.Now
	}
	outcome := Outcome{
		SourceStates:           cloneStates(result.States),
		ProbeResults:           cloneProbes(result.Probes),
		CheckStarted:           true,
		CheckFinished:          true,
		CheckBeforePairing:     req.Reason == ActionCheckAccess,
		ExtractionWork:         0,
		UploadWork:             0,
		VisibleStatusUpdatedAt: updatedAt,
		VisibleUpdateLatency:   result.Elapsed,
		RecoverableErrorShown:  result.Recoverable,
		Crashed:                false,
	}
	if req.Reason == ActionRetry && anyNeedsFullDiskAccess(result.States) {
		outcome.RestartGuidanceShown = true
	}
	return outcome
}

func recoverableAccessCheckOutcome(req CheckRequest) Outcome {
	return Outcome{
		CheckStarted:           true,
		CheckFinished:          true,
		CheckBeforePairing:     req.Reason == ActionCheckAccess,
		RecoverableErrorShown:  true,
		Crashed:                false,
		VisibleStatusUpdatedAt: req.Now,
	}
}

func recoverableSyncGateOutcome() Outcome {
	return Outcome{
		CheckStarted:          true,
		CheckFinished:         true,
		CheckBeforeSync:       true,
		RecoverableErrorShown: true,
		Crashed:               false,
	}
}

func outcomeFromSettingsOpenResult(result SettingsOpenResult) Outcome {
	return Outcome{
		SettingsPaneOpened:        result.OpenedPane,
		FallbackInstructionsShown: result.FallbackInstructionsShown,
		Crashed:                   false,
	}
}

func anyNeedsFullDiskAccess(states map[SourceName]AccessState) bool {
	for _, state := range states {
		if state == StateNeedsFullDiskAccess {
			return true
		}
	}
	return false
}

func cloneProbes(probes map[SourceName]ProbeResult) map[SourceName]ProbeResult {
	if probes == nil {
		return nil
	}
	out := make(map[SourceName]ProbeResult, len(probes))
	for source, probe := range probes {
		out[source] = probe
	}
	return out
}

func cloneSkippedSources(skipped map[SourceName]string) map[SourceName]string {
	if skipped == nil {
		return nil
	}
	out := make(map[SourceName]string, len(skipped))
	for source, reason := range skipped {
		out[source] = reason
	}
	return out
}
