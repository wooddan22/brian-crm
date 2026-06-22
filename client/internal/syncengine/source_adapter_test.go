package syncengine

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestAppleMailSourceAdapterRunsInjectedProductionSlot(t *testing.T) {
	ctx := context.Background()
	called := false
	adapter := NewAppleMailSourceAdapter(func(ctx context.Context, req SourceRunRequest) (SourceRunResult, error) {
		called = true
		if req.Trigger != TriggerManual {
			t.Fatalf("trigger = %q, want manual", req.Trigger)
		}
		return SourceRunResult{
			Summary:   SourceSummary{Name: SourceAppleMail, Status: SourceSucceeded},
			Attempted: 3,
			Created:   2,
		}, nil
	})

	result, err := adapter.RunSource(ctx, SourceRunRequest{Trigger: TriggerManual})
	if err != nil {
		t.Fatalf("RunSource() error = %v", err)
	}
	if !called {
		t.Fatalf("injected Apple Mail runner was not called")
	}
	if result.Summary.Name != SourceAppleMail || result.Attempted != 3 || result.Created != 2 {
		t.Fatalf("result = %#v, want Apple Mail fake result", result)
	}
}

func TestIMessageSourceAdapterRunsInjectedProductionSlot(t *testing.T) {
	ctx := context.Background()
	called := false
	adapter := NewIMessageSourceAdapter(func(ctx context.Context, req SourceRunRequest) (SourceRunResult, error) {
		called = true
		return SourceRunResult{
			Summary:   SourceSummary{Name: SourceIMessage, Status: SourceFailed, Diagnostic: "safe fake diagnostic"},
			Attempted: 1,
			Errors:    1,
		}, nil
	})

	result, err := adapter.RunSource(ctx, SourceRunRequest{Trigger: TriggerScheduled})
	if err != nil {
		t.Fatalf("RunSource() error = %v", err)
	}
	if !called {
		t.Fatalf("injected iMessage runner was not called")
	}
	if result.Summary.Name != SourceIMessage || result.Errors != 1 {
		t.Fatalf("result = %#v, want iMessage fake result", result)
	}
}

func TestSourceAdapterWithoutInjectedRunnerFailsBeforeLocalOrCloudSideEffects(t *testing.T) {
	adapter := NewAppleMailSourceAdapter(nil)

	result, err := adapter.RunSource(context.Background(), SourceRunRequest{Trigger: TriggerManual})
	if !errors.Is(err, ErrNotImplemented) {
		t.Fatalf("RunSource() error = %v, want ErrNotImplemented", err)
	}
	if !reflect.DeepEqual(result, SourceRunResult{}) {
		t.Fatalf("result = %#v, want zero result", result)
	}
}
