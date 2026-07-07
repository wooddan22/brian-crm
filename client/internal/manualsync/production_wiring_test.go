package manualsync

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"salesdeal/client/internal/cloudsync"
	"salesdeal/client/internal/syncengine"
	"salesdeal/client/internal/watermark"
)

func TestProductionAppleMailSourceRunnerUsesSyncengineAdapterFactory(t *testing.T) {
	bundle, err := NewProductionAppleMailSourceRunner(ProductionAppleMailSourceDependencies{
		APIURLProvider:   staticAPIURLProvider("https://crm.example.test"),
		TokenProvider:    staticTokenProvider("device-token"),
		WatermarkStore:   watermark.NewSQLiteStore(t.TempDir()),
		AppleMailAdapter: fakeAppleMailAdapter{},
		CloudSync:        fakeCloudSyncRunner{},
	})
	if err != nil {
		t.Fatalf("NewProductionAppleMailSourceRunner() error = %v", err)
	}

	if bundle.Runner == nil {
		t.Fatal("Runner is nil")
	}
	if _, ok := bundle.Runner.(syncengine.SourceAdapter); !ok {
		t.Fatalf("Runner type = %T, want syncengine.SourceAdapter", bundle.Runner)
	}
	if bundle.Wiring.SourceRunnerFactory != "syncengine.NewAppleMailSourceAdapter" {
		t.Fatalf("SourceRunnerFactory = %q, want syncengine.NewAppleMailSourceAdapter", bundle.Wiring.SourceRunnerFactory)
	}
	if bundle.Runner.Name() != syncengine.SourceAppleMail {
		t.Fatalf("Runner.Name() = %q, want apple_mail", bundle.Runner.Name())
	}
}

func TestProductionAppleMailSourceRunnerEvidenceRepresentsDependencies(t *testing.T) {
	store := watermark.NewSQLiteStore(t.TempDir())
	bundle, err := NewProductionAppleMailSourceRunner(ProductionAppleMailSourceDependencies{
		APIURLProvider:   staticAPIURLProvider("https://crm.example.test"),
		TokenProvider:    staticTokenProvider("device-token"),
		WatermarkStore:   store,
		AppleMailAdapter: fakeAppleMailAdapter{},
		CloudSync:        fakeCloudSyncRunner{},
	})
	if err != nil {
		t.Fatalf("NewProductionAppleMailSourceRunner() error = %v", err)
	}

	wantWiring := Wiring{
		SourceRunnerFactory: "syncengine.NewAppleMailSourceAdapter",
		AppleMailAdapter:    "production",
		CloudSyncClient:     "production",
		APIURLConfig:        "production",
		TokenStore:          "production",
		WatermarkStore:      "durable",
	}
	if bundle.Wiring != wantWiring {
		t.Fatalf("Wiring = %#v, want %#v", bundle.Wiring, wantWiring)
	}
	if !bundle.Evidence.BuiltWithAPIURLConfig || !bundle.Evidence.BuiltWithTokenProvider ||
		!bundle.Evidence.BuiltWithCloudSyncClient || !bundle.Evidence.BuiltWithDurableWatermarkStore {
		t.Fatalf("Evidence = %#v, want production dependency evidence", bundle.Evidence)
	}
	if !reflect.DeepEqual(bundle.Evidence.SourceNames, []syncengine.SourceName{syncengine.SourceAppleMail}) {
		t.Fatalf("SourceNames = %#v, want Apple Mail only", bundle.Evidence.SourceNames)
	}
}

func TestCommandReadyPathWithoutRunnerFailsBeforeCoordinatorAdmission(t *testing.T) {
	coordinator := &recordingManualSyncCoordinator{}
	command := NewCommand(CommandDependencies{
		Readiness:   DefaultReadinessChecker{},
		Coordinator: coordinator,
	})

	result, err := command.Run(context.Background(), Request{
		APIURL:       "https://crm.example.test",
		DeviceToken:  "device-token",
		SourceAccess: AccessReady,
	})
	if !errors.Is(err, ErrNotImplemented) {
		t.Fatalf("Run() error = %v, want ErrNotImplemented", err)
	}
	if !reflect.DeepEqual(result, Result{}) {
		t.Fatalf("result = %#v, want zero result", result)
	}
	if coordinator.startCalls != 0 {
		t.Fatalf("coordinator StartRun calls = %d, want 0", coordinator.startCalls)
	}
}

type staticAPIURLProvider string

func (p staticAPIURLProvider) APIBaseURL(context.Context) (string, error) {
	return string(p), nil
}

type staticTokenProvider string

func (p staticTokenProvider) DeviceToken() (string, error) {
	return string(p), nil
}

type fakeAppleMailAdapter struct{}

func (fakeAppleMailAdapter) DiscoverAndScan(context.Context, AppleMailDiscoverRequest) (AppleMailScanResult, error) {
	return AppleMailScanResult{}, nil
}

type fakeCloudSyncRunner struct{}

func (fakeCloudSyncRunner) Run(context.Context, cloudsync.RunRequest) (cloudsync.RunResult, error) {
	return cloudsync.RunResult{}, nil
}
