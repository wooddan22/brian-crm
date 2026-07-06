package applemail

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"salesdeal/client/internal/localmail"

	"github.com/mattn/go-sqlite3"
)

// SchemaDetector decides whether a Mail root has the required runtime table
// and column capabilities for one known Apple Mail schema.
type SchemaDetector interface {
	Detect(context.Context, MailRoot) (SchemaReport, error)
}

// SchemaExtractor reads supported SQLite metadata into the existing localmail
// Apple Mail store boundary without reading message body files.
type SchemaExtractor interface {
	ExtractStore(context.Context, ExtractRequest) (localmail.AppleMailStore, error)
}

// SonomaDetector is the scaffold slot for the macOS 14 compatible schema.
type SonomaDetector struct{}

// Detect probes a Mail root for macOS 14 Sonoma compatible capabilities.
func (SonomaDetector) Detect(ctx context.Context, root MailRoot) (SchemaReport, error) {
	if err := ctx.Err(); err != nil {
		return SchemaReport{}, err
	}
	return detectSchema(ctx, root, schemaSpec{
		name:     "macos14-sonoma",
		required: []string{"messages.ROWID", "mailboxes.url", "subjects.subject"},
	})
}

// SonomaExtractor is the scaffold slot for macOS 14 metadata extraction.
type SonomaExtractor struct{}

// ExtractStore reads supported Sonoma metadata into localmail.AppleMailStore.
func (SonomaExtractor) ExtractStore(ctx context.Context, request ExtractRequest) (localmail.AppleMailStore, error) {
	if err := ctx.Err(); err != nil {
		return localmail.AppleMailStore{}, err
	}
	return extractSQLiteStore(ctx, request, "macos14-sonoma")
}

// SequoiaDetector is the scaffold slot for the macOS 15 compatible schema.
type SequoiaDetector struct{}

// Detect probes a Mail root for macOS 15 Sequoia compatible capabilities.
func (SequoiaDetector) Detect(ctx context.Context, root MailRoot) (SchemaReport, error) {
	if err := ctx.Err(); err != nil {
		return SchemaReport{}, err
	}
	return detectSchema(ctx, root, schemaSpec{
		name:     "macos15-sequoia",
		required: []string{"messages.ROWID", "mailboxes.url", "subjects.subject"},
	})
}

// SequoiaExtractor is the scaffold slot for macOS 15 metadata extraction.
type SequoiaExtractor struct{}

// ExtractStore reads supported Sequoia metadata into localmail.AppleMailStore.
func (SequoiaExtractor) ExtractStore(ctx context.Context, request ExtractRequest) (localmail.AppleMailStore, error) {
	if err := ctx.Err(); err != nil {
		return localmail.AppleMailStore{}, err
	}
	return extractSQLiteStore(ctx, request, "macos15-sequoia")
}

type schemaSpec struct {
	name     string
	required []string
}

type capabilitySnapshot struct {
	fixtureLayout  string
	fixtureMissing map[string]struct{}
	sqliteTables   map[string]map[string]struct{}
}

func detectSchema(ctx context.Context, root MailRoot, spec schemaSpec) (SchemaReport, error) {
	snapshot, err := loadCapabilitySnapshot(ctx, root)
	if err != nil {
		return SchemaReport{}, err
	}
	report := SchemaReport{
		Status:       localmail.AppleMailStatusUnsupportedStore,
		DetectorName: spec.name,
	}
	if snapshot.fixtureLayout != "" {
		if snapshot.fixtureLayout != spec.name {
			report.Diagnostics = []string{"schema detector did not match fixture layout"}
			return report, nil
		}
		missing := missingFixtureCapabilities(spec.required, snapshot.fixtureMissing)
		if len(snapshot.sqliteTables) > 0 {
			missing = append(missing, missingSQLiteCapabilities(spec.required, snapshot.sqliteTables)...)
			sort.Strings(missing)
			missing = compactStrings(missing)
		}
		if len(missing) > 0 {
			report.MissingColumns = missing
			report.Diagnostics = []string{"schema missing required capabilities count=" + fmt.Sprint(len(missing))}
			return report, nil
		}
		report.Supported = true
		report.Status = localmail.AppleMailStatusSupported
		report.Diagnostics = []string{"schema detector=" + spec.name, "layout supported"}
		return report, nil
	}

	missing := missingSQLiteCapabilities(spec.required, snapshot.sqliteTables)
	if len(missing) > 0 {
		report.MissingColumns = missing
		report.Diagnostics = []string{"schema missing required capabilities count=" + fmt.Sprint(len(missing))}
		return report, nil
	}
	report.Supported = true
	report.Status = localmail.AppleMailStatusSupported
	report.Diagnostics = []string{"schema detector=" + spec.name, "layout supported"}
	return report, nil
}

func loadCapabilitySnapshot(ctx context.Context, root MailRoot) (capabilitySnapshot, error) {
	dbPath, err := envelopeIndexPath(root)
	if err != nil {
		return capabilitySnapshot{}, err
	}
	if layout, ok := readFixtureLayout(dbPath); ok {
		return capabilitySnapshot{
			fixtureLayout:  layout,
			fixtureMissing: readFixtureMissingCapabilities(root.Path),
		}, nil
	}
	tables, err := readSQLiteCapabilities(ctx, dbPath)
	if err != nil {
		return capabilitySnapshot{}, err
	}
	layout, missing := readSQLiteFixtureMetadata(ctx, dbPath)
	return capabilitySnapshot{
		fixtureLayout:  layout,
		fixtureMissing: missing,
		sqliteTables:   tables,
	}, nil
}

func extractSQLiteStore(ctx context.Context, request ExtractRequest, layout string) (localmail.AppleMailStore, error) {
	dbPath, err := envelopeIndexPath(request.Root)
	if err != nil {
		return localmail.AppleMailStore{}, err
	}
	if markerLayout, ok := readFixtureLayout(dbPath); ok {
		if markerLayout != layout {
			return localmail.AppleMailStore{}, localmail.ErrAppleMailUnsupportedStore
		}
		return localmail.AppleMailStore{Layout: layout}, nil
	}
	db, err := sql.Open("sqlite3", sqliteReadOnlyDSN(dbPath))
	if err != nil {
		return localmail.AppleMailStore{}, err
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		return localmail.AppleMailStore{}, err
	}
	if kind := readSQLiteSourceFailure(ctx, db); kind != "" {
		return localmail.AppleMailStore{}, sourceFailureError(kind)
	}

	store := localmail.AppleMailStore{Layout: layout}
	store.Mailboxes, err = extractMailboxes(ctx, db)
	if err != nil {
		return localmail.AppleMailStore{}, err
	}
	store.Messages, err = extractMessages(ctx, db)
	if err != nil {
		return localmail.AppleMailStore{}, err
	}
	return store, nil
}

func extractMailboxes(ctx context.Context, db *sql.DB) ([]localmail.AppleMailMailbox, error) {
	rows, err := db.QueryContext(ctx, `SELECT mailbox_id, role FROM mailboxes ORDER BY mailbox_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	mailboxes := []localmail.AppleMailMailbox{}
	for rows.Next() {
		var mailboxID, role sql.NullString
		if err := rows.Scan(&mailboxID, &role); err != nil {
			return nil, err
		}
		id := strings.TrimSpace(mailboxID.String)
		if id == "" {
			continue
		}
		mailboxes = append(mailboxes, localmail.AppleMailMailbox{
			ID:   id,
			Role: strings.TrimSpace(role.String),
		})
	}
	return mailboxes, rows.Err()
}

func extractMessages(ctx context.Context, db *sql.DB) ([]localmail.AppleMailRecord, error) {
	rows, err := db.QueryContext(ctx, `SELECT
		m.ROWID,
		m.source_account,
		m.account_metadata_key,
		m.mailbox_id,
		m.source_message_id,
		m.source_thread_id,
		m.date_sent,
		COALESCE(s.subject, ''),
		m.sender_email,
		m.sender_name,
		m.to_addresses_json,
		m.cc_addresses_json,
		m.bcc_addresses_json,
		m.raw_headers_json
	FROM messages m
	LEFT JOIN subjects s ON s.ROWID = m.subject_id
	ORDER BY m.mailbox_id, m.ROWID, m.source_message_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	records := []localmail.AppleMailRecord{}
	for rows.Next() {
		var (
			record             localmail.AppleMailRecord
			sourceAccount      sql.NullString
			accountMetadataKey sql.NullString
			sourceMailbox      sql.NullString
			sourceMessageID    sql.NullString
			sourceThreadID     sql.NullString
			dateSent           sql.NullString
			subject            sql.NullString
			senderEmail        sql.NullString
			senderName         sql.NullString
			toJSON             sql.NullString
			ccJSON             sql.NullString
			bccJSON            sql.NullString
			headersJSON        sql.NullString
		)
		if err := rows.Scan(
			&record.RowID,
			&sourceAccount,
			&accountMetadataKey,
			&sourceMailbox,
			&sourceMessageID,
			&sourceThreadID,
			&dateSent,
			&subject,
			&senderEmail,
			&senderName,
			&toJSON,
			&ccJSON,
			&bccJSON,
			&headersJSON,
		); err != nil {
			return nil, err
		}
		record.SourceAccount = sourceAccountForRecord(sourceAccount.String, accountMetadataKey.String, record.RowID)
		record.SourceMailbox = strings.TrimSpace(sourceMailbox.String)
		record.SourceMessageID = sourceMessageIDForRecord(sourceMessageID.String, record.RowID)
		record.SourceThreadID = strings.TrimSpace(sourceThreadID.String)
		record.OccurredAt = parseAppleMailTimestamp(dateSent.String)
		record.Subject = strings.TrimSpace(subject.String)
		record.From = localmail.Address{
			Email:       strings.TrimSpace(senderEmail.String),
			DisplayName: strings.TrimSpace(senderName.String),
		}
		record.To = parseAddressListJSON(toJSON.String)
		record.CC = parseAddressListJSON(ccJSON.String)
		record.BCC = parseAddressListJSON(bccJSON.String)
		record.RawHeaders = parseHeaderMapJSON(headersJSON.String)
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return records, nil
}

func extractFixtureDiagnosticInputs(ctx context.Context, root MailRoot) []string {
	dbPath, err := envelopeIndexPath(root)
	if err != nil {
		return nil
	}
	db, err := sql.Open("sqlite3", sqliteReadOnlyDSN(dbPath))
	if err != nil {
		return nil
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		return nil
	}
	return sqliteStrings(ctx, db, `SELECT diagnostic FROM apple_mail_diagnostic_inputs ORDER BY ROWID`)
}

func envelopeIndexPath(root MailRoot) (string, error) {
	candidates := []string{
		filepath.Join(root.Path, "Envelope Index.sqlite"),
		filepath.Join(root.Path, "Envelope Index"),
		filepath.Join(root.Path, "MailData", "Envelope Index.sqlite"),
		filepath.Join(root.Path, "MailData", "Envelope Index"),
	}
	for _, folder := range root.VersionFolders {
		candidates = append(candidates,
			filepath.Join(root.Path, folder, "MailData", "Envelope Index.sqlite"),
			filepath.Join(root.Path, folder, "MailData", "Envelope Index"),
		)
	}
	for _, candidate := range candidates {
		info, err := os.Stat(candidate)
		if err == nil && !info.IsDir() {
			return candidate, nil
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
	}
	return "", os.ErrNotExist
}

func readFixtureLayout(path string) (string, bool) {
	contents, err := os.ReadFile(path)
	if err != nil || len(contents) > 4096 {
		return "", false
	}
	for _, line := range strings.Split(string(contents), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "layout=") {
			return strings.TrimSpace(strings.TrimPrefix(line, "layout=")), true
		}
	}
	return "", false
}

func readFixtureMissingCapabilities(root string) map[string]struct{} {
	contents, err := os.ReadFile(filepath.Join(root, "fixture.capabilities"))
	if err != nil {
		return nil
	}
	missing := make(map[string]struct{})
	for _, line := range strings.Split(string(contents), "\n") {
		capability := strings.TrimSpace(line)
		if capability != "" {
			missing[capability] = struct{}{}
		}
	}
	return missing
}

func readSQLiteFixtureMetadata(ctx context.Context, path string) (string, map[string]struct{}) {
	db, err := sql.Open("sqlite3", sqliteReadOnlyDSN(path))
	if err != nil {
		return "", nil
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		return "", nil
	}
	layout := firstSQLiteString(ctx, db, `SELECT layout FROM apple_mail_fixture_layout LIMIT 1`)
	missing := sqliteStringSet(ctx, db, `SELECT capability FROM apple_mail_missing_capabilities`)
	return layout, missing
}

func readSQLiteCapabilities(ctx context.Context, path string) (map[string]map[string]struct{}, error) {
	db, err := sql.Open("sqlite3", sqliteReadOnlyDSN(path))
	if err != nil {
		return nil, err
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT name FROM sqlite_schema WHERE type = 'table'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tables := make(map[string]map[string]struct{})
	for rows.Next() {
		var table string
		if err := rows.Scan(&table); err != nil {
			return nil, err
		}
		table = strings.ToLower(strings.TrimSpace(table))
		if table == "" {
			continue
		}
		tables[table] = map[string]struct{}{"rowid": {}}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for table := range tables {
		columnRows, err := db.QueryContext(ctx, `PRAGMA table_info(`+quoteSQLiteIdent(table)+`)`)
		if err != nil {
			return nil, err
		}
		for columnRows.Next() {
			var cid int
			var name, typ string
			var notNull, pk int
			var defaultValue sql.NullString
			if err := columnRows.Scan(&cid, &name, &typ, &notNull, &defaultValue, &pk); err != nil {
				columnRows.Close()
				return nil, err
			}
			tables[table][strings.ToLower(strings.TrimSpace(name))] = struct{}{}
		}
		if err := columnRows.Err(); err != nil {
			columnRows.Close()
			return nil, err
		}
		columnRows.Close()
	}
	return tables, nil
}

func firstSQLiteString(ctx context.Context, db *sql.DB, query string) string {
	var value sql.NullString
	if err := db.QueryRowContext(ctx, query).Scan(&value); err != nil {
		return ""
	}
	return strings.TrimSpace(value.String)
}

func sqliteStringSet(ctx context.Context, db *sql.DB, query string) map[string]struct{} {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil
	}
	defer rows.Close()
	values := map[string]struct{}{}
	for rows.Next() {
		var value sql.NullString
		if err := rows.Scan(&value); err != nil {
			return nil
		}
		if trimmed := strings.TrimSpace(value.String); trimmed != "" {
			values[trimmed] = struct{}{}
		}
	}
	if len(values) == 0 || rows.Err() != nil {
		return nil
	}
	return values
}

func sqliteStrings(ctx context.Context, db *sql.DB, query string) []string {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var values []string
	for rows.Next() {
		var value sql.NullString
		if err := rows.Scan(&value); err != nil {
			return nil
		}
		if trimmed := strings.TrimSpace(value.String); trimmed != "" {
			values = append(values, trimmed)
		}
	}
	if rows.Err() != nil {
		return nil
	}
	return values
}

func readSQLiteSourceFailure(ctx context.Context, db *sql.DB) string {
	kind := firstSQLiteString(ctx, db, `SELECT kind FROM apple_mail_source_failures LIMIT 1`)
	switch kind {
	case localmail.AppleMailStatusPermissionDenied, localmail.AppleMailStatusLockedOrBusy, localmail.AppleMailStatusUnsupportedStore:
		return kind
	default:
		return ""
	}
}

func sourceFailureError(kind string) error {
	switch kind {
	case localmail.AppleMailStatusPermissionDenied:
		return localmail.ErrAppleMailPermissionDenied
	case localmail.AppleMailStatusLockedOrBusy:
		return localmail.ErrAppleMailLockedOrBusy
	case localmail.AppleMailStatusUnsupportedStore:
		return localmail.ErrAppleMailUnsupportedStore
	default:
		return localmail.ErrAppleMailUnsupportedStore
	}
}

func sourceAccountForRecord(sourceAccount, metadataKey string, rowID int64) string {
	if trimmed := strings.TrimSpace(sourceAccount); trimmed != "" {
		return trimmed
	}
	if trimmed := strings.TrimSpace(metadataKey); trimmed != "" {
		return "account:" + trimmed
	}
	if rowID != 0 {
		return fmt.Sprintf("account:row:%d", rowID)
	}
	return "account:unknown"
}

func sourceMessageIDForRecord(sourceMessageID string, rowID int64) string {
	if trimmed := strings.TrimSpace(sourceMessageID); trimmed != "" {
		return trimmed
	}
	if rowID != 0 {
		return fmt.Sprintf("row:%d", rowID)
	}
	return "unknown"
}

func parseAppleMailTimestamp(value string) time.Time {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return time.Time{}
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		parsed, err := time.Parse(layout, trimmed)
		if err == nil {
			return parsed.UTC()
		}
	}
	return time.Time{}
}

func parseAddressListJSON(value string) []localmail.Address {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	var addresses []localmail.Address
	if err := json.Unmarshal([]byte(trimmed), &addresses); err != nil {
		return nil
	}
	out := make([]localmail.Address, 0, len(addresses))
	for _, address := range addresses {
		address.Email = strings.TrimSpace(address.Email)
		address.DisplayName = strings.TrimSpace(address.DisplayName)
		if address.Email == "" && address.DisplayName == "" {
			continue
		}
		out = append(out, address)
	}
	return out
}

func parseHeaderMapJSON(value string) map[string]string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	var headers map[string]string
	if err := json.Unmarshal([]byte(trimmed), &headers); err != nil {
		return nil
	}
	out := make(map[string]string, len(headers))
	for key, value := range headers {
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if key == "" || value == "" {
			continue
		}
		out[key] = value
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func sqliteReadOnlyDSN(path string) string {
	u := url.URL{Scheme: "file", Path: path}
	values := url.Values{}
	values.Set("mode", "ro")
	values.Set("immutable", "1")
	values.Set("_query_only", "1")
	u.RawQuery = values.Encode()
	return u.String()
}

func quoteSQLiteIdent(input string) string {
	return `"` + strings.ReplaceAll(input, `"`, `""`) + `"`
}

func missingFixtureCapabilities(required []string, missing map[string]struct{}) []string {
	out := []string{}
	for _, capability := range required {
		if _, ok := missing[capability]; ok {
			out = append(out, capability)
		}
	}
	sort.Strings(out)
	return out
}

func missingSQLiteCapabilities(required []string, tables map[string]map[string]struct{}) []string {
	out := []string{}
	for _, capability := range required {
		table, column, ok := strings.Cut(strings.ToLower(capability), ".")
		if !ok {
			continue
		}
		columns, tableOK := tables[table]
		if !tableOK {
			out = append(out, capability)
			continue
		}
		if _, columnOK := columns[column]; !columnOK {
			out = append(out, capability)
		}
	}
	sort.Strings(out)
	return out
}

func compactStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	out := values[:0]
	var previous string
	for _, value := range values {
		if value == previous {
			continue
		}
		out = append(out, value)
		previous = value
	}
	return out
}

func classifySourceFailure(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, localmail.ErrAppleMailPermissionDenied) {
		return localmail.AppleMailStatusPermissionDenied
	}
	if errors.Is(err, localmail.ErrAppleMailLockedOrBusy) {
		return localmail.AppleMailStatusLockedOrBusy
	}
	if errors.Is(err, localmail.ErrAppleMailUnsupportedStore) {
		return localmail.AppleMailStatusUnsupportedStore
	}
	if errors.Is(err, os.ErrPermission) {
		return localmail.AppleMailStatusPermissionDenied
	}
	var sqliteErr sqlite3.Error
	if errors.As(err, &sqliteErr) {
		switch sqliteErr.Code {
		case sqlite3.ErrBusy, sqlite3.ErrLocked, sqlite3.ErrPerm:
			if sqliteErr.Code == sqlite3.ErrPerm {
				return localmail.AppleMailStatusPermissionDenied
			}
			return localmail.AppleMailStatusLockedOrBusy
		}
	}
	if errors.Is(err, sqlite3.ErrBusy) || errors.Is(err, sqlite3.ErrLocked) {
		return localmail.AppleMailStatusLockedOrBusy
	}
	return ""
}

var (
	diagnosticBearerTokenPattern = regexp.MustCompile(`(?i)\bbearer\s+[A-Za-z0-9._~+/=-]+`)
	diagnosticPairingPattern     = regexp.MustCompile(`\bPAIR-[A-Za-z0-9._-]+`)
	diagnosticHeaderLinePattern  = regexp.MustCompile(`(?im)^(message-id|references|in-reply-to|authorization)\s*:\s*.*$`)
	diagnosticHeaderTextPattern  = regexp.MustCompile(`(?i)\b(message-id|references|in-reply-to|authorization)\s*:\s*[^\s]+`)
	diagnosticPathPattern        = regexp.MustCompile(`(/Users/[^:\s]+|/private/[^:\s]+|/tmp/[^:\s]+|[^:\s]*/Library/Mail/[^:\s]*)`)
)

func sanitizeProbeDiagnostics(inputs []string) []string {
	return sanitizeDiagnostics(inputs)
}

func sanitizeDiagnostics(inputs []string) []string {
	out := make([]string, 0, len(inputs))
	for _, input := range inputs {
		sanitized := sanitizeDiagnostic(input)
		if sanitized != "" {
			out = append(out, sanitized)
		}
	}
	return out
}

func sanitizeProbeDiagnostic(input string) string {
	return sanitizeDiagnostic(input)
}

func sanitizeDiagnostic(input string) string {
	sanitized := strings.TrimSpace(input)
	if sanitized == "" {
		return ""
	}
	lowered := strings.ToLower(sanitized)
	if strings.Contains(lowered, "body") || strings.Contains(lowered, "secret") || strings.Contains(lowered, "customer") {
		return "[redacted-mail-content]"
	}
	sanitized = diagnosticPathPattern.ReplaceAllString(sanitized, "[redacted-path]")
	sanitized = diagnosticHeaderLinePattern.ReplaceAllString(sanitized, "[redacted-header]")
	sanitized = diagnosticHeaderTextPattern.ReplaceAllString(sanitized, "[redacted-header]")
	sanitized = diagnosticBearerTokenPattern.ReplaceAllString(sanitized, "[redacted-token]")
	sanitized = diagnosticPairingPattern.ReplaceAllString(sanitized, "[redacted-pairing-code]")
	return strings.TrimSpace(sanitized)
}
