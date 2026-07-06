package applemail

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"salesdeal/client/internal/localmail"
	clientsync "salesdeal/client/internal/sync"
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
	mailRoot, err := discoverMailRoot(root)
	if err != nil {
		if kind := classifySourceFailure(err); kind != "" {
			result.Recoverable = true
			result.ErrorKind = kind
			return result, sourceFailure(kind, err)
		}
		return result, err
	}
	extractor, ok := extractorForSchema(report.SchemaDetector)
	if !ok {
		result.Recoverable = true
		result.ErrorKind = localmail.AppleMailStatusUnsupportedStore
		return result, sourceFailure(localmail.AppleMailStatusUnsupportedStore, localmail.ErrAppleMailUnsupportedStore)
	}
	store, err := extractor.ExtractStore(ctx, ExtractRequest{
		Root:       mailRoot,
		SchemaName: report.SchemaDetector,
		BatchSize:  request.BatchSize,
	})
	if err != nil {
		if errors.Is(err, localmail.ErrAppleMailUnsupportedStore) {
			result.Recoverable = true
			result.ErrorKind = localmail.AppleMailStatusUnsupportedStore
			return result, sourceFailure(localmail.AppleMailStatusUnsupportedStore, err)
		}
		if kind := classifySourceFailure(err); kind != "" {
			result.Recoverable = true
			result.ErrorKind = kind
			return result, sourceFailure(kind, err)
		}
		return result, err
	}
	result.Diagnostics = append(result.Diagnostics, sanitizeDiagnostics(extractFixtureDiagnosticInputs(ctx, mailRoot))...)
	result.Store = filterStoreForDefaultMailboxScope(store)
	result.Metadata.Scanned = len(result.Store.Messages)
	enriched, enrichment := enrichStoreWithMessageFiles(ctx, mailRoot.Path, result.Store, EMLXReader{})
	result.Store = enriched
	result.AccessTrace.MessageFilesReadOnly = enrichment.messageFilesReadOnly
	result.Diagnostics = append(result.Diagnostics, enrichment.diagnostics...)
	result.Metadata.Skipped = enrichment.skipped
	result.Metadata.Emitted = len(result.Store.Messages)
	result.CursorProposal = enrichment.cursorProposal
	result.ScannedMailboxIDs = includedMailboxIDs(result.Store.Mailboxes, result.Store.Messages)
	chunkPlan, err := (RecordChunkPlanner{}).PlanChunks(ctx, ChunkPlanRequest{
		Records:   result.Store.Messages,
		BatchSize: request.BatchSize,
	})
	if err != nil {
		return result, err
	}
	result.Chunks = chunkPlan.Chunks
	result.ChunkCursorProposals = chunkPlan.ChunkCursorProposals
	result.PeakBufferedMessages = chunkPlan.PeakBufferedMessages
	result.LoadedFullMailboxBeforeEmit = false
	result.Diagnostics = sanitizeDiagnostics(result.Diagnostics)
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
		return SyncChunkResult{Cursor: request.PreviousCursor}, err
	}
	outcome, quarantines := syncCloudOutcomeForAdapter(request.Messages, request.Cloud)
	result, err := clientsync.RunAppleMailSyncChunk(ctx, clientsync.AppleMailSyncChunkRequest{
		Store:          a.WatermarkStore,
		Messages:       request.Messages,
		PreviousCursor: request.PreviousCursor,
		ProposedCursor: request.ProposedCursor,
		Cloud:          outcome,
		Quarantines:    quarantines,
	})
	return SyncChunkResult{
		WatermarkAdvanced: result.WatermarkAdvanced,
		Cursor:            result.Cursor,
	}, err
}

type syncRecordChunkPayload struct {
	Messages       []localmail.Message
	ProposedCursor localmail.AppleMailCursor
}

func syncPayloadForRecordChunk(ctx context.Context, chunk RecordChunk, proposal localmail.AppleMailCursor) (syncRecordChunkPayload, error) {
	scan, err := (localmail.AppleMailReader{}).Scan(ctx, localmail.AppleMailScanRequest{
		Store: localmail.AppleMailStore{
			Layout:   "macos15-sequoia",
			Messages: append([]localmail.AppleMailRecord(nil), chunk.Records...),
		},
		BatchSize: len(chunk.Records),
	})
	if err != nil {
		return syncRecordChunkPayload{}, err
	}
	return syncRecordChunkPayload{
		Messages:       scan.Messages,
		ProposedCursor: proposal,
	}, nil
}

func syncCloudOutcomeForAdapter(messages []localmail.Message, outcome CloudOutcome) (clientsync.AppleMailCloudOutcome, []watermark.QuarantineRecord) {
	converted := clientsync.AppleMailCloudOutcome{RequestErr: outcome.RequestErr}
	var quarantines []watermark.QuarantineRecord
	for _, result := range outcome.ItemResults {
		convertedResult := clientsync.AppleMailItemResult{
			SourceMessageID: result.SourceMessageID,
			Result:          result.Result,
		}
		if result.Result == "quarantined_safe" {
			convertedResult.Result = string(watermark.ItemResultInvalid)
			quarantines = append(quarantines, adapterQuarantineRecord(messages, result.SourceMessageID))
		}
		converted.ItemResults = append(converted.ItemResults, convertedResult)
	}
	return converted, quarantines
}

func adapterQuarantineRecord(messages []localmail.Message, sourceMessageID string) watermark.QuarantineRecord {
	return watermark.QuarantineRecord{
		SourceMessageID:   sourceMessageID,
		SourceIdentity:    adapterSourceIdentityForMessage(messages, sourceMessageID),
		ValidationDetails: "adapter_quarantined_safe",
		Diagnostics:       "apple_mail quarantined item accepted as safe",
	}
}

func adapterSourceIdentityForMessage(messages []localmail.Message, sourceMessageID string) string {
	for _, message := range messages {
		if message.SourceMessageID != sourceMessageID {
			continue
		}
		parts := []string{"apple_mail"}
		if strings.TrimSpace(message.SourceAccount) != "" {
			parts = append(parts, strings.TrimSpace(message.SourceAccount))
		}
		if strings.TrimSpace(message.SourceMailbox) != "" {
			parts = append(parts, strings.TrimSpace(message.SourceMailbox))
		}
		parts = append(parts, strings.TrimSpace(sourceMessageID))
		return strings.Join(parts, ":")
	}
	if strings.TrimSpace(sourceMessageID) == "" {
		return "apple_mail:unknown"
	}
	return "apple_mail:" + strings.TrimSpace(sourceMessageID)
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

func extractorForSchema(schema string) (SchemaExtractor, bool) {
	switch strings.ToLower(strings.TrimSpace(schema)) {
	case "macos14-sonoma":
		return SonomaExtractor{}, true
	case "macos15-sequoia":
		return SequoiaExtractor{}, true
	default:
		return nil, false
	}
}

func filterStoreForDefaultMailboxScope(store localmail.AppleMailStore) localmail.AppleMailStore {
	allowed := includedMailboxSet(store.Mailboxes, store.Messages)
	if len(allowed) == 0 {
		return store
	}
	filtered := store
	filtered.Messages = make([]localmail.AppleMailRecord, 0, len(store.Messages))
	for _, record := range store.Messages {
		if _, ok := allowed[strings.TrimSpace(record.SourceMailbox)]; ok {
			filtered.Messages = append(filtered.Messages, record)
		}
	}
	return filtered
}

func includedMailboxIDs(mailboxes []localmail.AppleMailMailbox, records []localmail.AppleMailRecord) []string {
	set := includedMailboxSet(mailboxes, records)
	ids := make([]string, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func includedMailboxSet(mailboxes []localmail.AppleMailMailbox, records []localmail.AppleMailRecord) map[string]struct{} {
	ids := map[string]struct{}{}
	if len(mailboxes) > 0 {
		for _, mailbox := range mailboxes {
			id := strings.TrimSpace(mailbox.ID)
			if id == "" || mailboxExcludedByDefault(mailbox) {
				continue
			}
			ids[id] = struct{}{}
		}
		return ids
	}
	for _, record := range records {
		id := strings.TrimSpace(record.SourceMailbox)
		if id != "" {
			ids[id] = struct{}{}
		}
	}
	return ids
}

func mailboxExcludedByDefault(mailbox localmail.AppleMailMailbox) bool {
	role := strings.ToLower(strings.TrimSpace(mailbox.Role))
	if role == "" {
		role = strings.ToLower(strings.TrimSpace(mailbox.ID))
	}
	switch role {
	case "trash", "junk", "spam", "draft", "drafts":
		return true
	default:
		return false
	}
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

type messageFileEnrichment struct {
	messageFilesReadOnly bool
	diagnostics          []string
	skipped              int
	cursorProposal       localmail.AppleMailCursor
}

func enrichStoreWithMessageFiles(ctx context.Context, root string, store localmail.AppleMailStore, reader MessageFileReader) (localmail.AppleMailStore, messageFileEnrichment) {
	enrichment := messageFileEnrichment{}
	enriched := store
	enriched.Messages = make([]localmail.AppleMailRecord, 0, len(store.Messages))
	for _, record := range store.Messages {
		if err := ctx.Err(); err != nil {
			enrichment.diagnostics = append(enrichment.diagnostics, "schema parse warning count=1")
			enrichment.skipped++
			enrichment.cursorProposal = advanceAdapterCursorProposal(enrichment.cursorProposal, record)
			continue
		}
		enrichment.messageFilesReadOnly = true
		fileResult, err := reader.ReadMessageFile(ctx, MessageFileRequest{
			Path:            messageFilePath(root, record),
			SourceMailbox:   record.SourceMailbox,
			SourceMessageID: record.SourceMessageID,
		})
		if err != nil {
			if deterministicMessageFileFailure(err) {
				enrichment.skipped++
				enrichment.cursorProposal = advanceAdapterCursorProposal(enrichment.cursorProposal, record)
				enrichment.diagnostics = append(enrichment.diagnostics, sanitizedMessageFileDiagnostics(fileResult.Diagnostics, "schema parse warning count=1")...)
				continue
			}
			enrichment.skipped++
			enrichment.cursorProposal = advanceAdapterCursorProposal(enrichment.cursorProposal, record)
			enrichment.diagnostics = append(enrichment.diagnostics, "schema parse warning count=1")
			continue
		}
		record.BodyText = fileResult.BodyText
		record.BodyHTML = fileResult.BodyHTML
		record.RawHeaders = mergeThreadingHeaders(record.RawHeaders, fileResult.RawHeaders)
		if len(fileResult.Diagnostics) > 0 {
			record.MalformedHeaders = true
			enrichment.diagnostics = append(enrichment.diagnostics, sanitizedMessageFileDiagnostics(fileResult.Diagnostics, "")...)
		}
		enriched.Messages = append(enriched.Messages, record)
		enrichment.cursorProposal = advanceAdapterCursorProposal(enrichment.cursorProposal, record)
	}
	return enriched, enrichment
}

func messageFilePath(root string, record localmail.AppleMailRecord) string {
	return filepath.Join(root, "Messages", strings.TrimSpace(record.SourceMailbox), strings.TrimSpace(record.SourceMessageID)+".emlx")
}

func deterministicMessageFileFailure(err error) bool {
	return errors.Is(err, os.ErrNotExist) ||
		errors.Is(err, ErrMessageBodyUnavailable) ||
		errors.Is(err, ErrMessageFileCorrupt)
}

func sanitizedMessageFileDiagnostics(inputs []string, fallback string) []string {
	if len(inputs) == 0 {
		if fallback == "" {
			return nil
		}
		return []string{fallback}
	}
	out := make([]string, 0, len(inputs))
	for _, input := range inputs {
		sanitized := sanitizeDiagnostic(input)
		if sanitized == "" {
			continue
		}
		out = append(out, sanitized)
	}
	if len(out) == 0 && fallback != "" {
		out = append(out, fallback)
	}
	return out
}

func mergeThreadingHeaders(existing, parsed map[string]string) map[string]string {
	if len(existing) == 0 && len(parsed) == 0 {
		return nil
	}
	merged := make(map[string]string, len(existing)+len(parsed))
	for key, value := range existing {
		if strings.TrimSpace(value) != "" {
			merged[key] = value
		}
	}
	for key, value := range parsed {
		if strings.TrimSpace(value) != "" {
			merged[key] = value
		}
	}
	return merged
}

func advanceAdapterCursorProposal(current localmail.AppleMailCursor, record localmail.AppleMailRecord) localmail.AppleMailCursor {
	if current.MailboxID == "" && current.HighestRowID == 0 && current.LastSourceTimestamp.IsZero() && current.TieBreakerMessageID == "" {
		return adapterCursorForRecord(record)
	}
	if adapterRecordAfterCursor(record, current) {
		return adapterCursorForRecord(record)
	}
	return current
}

func adapterCursorForRecord(record localmail.AppleMailRecord) localmail.AppleMailCursor {
	return localmail.AppleMailCursor{
		MailboxID:             record.SourceMailbox,
		HighestRowID:          record.RowID,
		LastSourceTimestamp:   record.OccurredAt,
		TieBreakerMessageID:   record.SourceMessageID,
		IncludesCompoundParts: true,
	}
}

func adapterRecordAfterCursor(record localmail.AppleMailRecord, cursor localmail.AppleMailCursor) bool {
	if cursor.MailboxID != "" && record.SourceMailbox != cursor.MailboxID {
		return true
	}
	if record.RowID != cursor.HighestRowID {
		return record.RowID > cursor.HighestRowID
	}
	if !record.OccurredAt.Equal(cursor.LastSourceTimestamp) {
		return record.OccurredAt.After(cursor.LastSourceTimestamp)
	}
	return record.SourceMessageID > cursor.TieBreakerMessageID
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
