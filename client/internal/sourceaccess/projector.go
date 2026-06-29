package sourceaccess

import (
	"context"
	"sort"
)

// DefaultProjector maps source-access facts to the Wails-facing access UX.
type DefaultProjector struct{}

// Project renders source-specific copy, recovery actions, diagnostics, and
// accessibility labels without adding private filesystem or message content.
func (DefaultProjector) Project(_ context.Context, req ProjectRequest) (Outcome, error) {
	states := cloneStates(req.States)
	if states == nil {
		states = map[SourceName]AccessState{}
	}

	outcome := Outcome{
		SourceStates:                  cloneStates(states),
		VisibleCopy:                   make(map[SourceName][]string, len(states)),
		SourceActions:                 make(map[SourceName][]string, len(states)),
		TopLevelStatus:                projectedTopLevelStatus(states),
		ChecklistShown:                req.Configured && req.Paired && req.FirstSync,
		Diagnostics:                   RedactDiagnosticsText(req.Diagnostics, nil),
		FallbackInstructionsShown:     req.SettingsOpen.FallbackInstructionsShown,
		SettingsPaneOpened:            req.SettingsOpen.OpenedPane,
		RecoverableErrorShown:         req.Recoverable,
		Crashed:                       false,
		VisibleStatusUpdatedAt:        req.VisibleStatusUpdatedAt,
		VisibleUpdateLatency:          req.VisibleUpdateLatency,
		RestartGuidanceShown:          req.RestartGuidance,
		LastSuccessfulAccessCheckTime: cloneTimes(req.LastSuccessfulAccessCheck),
		PersistedLatestStates:         cloneStates(req.PersistedLatestStates),
	}
	for _, source := range projectedSourceOrder(states) {
		state := states[source]
		outcome.VisibleCopy[source] = copyForSourceState(source, state)
		outcome.SourceActions[source] = actionsForSourceState(state)
		outcome.AccessibilityLabels = append(outcome.AccessibilityLabels, labelsForSourceState(source, state)...)
	}
	return outcome, nil
}

func projectedSourceOrder(states map[SourceName]AccessState) []SourceName {
	ordered := make([]SourceName, 0, len(states))
	for _, source := range []SourceName{SourceAppleMail, SourceMessages} {
		if _, ok := states[source]; ok {
			ordered = append(ordered, source)
		}
	}
	for source := range states {
		if source != SourceAppleMail && source != SourceMessages {
			ordered = append(ordered, source)
		}
	}
	sort.SliceStable(ordered, func(i, j int) bool {
		knownI := ordered[i] == SourceAppleMail || ordered[i] == SourceMessages
		knownJ := ordered[j] == SourceAppleMail || ordered[j] == SourceMessages
		if knownI != knownJ {
			return knownI
		}
		return ordered[i] < ordered[j]
	})
	return ordered
}

func projectedTopLevelStatus(states map[SourceName]AccessState) string {
	if len(states) == 0 {
		return "Not checked"
	}
	ready := 0
	actionRequired := 0
	checking := 0
	for _, state := range states {
		switch state {
		case StateReady:
			ready++
		case StateNeedsFullDiskAccess, StateUnsupportedSourceLayout, StateTemporarilyUnavailable, StateError:
			actionRequired++
		case StateChecking:
			checking++
		}
	}
	switch {
	case ready > 0 && actionRequired > 0:
		return "Partial access"
	case ready == 0 && actionRequired > 0:
		return "Access needed"
	case checking > 0:
		return "Checking"
	case ready == len(states):
		return "Ready"
	default:
		return "Not checked"
	}
}

func copyForSourceState(source SourceName, state AccessState) []string {
	name := string(source)
	switch state {
	case StateReady:
		return []string{name + " access is ready."}
	case StateNeedsFullDiskAccess:
		return []string{
			name + " needs Full Disk Access.",
			sourceDataName(source) + " can only be read after Full Disk Access is granted.",
		}
	case StateSourceDataUnavailable:
		return []string{name + " is not set up on this Mac or no local " + sourceDataShortName(source) + " was found."}
	case StateUnsupportedSourceLayout:
		return []string{name + " local app data format is not supported yet.", "Copy diagnostics for support."}
	case StateTemporarilyUnavailable:
		return []string{name + " is temporarily unavailable. The app will retry later."}
	case StateError:
		return []string{name + " access check hit an error. Retry or copy diagnostics."}
	case StateChecking:
		return []string{"Checking " + name + " access."}
	default:
		return []string{name + " access has not been checked."}
	}
}

func sourceDataName(source SourceName) string {
	switch source {
	case SourceAppleMail:
		return "Local Mail data"
	case SourceMessages:
		return "Local Messages data"
	default:
		return "Local source data"
	}
}

func sourceDataShortName(source SourceName) string {
	switch source {
	case SourceAppleMail:
		return "Mail data"
	case SourceMessages:
		return "Messages data"
	default:
		return "source data"
	}
}

func actionsForSourceState(state AccessState) []string {
	switch state {
	case StateNeedsFullDiskAccess:
		return []string{"open_system_settings", "retry_access_check", "copy_diagnostics"}
	case StateUnsupportedSourceLayout:
		return []string{"copy_diagnostics"}
	case StateTemporarilyUnavailable:
		return []string{"retry_access_check", "copy_diagnostics"}
	case StateError:
		return []string{"retry_access_check", "copy_diagnostics"}
	case StateNotChecked:
		return []string{"retry_access_check"}
	default:
		return nil
	}
}

func labelsForSourceState(source SourceName, state AccessState) []string {
	name := string(source)
	labels := []string{name + " access state"}
	for _, action := range actionsForSourceState(state) {
		switch action {
		case "open_system_settings":
			labels = append(labels, "Open System Settings for "+name)
		case "retry_access_check":
			labels = append(labels, "Retry "+name+" access check")
		case "copy_diagnostics":
			labels = append(labels, "Copy "+name+" diagnostics")
		}
	}
	return labels
}
