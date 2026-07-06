package applemail

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mattn/go-sqlite3"
)

func TestDiscoverAndScanRootSelectionPrefersOverride(t *testing.T) {
	defaultRoot := newProbeFixtureRoot(t, "macos14-sonoma", []string{"V9"}, nil)
	overrideRoot := newProbeFixtureRoot(t, "macos15-sequoia", []string{"V10"}, nil)

	withoutOverride, err := NewAdapter(nil).DiscoverAndScan(context.Background(), DiscoverRequest{
		DefaultRoot: defaultRoot,
	})
	if err != nil {
		t.Fatalf("DiscoverAndScan(default) error = %v", err)
	}
	if withoutOverride.VisitedRoot != defaultRoot || withoutOverride.Store.Layout != "macos14-sonoma" {
		t.Fatalf("default result = %#v, want default root layout", withoutOverride)
	}

	withOverride, err := NewAdapter(nil).DiscoverAndScan(context.Background(), DiscoverRequest{
		DefaultRoot:  defaultRoot,
		OverrideRoot: overrideRoot,
	})
	if err != nil {
		t.Fatalf("DiscoverAndScan(override) error = %v", err)
	}
	if withOverride.VisitedRoot != overrideRoot {
		t.Fatalf("VisitedRoot = %q, want override %q", withOverride.VisitedRoot, overrideRoot)
	}
	if withOverride.Store.Layout != "macos15-sequoia" {
		t.Fatalf("Store.Layout = %q, want override root layout", withOverride.Store.Layout)
	}
}

func TestProbeRuntimeSchemaSelectionUsesCapabilitiesNotVersionFolders(t *testing.T) {
	tests := []struct {
		name    string
		layout  string
		folders []string
		want    string
	}{
		{name: "sonoma in sequoia folder", layout: "macos14-sonoma", folders: []string{"V10"}, want: "macos14-sonoma"},
		{name: "sequoia in sonoma folder", layout: "macos15-sequoia", folders: []string{"V9"}, want: "macos15-sequoia"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := newProbeFixtureRoot(t, tt.layout, tt.folders, nil)
			report, err := NewAdapter(nil).Probe(context.Background(), ProbeRequest{Root: root})
			if err != nil {
				t.Fatalf("Probe() error = %v", err)
			}
			if !report.Supported || report.SchemaDetector != tt.want {
				t.Fatalf("report = %#v, want supported with detector %q", report, tt.want)
			}
		})
	}
}

func TestProbeUnsupportedReportsMissingCapabilities(t *testing.T) {
	root := newSQLiteProbeRoot(t, func(db *sql.DB) {
		mustExec(t, db, `CREATE TABLE messages (message_id TEXT)`)
		mustExec(t, db, `CREATE TABLE mailboxes (url TEXT)`)
	})

	report, err := NewAdapter(nil).Probe(context.Background(), ProbeRequest{Root: root})
	if err != nil {
		t.Fatalf("Probe() error = %v", err)
	}
	if report.Supported || report.Status != "unsupported_store" {
		t.Fatalf("report = %#v, want unsupported_store", report)
	}
	if !containsDiagnostic(report.Diagnostics, "schema missing required capabilities") {
		t.Fatalf("Diagnostics = %#v, want coarse missing capability diagnostic", report.Diagnostics)
	}
}

func TestRecoverableClassificationForPermissionAndLockedBusy(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{name: "permission", err: os.ErrPermission, want: "permission_denied"},
		{name: "sqlite busy", err: sqlite3.ErrBusy, want: "locked_or_busy"},
		{name: "sqlite locked", err: sqlite3.ErrLocked, want: "locked_or_busy"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			kind := classifySourceFailure(tt.err)
			if kind != tt.want {
				t.Fatalf("classifySourceFailure(%v) = %q, want %q", tt.err, kind, tt.want)
			}
		})
	}
}

func TestSQLiteReadOnlyDSNConstruction(t *testing.T) {
	dsn := sqliteReadOnlyDSN(filepath.Join(t.TempDir(), "Envelope Index.sqlite"))
	for _, want := range []string{"file:", "mode=ro", "immutable=1", "_query_only=1"} {
		if !strings.Contains(dsn, want) {
			t.Fatalf("sqliteReadOnlyDSN() = %q, want %q", dsn, want)
		}
	}
	if strings.Contains(dsn, "mode=rw") || strings.Contains(dsn, "mode=rwc") {
		t.Fatalf("sqliteReadOnlyDSN() = %q, want no write-capable mode", dsn)
	}
}

func TestSanitizeProbeDiagnosticsRedactsPathsAndSecrets(t *testing.T) {
	inputs := []string{
		"/Users/example/Library/Mail/V10/Envelope Index.sqlite: Message-ID: <secret@example.test>",
		"Authorization: Bearer raw-token",
		"PAIR-SECRET",
		"Customer body secret should not appear",
	}
	for _, diagnostic := range sanitizeProbeDiagnostics(inputs) {
		for _, forbidden := range []string{"/Users/", "/Library/Mail", "Message-ID:", "Authorization:", "Bearer raw-token", "PAIR-SECRET", "Customer body secret"} {
			if strings.Contains(diagnostic, forbidden) {
				t.Fatalf("diagnostic %q contains forbidden %q", diagnostic, forbidden)
			}
		}
	}
}

func newProbeFixtureRoot(t *testing.T, layout string, folders []string, missing []string) string {
	t.Helper()
	root := t.TempDir()
	if len(folders) == 0 {
		folders = []string{"V10"}
	}
	for _, folder := range folders {
		if err := os.MkdirAll(filepath.Join(root, folder), 0o755); err != nil {
			t.Fatalf("MkdirAll() error = %v", err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "Envelope Index.sqlite"), []byte("layout="+layout+"\n"), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "fixture.capabilities"), []byte(strings.Join(missing, "\n")), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	return root
}

func newSQLiteProbeRoot(t *testing.T, setup func(*sql.DB)) string {
	t.Helper()
	root := t.TempDir()
	path := filepath.Join(root, "Envelope Index.sqlite")
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatalf("sql.Open() error = %v", err)
	}
	defer db.Close()
	setup(db)
	return root
}

func mustExec(t *testing.T, db *sql.DB, statement string) {
	t.Helper()
	if _, err := db.Exec(statement); err != nil {
		t.Fatalf("Exec(%q) error = %v", statement, err)
	}
}

func containsDiagnostic(diagnostics []string, want string) bool {
	for _, diagnostic := range diagnostics {
		if strings.Contains(diagnostic, want) {
			return true
		}
	}
	return false
}

func TestClassifySourceFailureIgnoresNil(t *testing.T) {
	if got := classifySourceFailure(nil); got != "" {
		t.Fatalf("classifySourceFailure(nil) = %q, want empty", got)
	}
	if got := classifySourceFailure(errors.New("ordinary failure")); got != "" {
		t.Fatalf("classifySourceFailure(ordinary) = %q, want empty", got)
	}
}
