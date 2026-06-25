package appui

import (
	"context"
	"errors"
	"sort"
	"time"

	"salesdeal/client/internal/sourceaccess"
)

// AccessShellApp is the source-access surface consumed by Wails-facing access
// checklist controls.
type AccessShellApp interface {
	CheckAccess(context.Context) (sourceaccess.Outcome, error)
	RetryAccessCheck(context.Context) (sourceaccess.Outcome, error)
	OpenFullDiskAccessSettings(context.Context) (sourceaccess.Outcome, error)
	AccessDiagnostics(context.Context) (sourceaccess.Outcome, error)
}

// AccessChecklistViewModel is the presenter contract for per-source access
// state, actions, diagnostics, and accessibility labels.
type AccessChecklistViewModel struct {
	TopLevelStatus       string
	Sources              []AccessSourceRow
	Diagnostics          string
	FallbackInstructions bool
	RecoverableError     bool
	RestartGuidance      bool
	ChecklistShown       bool
	VisibleUpdateLatency time.Duration
	AccessibilityLabels  []string
}

// AccessSourceRow is the Wails-facing view for one local source row.
type AccessSourceRow struct {
	Source             sourceaccess.SourceName
	State              sourceaccess.AccessState
	Copy               []string
	Actions            []string
	AccessibilityLabel string
}

// RenderAccessChecklist renders the proactive access checklist when the app is
// paired/configured before first sync or when access status is otherwise shown.
func (p Presenter) RenderAccessChecklist(ctx context.Context) (AccessChecklistViewModel, error) {
	app, err := p.accessApp()
	if err != nil {
		return accessRecoverableViewModel(), err
	}
	outcome, err := app.AccessDiagnostics(ctx)
	return accessChecklistViewModelFrom(ctx, outcome), err
}

// CheckAccess is the Wails-facing binding for an explicit local access check.
func (p Presenter) CheckAccess(ctx context.Context) (AccessChecklistViewModel, error) {
	app, err := p.accessApp()
	if err != nil {
		return accessRecoverableViewModel(), err
	}
	outcome, err := app.CheckAccess(ctx)
	return accessChecklistViewModelFrom(ctx, outcome), err
}

// RetryAccessCheck is the Wails-facing binding used after a user grants access
// outside the app.
func (p Presenter) RetryAccessCheck(ctx context.Context) (AccessChecklistViewModel, error) {
	app, err := p.accessApp()
	if err != nil {
		return accessRecoverableViewModel(), err
	}
	outcome, err := app.RetryAccessCheck(ctx)
	return accessChecklistViewModelFrom(ctx, outcome), err
}

// OpenFullDiskAccessSettings is the Wails-facing binding for recovery guidance.
func (p Presenter) OpenFullDiskAccessSettings(ctx context.Context) (AccessChecklistViewModel, error) {
	app, err := p.accessApp()
	if err != nil {
		return accessRecoverableViewModel(), err
	}
	outcome, err := app.OpenFullDiskAccessSettings(ctx)
	return accessChecklistViewModelFrom(ctx, outcome), err
}

// CopyAccessDiagnostics returns sanitized diagnostics suitable for clipboard
// copy and support review.
func (p Presenter) CopyAccessDiagnostics(ctx context.Context) (string, error) {
	app, err := p.accessApp()
	if err != nil {
		return "", err
	}
	outcome, err := app.AccessDiagnostics(ctx)
	return sourceaccess.RedactDiagnosticsText(outcome.Diagnostics, nil), err
}

func (p Presenter) accessApp() (AccessShellApp, error) {
	if p.AccessApp != nil {
		return p.AccessApp, nil
	}
	if app, ok := p.App.(AccessShellApp); ok {
		return app, nil
	}
	return nil, errors.New("access app facade unavailable")
}

func accessChecklistViewModelFrom(ctx context.Context, outcome sourceaccess.Outcome) AccessChecklistViewModel {
	states := outcome.SourceStates
	if states == nil {
		states = outcome.PersistedLatestStates
	}
	projected, err := sourceaccess.Service{}.Render(ctx, sourceaccess.ProjectRequest{
		Configured:                true,
		Paired:                    true,
		FirstSync:                 true,
		States:                    states,
		Diagnostics:               outcome.Diagnostics,
		SettingsOpen:              sourceaccess.SettingsOpenResult{OpenedPane: outcome.SettingsPaneOpened, FallbackInstructionsShown: outcome.FallbackInstructionsShown},
		Recoverable:               outcome.RecoverableErrorShown,
		RestartGuidance:           outcome.RestartGuidanceShown,
		VisibleStatusUpdatedAt:    outcome.VisibleStatusUpdatedAt,
		VisibleUpdateLatency:      outcome.VisibleUpdateLatency,
		LastSuccessfulAccessCheck: outcome.LastSuccessfulAccessCheckTime,
		PersistedLatestStates:     outcome.PersistedLatestStates,
	})
	if err == nil {
		outcome = mergeAccessProjection(outcome, projected)
	}
	return accessViewModelFromProjectedOutcome(outcome)
}

func accessViewModelFromProjectedOutcome(outcome sourceaccess.Outcome) AccessChecklistViewModel {
	sources := make([]sourceaccess.SourceName, 0, len(outcome.SourceStates))
	for source := range outcome.SourceStates {
		sources = append(sources, source)
	}
	sort.Slice(sources, func(i, j int) bool {
		if sources[i] == sourceaccess.SourceAppleMail {
			return true
		}
		if sources[j] == sourceaccess.SourceAppleMail {
			return false
		}
		if sources[i] == sourceaccess.SourceMessages {
			return true
		}
		if sources[j] == sourceaccess.SourceMessages {
			return false
		}
		return sources[i] < sources[j]
	})

	rows := make([]AccessSourceRow, 0, len(sources))
	for _, source := range sources {
		rows = append(rows, AccessSourceRow{
			Source:             source,
			State:              outcome.SourceStates[source],
			Copy:               append([]string(nil), outcome.VisibleCopy[source]...),
			Actions:            append([]string(nil), outcome.SourceActions[source]...),
			AccessibilityLabel: string(source) + " access state",
		})
	}
	return AccessChecklistViewModel{
		TopLevelStatus:       outcome.TopLevelStatus,
		Sources:              rows,
		Diagnostics:          sourceaccess.RedactDiagnosticsText(outcome.Diagnostics, nil),
		FallbackInstructions: outcome.FallbackInstructionsShown,
		RecoverableError:     outcome.RecoverableErrorShown,
		RestartGuidance:      outcome.RestartGuidanceShown,
		ChecklistShown:       outcome.ChecklistShown,
		VisibleUpdateLatency: outcome.VisibleUpdateLatency,
		AccessibilityLabels:  append([]string(nil), outcome.AccessibilityLabels...),
	}
}

func mergeAccessProjection(base, projected sourceaccess.Outcome) sourceaccess.Outcome {
	if base.SourceStates == nil {
		base.SourceStates = projected.SourceStates
	}
	if base.VisibleCopy == nil {
		base.VisibleCopy = projected.VisibleCopy
	}
	if base.SourceActions == nil {
		base.SourceActions = projected.SourceActions
	}
	if base.TopLevelStatus == "" {
		base.TopLevelStatus = projected.TopLevelStatus
	}
	if base.Diagnostics == "" {
		base.Diagnostics = projected.Diagnostics
	}
	if !base.FallbackInstructionsShown {
		base.FallbackInstructionsShown = projected.FallbackInstructionsShown
	}
	if !base.RecoverableErrorShown {
		base.RecoverableErrorShown = projected.RecoverableErrorShown
	}
	if !base.RestartGuidanceShown {
		base.RestartGuidanceShown = projected.RestartGuidanceShown
	}
	if len(base.AccessibilityLabels) == 0 {
		base.AccessibilityLabels = projected.AccessibilityLabels
	}
	if !base.ChecklistShown {
		base.ChecklistShown = projected.ChecklistShown
	}
	return base
}

func accessRecoverableViewModel() AccessChecklistViewModel {
	return AccessChecklistViewModel{RecoverableError: true}
}
