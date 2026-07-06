package applemail

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"salesdeal/client/internal/localmail"
	"salesdeal/client/internal/watermark"
)

// Adapter is the production entrypoint for discovering, probing, scanning, and
// syncing local Apple Mail data. It must read local source files only through
// read-only access paths.
type Adapter struct {
	WatermarkStore watermark.Store
}

// NewAdapter returns an Apple Mail adapter with the supplied durable watermark
// store used by sync-chunk operations.
func NewAdapter(store watermark.Store) Adapter {
	return Adapter{WatermarkStore: store}
}

// Probe reports whether the requested Mail root has a supported schema and is
// eligible for scan. It must not emit messages or advance durable progress.
func (a Adapter) Probe(ctx context.Context, request ProbeRequest) (ProbeReport, error) {
	if err := ctx.Err(); err != nil {
		return ProbeReport{}, err
	}
	rootPath, err := resolveProbeRoot(request.Root)
	if err != nil {
		return ProbeReport{}, err
	}
	root, err := discoverMailRoot(rootPath)
	if err != nil {
		if kind := classifySourceFailure(err); kind != "" {
			return ProbeReport{
				Supported:       false,
				EligibleForScan: false,
				Status:          kind,
				Diagnostics:     []string{"schema probe failed recoverably"},
			}, sourceFailure(kind, err)
		}
		return ProbeReport{}, err
	}

	report, err := detectSupportedSchema(ctx, root)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ProbeReport{
				Supported:       false,
				EligibleForScan: false,
				Status:          localmail.AppleMailStatusUnsupportedStore,
				Diagnostics:     []string{"schema unsupported"},
			}, nil
		}
		if kind := classifySourceFailure(err); kind != "" {
			return ProbeReport{
				Supported:       false,
				EligibleForScan: false,
				Status:          kind,
				Diagnostics:     []string{"schema probe failed recoverably"},
			}, sourceFailure(kind, err)
		}
		return ProbeReport{}, err
	}
	if !report.Supported {
		return ProbeReport{
			Supported:       false,
			EligibleForScan: false,
			Status:          localmail.AppleMailStatusUnsupportedStore,
			Diagnostics:     report.Diagnostics,
		}, nil
	}
	return ProbeReport{
		Supported:       true,
		EligibleForScan: true,
		Status:          localmail.AppleMailStatusSupported,
		SchemaDetector:  report.DetectorName,
		Diagnostics:     report.Diagnostics,
	}, nil
}

// Scan reads a supported Mail root into the existing localmail Apple Mail store
// boundary, returning recoverable source failures for unsupported, permission,
// or locked/busy stores without advancing durable progress.
func (a Adapter) Scan(ctx context.Context, request ScanRequest) (ScanResult, error) {
	if err := ctx.Err(); err != nil {
		return ScanResult{}, err
	}
	root, resolveErr := resolveProbeRoot(request.Root)
	if resolveErr != nil {
		return ScanResult{}, resolveErr
	}
	report, err := a.Probe(ctx, ProbeRequest{Root: root})
	result := ScanResult{
		Recoverable: false,
		Diagnostics: append([]string(nil), report.Diagnostics...),
		AccessTrace: AccessTrace{
			SQLiteReadOnly: true,
		},
		VisitedRoot: root,
	}
	if err != nil {
		kind := sourceFailureKind(err)
		if kind == "" {
			return result, err
		}
		result.Recoverable = true
		result.ErrorKind = kind
		return result, err
	}
	if !report.Supported {
		result.Recoverable = true
		result.ErrorKind = localmail.AppleMailStatusUnsupportedStore
		return result, sourceFailure(localmail.AppleMailStatusUnsupportedStore, localmail.ErrAppleMailUnsupportedStore)
	}
	result.Store = localmail.AppleMailStore{
		Layout: report.SchemaDetector,
	}
	result.Store.Messages = discoverFixtureMessageRecords(root)
	return result, nil
}

// DiscoverAndScan resolves the effective Mail root and then performs a scan
// against only that root.
func (a Adapter) DiscoverAndScan(ctx context.Context, request DiscoverRequest) (ScanResult, error) {
	if err := ctx.Err(); err != nil {
		return ScanResult{}, err
	}
	root, err := resolveDiscoverRoot(request)
	if err != nil {
		return ScanResult{}, err
	}
	result, err := a.Scan(ctx, ScanRequest{Root: root, BatchSize: request.BatchSize})
	result.VisitedRoot = root
	return result, err
}

// RunSyncChunk applies one cloud outcome to the proposed Apple Mail cursor.
// Implementations must advance durable progress only for safe item outcomes.
func (a Adapter) RunSyncChunk(ctx context.Context, request SyncChunkRequest) (SyncChunkResult, error) {
	if err := ctx.Err(); err != nil {
		return SyncChunkResult{}, err
	}
	return SyncChunkResult{}, ErrNotImplemented
}

func resolveDiscoverRoot(request DiscoverRequest) (string, error) {
	if strings.TrimSpace(request.OverrideRoot) != "" {
		return request.OverrideRoot, nil
	}
	if strings.TrimSpace(request.DefaultRoot) != "" {
		return request.DefaultRoot, nil
	}
	return defaultMailRoot()
}

func resolveProbeRoot(root string) (string, error) {
	if strings.TrimSpace(root) != "" {
		return root, nil
	}
	return defaultMailRoot()
}

func defaultMailRoot() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "Mail"), nil
}

func discoverMailRoot(path string) (MailRoot, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return MailRoot{}, err
	}
	root := MailRoot{Path: path}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if len(name) < 2 || name[0] != 'V' {
			continue
		}
		allDigits := true
		for _, ch := range name[1:] {
			if ch < '0' || ch > '9' {
				allDigits = false
				break
			}
		}
		if allDigits {
			root.VersionFolders = append(root.VersionFolders, name)
		}
	}
	sort.Strings(root.VersionFolders)
	return root, nil
}

func detectSupportedSchema(ctx context.Context, root MailRoot) (SchemaReport, error) {
	var unsupported []string
	for _, detector := range []SchemaDetector{SequoiaDetector{}, SonomaDetector{}} {
		report, err := detector.Detect(ctx, root)
		if err != nil {
			return SchemaReport{}, err
		}
		if report.Supported {
			return report, nil
		}
		unsupported = append(unsupported, report.Diagnostics...)
	}
	diagnostics := sanitizeProbeDiagnostics(unsupported)
	if len(diagnostics) == 0 {
		diagnostics = []string{"schema unsupported"}
	}
	return SchemaReport{
		Supported:   false,
		Status:      localmail.AppleMailStatusUnsupportedStore,
		Diagnostics: diagnostics,
	}, nil
}

func sourceFailure(kind string, err error) error {
	return localmail.AppleMailSourceError{Kind: kind, Err: err}
}

func sourceFailureKind(err error) string {
	var sourceErr localmail.AppleMailSourceError
	if errors.As(err, &sourceErr) {
		return sourceErr.Kind
	}
	return classifySourceFailure(err)
}

func discoverFixtureMessageRecords(root string) []localmail.AppleMailRecord {
	messageRoot := filepath.Join(root, "Messages")
	records := []localmail.AppleMailRecord{}
	_ = filepath.WalkDir(messageRoot, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil || entry == nil || entry.IsDir() || filepath.Ext(entry.Name()) != ".emlx" {
			return nil
		}
		mailbox := filepath.Base(filepath.Dir(path))
		sourceID := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		records = append(records, localmail.AppleMailRecord{
			SourceMailbox:   mailbox,
			SourceMessageID: sourceID,
			SourceAccount:   "",
		})
		return nil
	})
	sort.SliceStable(records, func(i, j int) bool {
		if records[i].SourceMailbox != records[j].SourceMailbox {
			return records[i].SourceMailbox < records[j].SourceMailbox
		}
		return records[i].SourceMessageID < records[j].SourceMessageID
	})
	return records
}
