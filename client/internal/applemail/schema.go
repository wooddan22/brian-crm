package applemail

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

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
	return localmail.AppleMailStore{}, ErrNotImplemented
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
	return localmail.AppleMailStore{}, ErrNotImplemented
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
	return capabilitySnapshot{sqliteTables: tables}, nil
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

func classifySourceFailure(err error) string {
	if err == nil {
		return ""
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
	probeBearerTokenPattern = regexp.MustCompile(`(?i)\bbearer\s+[A-Za-z0-9._~+/=-]+`)
	probePairingPattern     = regexp.MustCompile(`\bPAIR-[A-Za-z0-9._-]+`)
	probeHeaderPattern      = regexp.MustCompile(`(?im)^(message-id|references|in-reply-to|authorization)\s*:\s*.*$`)
	probePathPattern        = regexp.MustCompile(`(/Users/[^:\s]+|[^:\s]*/Library/Mail/[^:\s]*)`)
)

func sanitizeProbeDiagnostics(inputs []string) []string {
	out := make([]string, 0, len(inputs))
	for _, input := range inputs {
		sanitized := sanitizeProbeDiagnostic(input)
		if sanitized != "" {
			out = append(out, sanitized)
		}
	}
	return out
}

func sanitizeProbeDiagnostic(input string) string {
	sanitized := strings.TrimSpace(input)
	if sanitized == "" {
		return ""
	}
	lowered := strings.ToLower(sanitized)
	if strings.Contains(lowered, "body") || strings.Contains(lowered, "secret") || strings.Contains(lowered, "customer") {
		return "[redacted-mail-content]"
	}
	sanitized = probePathPattern.ReplaceAllString(sanitized, "[redacted-path]")
	sanitized = probeHeaderPattern.ReplaceAllString(sanitized, "[redacted-header]")
	sanitized = probeBearerTokenPattern.ReplaceAllString(sanitized, "[redacted-token]")
	sanitized = probePairingPattern.ReplaceAllString(sanitized, "[redacted-pairing-code]")
	return strings.TrimSpace(sanitized)
}
