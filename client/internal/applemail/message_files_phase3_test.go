package applemail

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"salesdeal/client/internal/localmail"
)

func TestEMLXReaderParsesPlaintextHTMLAndThreadingHeaders(t *testing.T) {
	path := writePhase3MessageFile(t, emlxEnvelope(`Content-Type: multipart/alternative; boundary="b"

--b
Content-Type: text/plain; charset=utf-8

Plaintext body wins.
--b
Content-Type: text/html; charset=utf-8

<p>HTML body is retained.</p>
--b--
`, ""))

	result, err := EMLXReader{}.ReadMessageFile(context.Background(), MessageFileRequest{Path: path})
	if err != nil {
		t.Fatalf("ReadMessageFile() error = %v", err)
	}
	if result.BodyText != "Plaintext body wins." {
		t.Fatalf("BodyText = %q, want plaintext preferred", result.BodyText)
	}
	if result.BodyHTML != "<p>HTML body is retained.</p>" {
		t.Fatalf("BodyHTML = %q, want HTML retained", result.BodyHTML)
	}
}

func TestEMLXReaderDerivesTextFromHTMLOnlyBody(t *testing.T) {
	path := writePhase3MessageFile(t, emlxEnvelope(`Content-Type: text/html; charset=utf-8

<html><body><p>Hello <strong>customer</strong></p></body></html>`, ""))

	result, err := EMLXReader{}.ReadMessageFile(context.Background(), MessageFileRequest{Path: path})
	if err != nil {
		t.Fatalf("ReadMessageFile() error = %v", err)
	}
	if result.BodyHTML == "" || !strings.Contains(result.BodyText, "Hello customer") {
		t.Fatalf("result = %#v, want HTML retained and readable text fallback", result)
	}
}

func TestEMLXReaderHandlesMissingCorruptAndEmptyLocalBodies(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.emlx")
	if _, err := (EMLXReader{}).ReadMessageFile(context.Background(), MessageFileRequest{Path: missing}); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing ReadMessageFile() error = %v, want os.ErrNotExist", err)
	}

	corrupt := writePhase3MessageFile(t, "99\nshort")
	if _, err := (EMLXReader{}).ReadMessageFile(context.Background(), MessageFileRequest{Path: corrupt}); !errors.Is(err, ErrMessageFileCorrupt) {
		t.Fatalf("corrupt ReadMessageFile() error = %v, want ErrMessageFileCorrupt", err)
	}

	empty := writePhase3MessageFile(t, emlxEnvelope("Content-Type: text/plain; charset=utf-8\n\n   ", ""))
	if _, err := (EMLXReader{}).ReadMessageFile(context.Background(), MessageFileRequest{Path: empty}); !errors.Is(err, ErrMessageBodyUnavailable) {
		t.Fatalf("empty ReadMessageFile() error = %v, want ErrMessageBodyUnavailable", err)
	}
}

func TestEMLXReaderPreservesOnlyValidThreadingHeaders(t *testing.T) {
	path := writePhase3MessageFile(t, emlxEnvelope(`Message-ID: <m601@example.test>
In-Reply-To: <m600@example.test>
References: <m599@example.test> <m600@example.test>

Body`, ""))
	result, err := EMLXReader{}.ReadMessageFile(context.Background(), MessageFileRequest{Path: path})
	if err != nil {
		t.Fatalf("valid headers ReadMessageFile() error = %v", err)
	}
	want := map[string]string{
		"Message-ID":  "<m601@example.test>",
		"In-Reply-To": "<m600@example.test>",
		"References":  "<m599@example.test> <m600@example.test>",
	}
	if !reflect.DeepEqual(result.RawHeaders, want) {
		t.Fatalf("RawHeaders = %#v, want %#v", result.RawHeaders, want)
	}

	malformed := writePhase3MessageFile(t, emlxEnvelope("Message-ID: not an rfc message id\nIn-Reply-To: <<broken>>\n\nBody", ""))
	result, err = EMLXReader{}.ReadMessageFile(context.Background(), MessageFileRequest{Path: malformed})
	if err != nil {
		t.Fatalf("malformed headers ReadMessageFile() error = %v", err)
	}
	if len(result.RawHeaders) != 0 || !containsDiagnostic(result.Diagnostics, "schema parse warning count=1") {
		t.Fatalf("result = %#v, want malformed headers omitted with sanitized warning", result)
	}
}

func TestEMLXReaderAppliesBodyAndHeaderSizeLimits(t *testing.T) {
	largeHTML := "<p>" + strings.Repeat("x", maxMessageBodyBytes+1) + "</p>"
	longHeader := "<m" + strings.Repeat("x", maxThreadingHeaderBytes+1) + "@example.test>"
	path := writePhase3MessageFile(t, emlxEnvelope("Message-ID: "+longHeader+"\nContent-Type: text/html; charset=utf-8\n\n"+largeHTML, ""))

	result, err := EMLXReader{}.ReadMessageFile(context.Background(), MessageFileRequest{Path: path})
	if !errors.Is(err, ErrMessageBodyUnavailable) {
		t.Fatalf("ReadMessageFile() error = %v result=%#v, want body unavailable after limits", err, result)
	}
	if result.BodyHTML != "" || len(result.RawHeaders) != 0 {
		t.Fatalf("result = %#v, want oversized body/header omitted", result)
	}
}

func TestAdapterMessageFileTraceAndReaderFallback(t *testing.T) {
	root := newExtractionSQLiteRoot(t, "macos15-sequoia", extractionFixture{
		Mailboxes: []localmail.AppleMailMailbox{{ID: "inbox", Role: "inbox"}},
		Messages: []extractionMessage{{
			RowID:           701,
			SourceAccount:   "work@example.test",
			SourceMailbox:   "inbox",
			SourceMessageID: "local-701",
			Subject:         "HTML fallback",
		}},
	})
	writePhase3MessageFileAt(t, filepath.Join(root, "Messages", "inbox", "local-701.emlx"), emlxEnvelope(`Content-Type: text/html; charset=utf-8

<p>Hello <strong>customer</strong></p>`, ""))

	result, err := NewAdapter(nil).Scan(context.Background(), ScanRequest{Root: root, BatchSize: 100})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	if !result.AccessTrace.SQLiteReadOnly || !result.AccessTrace.MessageFilesReadOnly {
		t.Fatalf("AccessTrace = %#v, want read-only source access", result.AccessTrace)
	}
	if result.AccessTrace.AppleMailAutomationInvoked || result.AccessTrace.NetworkFetches > 0 || len(result.AccessTrace.WriteOperations) > 0 {
		t.Fatalf("AccessTrace = %#v, want no automation, network, or writes", result.AccessTrace)
	}

	readerResult, err := localmail.AppleMailReader{}.Scan(context.Background(), localmail.AppleMailScanRequest{Store: result.Store, BatchSize: 100})
	if err != nil {
		t.Fatalf("AppleMailReader.Scan() error = %v", err)
	}
	if len(readerResult.Messages) != 1 || !strings.Contains(readerResult.Messages[0].BodyText, "Hello customer") {
		t.Fatalf("reader messages = %#v, want normalized HTML fallback text", readerResult.Messages)
	}
}

func writePhase3MessageFile(t *testing.T, contents string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "message.emlx")
	writePhase3MessageFileAt(t, path, contents)
	return path
}

func writePhase3MessageFileAt(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll(%q) error = %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatalf("WriteFile(%q) error = %v", path, err)
	}
}

func emlxEnvelope(message string, metadata string) string {
	if metadata == "" {
		metadata = "<plist/>"
	}
	return strconv.Itoa(len([]byte(message))) + "\n" + message + metadata
}
