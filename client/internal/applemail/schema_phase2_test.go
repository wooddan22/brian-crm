package applemail

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"salesdeal/client/internal/localmail"
)

func TestSchemaExtractorsReadSyntheticSonomaAndSequoiaLayouts(t *testing.T) {
	for _, tt := range []struct {
		name      string
		layout    string
		extractor SchemaExtractor
	}{
		{name: "sonoma", layout: "macos14-sonoma", extractor: SonomaExtractor{}},
		{name: "sequoia", layout: "macos15-sequoia", extractor: SequoiaExtractor{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			occurredAt := time.Date(2026, 6, 20, 15, 30, 0, 0, time.UTC)
			root := newExtractionSQLiteRoot(t, tt.layout, extractionFixture{
				Mailboxes: []localmail.AppleMailMailbox{{ID: "inbox", Role: "inbox"}},
				Messages: []extractionMessage{{
					RowID:           101,
					SourceAccount:   "work@example.test",
					SourceMailbox:   "inbox",
					SourceMessageID: "apple-local-101",
					SourceThreadID:  "thread-101",
					OccurredAt:      occurredAt,
					Subject:         "Metadata extraction",
					From:            localmail.Address{Email: "customer@example.test", DisplayName: "Customer"},
					To:              []localmail.Address{{Email: "work@example.test"}},
					RawHeaders:      map[string]string{"Message-ID": "<rfc-101@example.test>"},
				}},
			})

			store, err := tt.extractor.ExtractStore(context.Background(), ExtractRequest{
				Root:       MailRoot{Path: root},
				SchemaName: tt.layout,
			})
			if err != nil {
				t.Fatalf("ExtractStore() error = %v", err)
			}
			if store.Layout != tt.layout {
				t.Fatalf("Layout = %q, want %q", store.Layout, tt.layout)
			}
			if !reflect.DeepEqual(store.Mailboxes, []localmail.AppleMailMailbox{{ID: "inbox", Role: "inbox"}}) {
				t.Fatalf("Mailboxes = %#v", store.Mailboxes)
			}
			record := onlyExtractionRecord(t, store)
			if record.RowID != 101 || record.SourceAccount != "work@example.test" || record.SourceMailbox != "inbox" || record.SourceMessageID != "apple-local-101" {
				t.Fatalf("record identity = %#v", record)
			}
			if record.SourceThreadID != "thread-101" || record.Subject != "Metadata extraction" || !record.OccurredAt.Equal(occurredAt) {
				t.Fatalf("record metadata = %#v", record)
			}
			if record.From.Email != "customer@example.test" || len(record.To) != 1 || record.To[0].Email != "work@example.test" {
				t.Fatalf("participants = %#v", record)
			}
			if record.RawHeaders["Message-ID"] != "<rfc-101@example.test>" {
				t.Fatalf("RawHeaders = %#v", record.RawHeaders)
			}
		})
	}
}

func TestExtractorSourceAccountFallbackIsStableAndOpaque(t *testing.T) {
	root := newExtractionSQLiteRoot(t, "macos14-sonoma", extractionFixture{
		Mailboxes: []localmail.AppleMailMailbox{{ID: "inbox", Role: "inbox"}},
		Messages: []extractionMessage{{
			RowID:              201,
			AccountMetadataKey: "mail-account-row-77",
			SourceMailbox:      "inbox",
			SourceMessageID:    "local-201",
			OccurredAt:         time.Date(2026, 6, 20, 12, 0, 0, 0, time.UTC),
			Subject:            "Fallback",
		}},
	})

	first, err := SonomaExtractor{}.ExtractStore(context.Background(), ExtractRequest{Root: MailRoot{Path: root}, SchemaName: "macos14-sonoma"})
	if err != nil {
		t.Fatalf("first ExtractStore() error = %v", err)
	}
	second, err := SonomaExtractor{}.ExtractStore(context.Background(), ExtractRequest{Root: MailRoot{Path: root}, SchemaName: "macos14-sonoma"})
	if err != nil {
		t.Fatalf("second ExtractStore() error = %v", err)
	}
	firstAccount := onlyExtractionRecord(t, first).SourceAccount
	secondAccount := onlyExtractionRecord(t, second).SourceAccount
	if firstAccount == "" || firstAccount != secondAccount || strings.Contains(firstAccount, "@") {
		t.Fatalf("fallback accounts first=%q second=%q, want stable opaque metadata key", firstAccount, secondAccount)
	}
}

func TestExtractorUsesAppleLocalIDInsteadOfRFCMessageID(t *testing.T) {
	root := newExtractionSQLiteRoot(t, "macos15-sequoia", extractionFixture{
		Mailboxes: []localmail.AppleMailMailbox{{ID: "inbox", Role: "inbox"}},
		Messages: []extractionMessage{{
			RowID:           301,
			SourceAccount:   "work@example.test",
			SourceMailbox:   "inbox",
			SourceMessageID: "apple-local-301",
			OccurredAt:      time.Date(2026, 6, 20, 12, 0, 0, 0, time.UTC),
			Subject:         "Local ID",
			RawHeaders:      map[string]string{"Message-ID": "<rfc-301@example.test>"},
		}},
	})

	store, err := SequoiaExtractor{}.ExtractStore(context.Background(), ExtractRequest{Root: MailRoot{Path: root}, SchemaName: "macos15-sequoia"})
	if err != nil {
		t.Fatalf("ExtractStore() error = %v", err)
	}
	record := onlyExtractionRecord(t, store)
	if record.SourceMessageID != "apple-local-301" {
		t.Fatalf("SourceMessageID = %q, want Apple Mail local identifier", record.SourceMessageID)
	}
	if record.SourceMessageID == record.RawHeaders["Message-ID"] {
		t.Fatalf("record = %#v, SourceMessageID should not use RFC Message-ID", record)
	}
}

func TestExtractorPreservesEveryMailboxAppearanceBeforeReaderDedupe(t *testing.T) {
	root := newExtractionSQLiteRoot(t, "macos15-sequoia", extractionFixture{
		Mailboxes: []localmail.AppleMailMailbox{{ID: "inbox", Role: "inbox"}, {ID: "archive", Role: "archive"}},
		Messages: []extractionMessage{
			{RowID: 401, SourceAccount: "work@example.test", SourceMailbox: "inbox", SourceMessageID: "same-local-401", OccurredAt: time.Date(2026, 6, 20, 12, 0, 0, 0, time.UTC)},
			{RowID: 402, SourceAccount: "work@example.test", SourceMailbox: "archive", SourceMessageID: "same-local-401", OccurredAt: time.Date(2026, 6, 20, 12, 1, 0, 0, time.UTC)},
		},
	})

	store, err := SequoiaExtractor{}.ExtractStore(context.Background(), ExtractRequest{Root: MailRoot{Path: root}, SchemaName: "macos15-sequoia"})
	if err != nil {
		t.Fatalf("ExtractStore() error = %v", err)
	}
	if len(store.Messages) != 2 {
		t.Fatalf("Messages = %#v, want both mailbox appearances", store.Messages)
	}
	got := []string{store.Messages[0].SourceMailbox, store.Messages[1].SourceMailbox}
	sort.Strings(got)
	if !reflect.DeepEqual(got, []string{"archive", "inbox"}) {
		t.Fatalf("mailboxes = %#v", got)
	}
}

func TestScanAppliesDefaultMailboxScopeFiltering(t *testing.T) {
	root := newExtractionSQLiteRoot(t, "macos14-sonoma", extractionFixture{
		Mailboxes: []localmail.AppleMailMailbox{
			{ID: "inbox", Role: "inbox"},
			{ID: "sent", Role: "sent"},
			{ID: "archive", Role: "archive"},
			{ID: "custom", Role: "custom"},
			{ID: "trash", Role: "trash"},
			{ID: "junk", Role: "junk"},
			{ID: "spam", Role: "spam"},
			{ID: "drafts", Role: "drafts"},
		},
		Messages: []extractionMessage{
			{RowID: 501, SourceAccount: "work@example.test", SourceMailbox: "inbox", SourceMessageID: "inbox-501"},
			{RowID: 502, SourceAccount: "work@example.test", SourceMailbox: "trash", SourceMessageID: "trash-502"},
			{RowID: 503, SourceAccount: "work@example.test", SourceMailbox: "drafts", SourceMessageID: "drafts-503"},
		},
	})

	result, err := NewAdapter(nil).Scan(context.Background(), ScanRequest{Root: root, BatchSize: 100})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	if !reflect.DeepEqual(result.ScannedMailboxIDs, []string{"archive", "custom", "inbox", "sent"}) {
		t.Fatalf("ScannedMailboxIDs = %#v", result.ScannedMailboxIDs)
	}
	gotIDs := []string{}
	for _, record := range result.Store.Messages {
		gotIDs = append(gotIDs, record.SourceMessageID)
	}
	if !reflect.DeepEqual(gotIDs, []string{"inbox-501"}) {
		t.Fatalf("Store.Messages IDs = %#v, want excluded roles removed", gotIDs)
	}
}

func TestUnsupportedScanReturnsNoRecordsAndDoesNotAdvance(t *testing.T) {
	root := newExtractionSQLiteRoot(t, "macos15-sequoia", extractionFixture{
		MissingCapabilities: []string{"messages.ROWID"},
		Mailboxes:           []localmail.AppleMailMailbox{{ID: "inbox", Role: "inbox"}},
		Messages:            []extractionMessage{{RowID: 601, SourceMailbox: "inbox", SourceMessageID: "local-601"}},
	})

	result, err := NewAdapter(nil).Scan(context.Background(), ScanRequest{Root: root, BatchSize: 100})
	if !isExtractionSourceFailure(err, localmail.AppleMailStatusUnsupportedStore) {
		t.Fatalf("Scan() err = %v, want unsupported source failure", err)
	}
	if !result.Recoverable || result.ErrorKind != localmail.AppleMailStatusUnsupportedStore {
		t.Fatalf("result = %#v, want recoverable unsupported", result)
	}
	if len(result.Store.Messages) != 0 || result.WatermarkAdvanced {
		t.Fatalf("result = %#v, want no records and no watermark advancement", result)
	}
}

func TestSystemicScanFailuresDoNotAdvance(t *testing.T) {
	for _, tt := range []struct {
		name string
		kind string
	}{
		{name: "permission", kind: localmail.AppleMailStatusPermissionDenied},
		{name: "locked", kind: localmail.AppleMailStatusLockedOrBusy},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root := newExtractionSQLiteRoot(t, "macos15-sequoia", extractionFixture{SourceFailureKind: tt.kind})
			result, err := NewAdapter(nil).Scan(context.Background(), ScanRequest{Root: root, BatchSize: 100})
			if !isExtractionSourceFailure(err, tt.kind) {
				t.Fatalf("Scan() err = %v, want %s source failure", err, tt.kind)
			}
			if !result.Recoverable || result.ErrorKind != tt.kind || result.WatermarkAdvanced {
				t.Fatalf("result = %#v, want recoverable no-advance %s", result, tt.kind)
			}
		})
	}

	missingRoot := filepath.Join(t.TempDir(), "missing")
	result, err := NewAdapter(nil).Scan(context.Background(), ScanRequest{Root: missingRoot, BatchSize: 100})
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Scan() err = %v, want not-exist systemic failure", err)
	}
	if result.WatermarkAdvanced {
		t.Fatalf("WatermarkAdvanced = true, want false")
	}
}

type extractionFixture struct {
	Mailboxes           []localmail.AppleMailMailbox
	Messages            []extractionMessage
	MissingCapabilities []string
	SourceFailureKind   string
	DiagnosticInputs    []string
}

type extractionMessage struct {
	RowID              int64
	SourceAccount      string
	AccountMetadataKey string
	SourceMailbox      string
	SourceMessageID    string
	SourceThreadID     string
	OccurredAt         time.Time
	Subject            string
	From               localmail.Address
	To                 []localmail.Address
	CC                 []localmail.Address
	BCC                []localmail.Address
	RawHeaders         map[string]string
}

func newExtractionSQLiteRoot(t *testing.T, layout string, fixture extractionFixture) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "V10"), 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	db, err := sql.Open("sqlite3", filepath.Join(root, "Envelope Index.sqlite"))
	if err != nil {
		t.Fatalf("sql.Open() error = %v", err)
	}
	defer db.Close()
	createExtractionSchema(t, db)
	mustExecArgs(t, db, `INSERT INTO apple_mail_fixture_layout (layout) VALUES (?)`, layout)
	for _, missing := range fixture.MissingCapabilities {
		mustExecArgs(t, db, `INSERT INTO apple_mail_missing_capabilities (capability) VALUES (?)`, missing)
	}
	if fixture.SourceFailureKind != "" {
		mustExecArgs(t, db, `INSERT INTO apple_mail_source_failures (kind) VALUES (?)`, fixture.SourceFailureKind)
	}
	for _, diagnostic := range fixture.DiagnosticInputs {
		mustExecArgs(t, db, `INSERT INTO apple_mail_diagnostic_inputs (diagnostic) VALUES (?)`, diagnostic)
	}
	for idx, mailbox := range fixture.Mailboxes {
		mustExecArgs(t, db, `INSERT INTO mailboxes (ROWID, mailbox_id, url, role) VALUES (?, ?, ?, ?)`, idx+1, mailbox.ID, "x-apple-mail://"+mailbox.ID, mailbox.Role)
	}
	for _, message := range fixture.Messages {
		subjectID := message.RowID
		mustExecArgs(t, db, `INSERT INTO subjects (ROWID, subject) VALUES (?, ?)`, subjectID, message.Subject)
		mustExecArgs(t, db, `INSERT INTO messages (
			ROWID, source_account, account_metadata_key, mailbox_id, source_message_id,
			source_thread_id, date_sent, subject_id, sender_email, sender_name,
			to_addresses_json, cc_addresses_json, bcc_addresses_json, raw_headers_json
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			message.RowID,
			message.SourceAccount,
			message.AccountMetadataKey,
			message.SourceMailbox,
			message.SourceMessageID,
			message.SourceThreadID,
			message.OccurredAt.UTC().Format(time.RFC3339Nano),
			subjectID,
			message.From.Email,
			message.From.DisplayName,
			mustJSON(t, message.To),
			mustJSON(t, message.CC),
			mustJSON(t, message.BCC),
			mustJSON(t, message.RawHeaders),
		)
		messageID := sourceMessageIDForRecord(message.SourceMessageID, message.RowID)
		messagePath := filepath.Join(root, "Messages", message.SourceMailbox, messageID+".emlx")
		if err := os.MkdirAll(filepath.Dir(messagePath), 0o755); err != nil {
			t.Fatalf("MkdirAll(%q) error = %v", filepath.Dir(messagePath), err)
		}
		if err := os.WriteFile(messagePath, []byte("Body for "+messageID), 0o644); err != nil {
			t.Fatalf("WriteFile(%q) error = %v", messagePath, err)
		}
	}
	return root
}

func createExtractionSchema(t *testing.T, db *sql.DB) {
	t.Helper()
	for _, statement := range []string{
		`CREATE TABLE apple_mail_fixture_layout (layout TEXT NOT NULL)`,
		`CREATE TABLE apple_mail_missing_capabilities (capability TEXT NOT NULL)`,
		`CREATE TABLE apple_mail_source_failures (kind TEXT NOT NULL)`,
		`CREATE TABLE apple_mail_diagnostic_inputs (diagnostic TEXT NOT NULL)`,
		`CREATE TABLE mailboxes (ROWID INTEGER PRIMARY KEY, mailbox_id TEXT NOT NULL, url TEXT NOT NULL, role TEXT)`,
		`CREATE TABLE subjects (ROWID INTEGER PRIMARY KEY, subject TEXT)`,
		`CREATE TABLE messages (
			ROWID INTEGER PRIMARY KEY,
			source_account TEXT,
			account_metadata_key TEXT,
			mailbox_id TEXT NOT NULL,
			source_message_id TEXT,
			source_thread_id TEXT,
			date_sent TEXT,
			subject_id INTEGER,
			sender_email TEXT,
			sender_name TEXT,
			to_addresses_json TEXT,
			cc_addresses_json TEXT,
			bcc_addresses_json TEXT,
			raw_headers_json TEXT
		)`,
	} {
		mustExec(t, db, statement)
	}
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	return string(encoded)
}

func mustExecArgs(t *testing.T, db *sql.DB, statement string, args ...any) {
	t.Helper()
	if _, err := db.Exec(statement, args...); err != nil {
		t.Fatalf("Exec(%q) error = %v", statement, err)
	}
}

func onlyExtractionRecord(t *testing.T, store localmail.AppleMailStore) localmail.AppleMailRecord {
	t.Helper()
	if len(store.Messages) != 1 {
		t.Fatalf("record count = %d, want 1: %#v", len(store.Messages), store.Messages)
	}
	return store.Messages[0]
}

func isExtractionSourceFailure(err error, want string) bool {
	var sourceErr localmail.AppleMailSourceError
	return errors.As(err, &sourceErr) && sourceErr.Kind == want
}
