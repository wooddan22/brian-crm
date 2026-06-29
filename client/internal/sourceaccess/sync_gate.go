package sourceaccess

import (
	"context"
	"sort"
)

// DefaultSyncGate derives ready and skipped sources from the latest access
// states without performing extraction or upload work itself.
type DefaultSyncGate struct{}

// GateSync admits only Ready sources and records source-specific skip status
// for every blocked source.
func (DefaultSyncGate) GateSync(_ context.Context, req SyncGateRequest) (SyncGateResult, error) {
	order := syncSourceOrder(req.SourceOrder, req.SourceStates)
	result := SyncGateResult{
		CheckBeforeSync: true,
		SkippedSources:  make(map[SourceName]string),
	}
	for _, source := range order {
		state, ok := req.SourceStates[source]
		if !ok {
			continue
		}
		if state == StateReady {
			result.ReadySources = append(result.ReadySources, source)
			continue
		}
		result.SkippedSources[source] = string(source) + " skipped: " + string(state)
	}
	result.TopLevelStatus = syncTopLevelStatus(len(result.ReadySources), len(result.SkippedSources))
	return result, nil
}

func syncTopLevelStatus(ready, skipped int) string {
	switch {
	case ready == 0 && skipped > 0:
		return "Access needed"
	case ready > 0 && skipped > 0:
		return "Partial access"
	case ready > 0:
		return "Ready"
	default:
		return "Access needed"
	}
}

func syncSourceOrder(requested []SourceName, states map[SourceName]AccessState) []SourceName {
	seen := make(map[SourceName]bool, len(states))
	order := make([]SourceName, 0, len(states))
	for _, source := range requested {
		if seen[source] {
			continue
		}
		if _, ok := states[source]; !ok {
			continue
		}
		seen[source] = true
		order = append(order, source)
	}
	for _, source := range []SourceName{SourceAppleMail, SourceMessages} {
		if seen[source] {
			continue
		}
		if _, ok := states[source]; !ok {
			continue
		}
		seen[source] = true
		order = append(order, source)
	}
	var extra []SourceName
	for source := range states {
		if !seen[source] {
			extra = append(extra, source)
		}
	}
	sort.Slice(extra, func(i, j int) bool {
		return extra[i] < extra[j]
	})
	order = append(order, extra...)
	return order
}
