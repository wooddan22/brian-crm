package appshell

import (
	"context"
	"slices"
	"testing"

	"salesdeal/client/internal/sourceaccess"
)

func TestRunSyncWithAccessGateUsesPreSyncRefreshForManualAndScheduledSync(t *testing.T) {
	for _, action := range []sourceaccess.Action{sourceaccess.ActionBeforeManualSync, sourceaccess.ActionBeforeScheduled} {
		t.Run(string(action), func(t *testing.T) {
			sourceAccess := &recordingSyncSourceAccessService{syncOutcome: sourceaccess.Outcome{
				CheckBeforeSync: true,
				SourceStates: map[sourceaccess.SourceName]sourceaccess.AccessState{
					sourceaccess.SourceAppleMail: sourceaccess.StateReady,
					sourceaccess.SourceMessages:  sourceaccess.StateNeedsFullDiskAccess,
				},
				SyncedSources:  []sourceaccess.SourceName{sourceaccess.SourceAppleMail},
				SkippedSources: map[sourceaccess.SourceName]string{sourceaccess.SourceMessages: "Messages skipped: Needs Full Disk Access"},
				ExtractionWork: 1,
				UploadWork:     1,
			}}
			app := NewApp(Dependencies{SourceAccess: sourceAccess})

			outcome, err := app.RunSyncWithAccessGate(context.Background(), action)
			if err != nil {
				t.Fatalf("RunSyncWithAccessGate() error = %v", err)
			}
			if len(sourceAccess.syncRequests) != 1 {
				t.Fatalf("sync requests = %d, want 1", len(sourceAccess.syncRequests))
			}
			request := sourceAccess.syncRequests[0]
			if request.Action != action {
				t.Fatalf("sync request action = %q, want %q", request.Action, action)
			}
			if !request.Stale {
				t.Fatalf("sync request stale = false, want pre-sync access refresh")
			}
			if !outcome.CheckBeforeSync {
				t.Fatalf("CheckBeforeSync = false, want access refresh before sync admission")
			}
			if !slices.Equal(outcome.SyncedSources, []sourceaccess.SourceName{sourceaccess.SourceAppleMail}) {
				t.Fatalf("SyncedSources = %#v, want Apple Mail only", outcome.SyncedSources)
			}
			if outcome.SkippedSources[sourceaccess.SourceMessages] == "" {
				t.Fatalf("Messages skip reason missing: %#v", outcome.SkippedSources)
			}
		})
	}
}

func TestRunSyncWithAccessGateAllBlockedDoesNoExtractionOrUpload(t *testing.T) {
	sourceAccess := &recordingSyncSourceAccessService{syncOutcome: sourceaccess.Outcome{
		CheckBeforeSync: true,
		TopLevelStatus:  "Access needed",
		SkippedSources: map[sourceaccess.SourceName]string{
			sourceaccess.SourceAppleMail: "Apple Mail skipped: Needs Full Disk Access",
			sourceaccess.SourceMessages:  "Messages skipped: Unsupported source layout",
		},
	}}
	app := NewApp(Dependencies{SourceAccess: sourceAccess})

	outcome, err := app.RunSyncWithAccessGate(context.Background(), sourceaccess.ActionBeforeManualSync)
	if err != nil {
		t.Fatalf("RunSyncWithAccessGate() error = %v", err)
	}
	if outcome.TopLevelStatus != "Access needed" {
		t.Fatalf("TopLevelStatus = %q, want Access needed", outcome.TopLevelStatus)
	}
	if outcome.ExtractionWork != 0 || outcome.UploadWork != 0 {
		t.Fatalf("work extraction=%d upload=%d, want none", outcome.ExtractionWork, outcome.UploadWork)
	}
}

type recordingSyncSourceAccessService struct {
	recordingSourceAccessService
	syncRequests []sourceaccess.SyncGateRequest
	syncOutcome  sourceaccess.Outcome
	syncErr      error
}

func (s *recordingSyncSourceAccessService) RunSyncWithAccessGate(_ context.Context, req sourceaccess.SyncGateRequest) (sourceaccess.Outcome, error) {
	s.syncRequests = append(s.syncRequests, req)
	return s.syncOutcome, s.syncErr
}
