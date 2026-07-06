package applemail

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"html"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"os"
	"regexp"
	"strconv"
	"strings"
)

var (
	ErrMessageBodyUnavailable = errors.New("apple mail message body unavailable locally")
	ErrMessageFileCorrupt     = errors.New("apple mail message file corrupt")
)

const (
	maxMessageBodyBytes       = 1 << 20
	maxThreadingHeaderBytes   = 4096
	maxMessageFileReadBytes   = maxMessageBodyBytes + 128*1024
	maxMessageHeaderReadBytes = 64 * 1024
)

var (
	messageFileIDPattern         = regexp.MustCompile(`^<[^<>\s@]+@[^<>\s@]+>$`)
	messageFileReferencesPattern = regexp.MustCompile(`^<[^<>\s@]+@[^<>\s@]+>(\s+<[^<>\s@]+@[^<>\s@]+>)*$`)
	messageFileScriptPattern     = regexp.MustCompile(`(?is)<(script|style)\b[^>]*>.*?</(script|style)>`)
	messageFileTagPattern        = regexp.MustCompile(`(?s)<[^>]+>`)
	messageFileWhitespacePattern = regexp.MustCompile(`\s+`)
)

// MessageFileReader reads one local Apple Mail message file without invoking
// Apple Mail automation, remote fetch, or filesystem writes.
type MessageFileReader interface {
	ReadMessageFile(context.Context, MessageFileRequest) (MessageFileResult, error)
}

// EMLXReader is the scaffold slot for local Apple Mail `.emlx` body/header
// extraction.
type EMLXReader struct{}

// ReadMessageFile returns local-only body and safe header content for one
// Apple Mail message file.
func (EMLXReader) ReadMessageFile(ctx context.Context, request MessageFileRequest) (MessageFileResult, error) {
	if err := ctx.Err(); err != nil {
		return MessageFileResult{}, err
	}
	contents, err := readMessageFileReadOnly(request.Path)
	if err != nil {
		return MessageFileResult{}, err
	}
	message, err := unwrapEMLXMessage(contents)
	if err != nil {
		return MessageFileResult{Diagnostics: []string{"schema parse warning count=1"}}, err
	}
	return parseMessageFileContent(message)
}

func readMessageFileReadOnly(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	contents, err := io.ReadAll(io.LimitReader(file, maxMessageFileReadBytes+1))
	if err != nil {
		return nil, err
	}
	if len(contents) > maxMessageFileReadBytes {
		return nil, ErrMessageFileCorrupt
	}
	return contents, nil
}

func unwrapEMLXMessage(contents []byte) ([]byte, error) {
	line, rest, ok := bytes.Cut(contents, []byte("\n"))
	if !ok {
		return contents, nil
	}
	firstLine := strings.TrimSpace(string(bytes.TrimSuffix(line, []byte("\r"))))
	if !allASCIIDigits(firstLine) {
		return contents, nil
	}
	size, err := strconv.Atoi(firstLine)
	if err != nil || size < 0 || size > maxMessageFileReadBytes {
		return nil, ErrMessageFileCorrupt
	}
	if len(rest) < size {
		return nil, ErrMessageFileCorrupt
	}
	return rest[:size], nil
}

func allASCIIDigits(value string) bool {
	if value == "" {
		return false
	}
	for _, ch := range value {
		if ch < '0' || ch > '9' {
			return false
		}
	}
	return true
}

func parseMessageFileContent(contents []byte) (MessageFileResult, error) {
	message, err := mail.ReadMessage(bytes.NewReader(contents))
	if err != nil {
		return parseBareMessageFileContent(contents)
	}

	result := MessageFileResult{}
	result.RawHeaders, result.Diagnostics = validatedThreadingHeaders(message.Header)

	headerBytes := bytes.Index(contents, []byte("\n\n"))
	if headerBytes < 0 {
		headerBytes = bytes.Index(contents, []byte("\r\n\r\n"))
	}
	if headerBytes > maxMessageHeaderReadBytes {
		result.Diagnostics = append(result.Diagnostics, "schema parse warning count=1")
	}

	body, oversized, err := readLimitedBody(message.Body)
	if err != nil {
		return result, err
	}
	if oversized {
		result.Diagnostics = append(result.Diagnostics, "schema parse warning count=1")
		return result, ErrMessageBodyUnavailable
	}

	mediaType, params, err := mime.ParseMediaType(message.Header.Get("Content-Type"))
	if err != nil {
		mediaType = "text/plain"
	}
	extractBodyParts(&result, mediaType, params, message.Header, body)
	applyMessageBodyFallbacks(&result)
	if result.BodyText == "" && result.BodyHTML == "" {
		return result, ErrMessageBodyUnavailable
	}
	return result, nil
}

func parseBareMessageFileContent(contents []byte) (MessageFileResult, error) {
	text := strings.TrimSpace(string(contents))
	if text == "" {
		return MessageFileResult{}, ErrMessageBodyUnavailable
	}

	result := MessageFileResult{}
	first, rest, hasRest := strings.Cut(text, "\n")
	if hasRest {
		first = strings.TrimSpace(first)
		rest = strings.TrimSpace(rest)
		switch {
		case first != "" && looksLikeHTML(rest):
			result.BodyText = limitedMessageBody(first)
			result.BodyHTML = limitedMessageBody(rest)
			return result, nil
		case first == "" && looksLikeHTML(rest):
			result.BodyHTML = limitedMessageBody(rest)
			applyMessageBodyFallbacks(&result)
			return result, nil
		}
	}

	if looksLikeHTML(text) {
		result.BodyHTML = limitedMessageBody(text)
		applyMessageBodyFallbacks(&result)
		return result, nil
	}
	result.BodyText = limitedMessageBody(text)
	if result.BodyText == "" {
		return result, ErrMessageBodyUnavailable
	}
	return result, nil
}

func readLimitedBody(reader io.Reader) ([]byte, bool, error) {
	body, err := io.ReadAll(io.LimitReader(reader, maxMessageBodyBytes+1))
	if err != nil {
		return nil, false, err
	}
	if len(body) > maxMessageBodyBytes {
		return nil, true, nil
	}
	return body, false, nil
}

func extractBodyParts(result *MessageFileResult, mediaType string, params map[string]string, header mail.Header, body []byte) {
	mediaType = strings.ToLower(strings.TrimSpace(mediaType))
	if strings.HasPrefix(mediaType, "multipart/") {
		reader := multipart.NewReader(bytes.NewReader(body), params["boundary"])
		for {
			part, err := reader.NextPart()
			if errors.Is(err, io.EOF) {
				return
			}
			if err != nil {
				result.Diagnostics = append(result.Diagnostics, "schema parse warning count=1")
				return
			}
			partMediaType, partParams, err := mime.ParseMediaType(part.Header.Get("Content-Type"))
			if err != nil {
				partMediaType = "text/plain"
			}
			partBody, oversized, err := readLimitedBody(decodedMessageBody(mail.Header(part.Header), part))
			_ = part.Close()
			if err != nil || oversized {
				result.Diagnostics = append(result.Diagnostics, "schema parse warning count=1")
				continue
			}
			extractBodyParts(result, partMediaType, partParams, mail.Header(part.Header), partBody)
		}
		return
	}

	decoded, oversized, err := readLimitedBody(decodedMessageBody(header, bytes.NewReader(body)))
	if err != nil || oversized {
		result.Diagnostics = append(result.Diagnostics, "schema parse warning count=1")
		return
	}
	switch mediaType {
	case "text/html":
		if result.BodyHTML == "" {
			result.BodyHTML = limitedMessageBody(string(decoded))
		}
	default:
		body := limitedMessageBody(string(decoded))
		if header.Get("Content-Type") == "" && looksLikeHTML(body) {
			if result.BodyHTML == "" {
				result.BodyHTML = body
			}
			return
		}
		if result.BodyText == "" {
			result.BodyText = body
		}
	}
}

func decodedMessageBody(header mail.Header, reader io.Reader) io.Reader {
	switch strings.ToLower(strings.TrimSpace(header.Get("Content-Transfer-Encoding"))) {
	case "base64":
		return base64.NewDecoder(base64.StdEncoding, reader)
	case "quoted-printable":
		return quotedprintable.NewReader(reader)
	default:
		return reader
	}
}

func validatedThreadingHeaders(header mail.Header) (map[string]string, []string) {
	out := map[string]string{}
	warned := false
	for _, key := range []string{"Message-ID", "In-Reply-To", "References"} {
		value := strings.TrimSpace(header.Get(key))
		if value == "" {
			continue
		}
		if len(value) > maxThreadingHeaderBytes || !validMessageFileThreadingHeader(key, value) {
			warned = true
			continue
		}
		out[key] = value
	}
	if len(out) == 0 {
		out = nil
	}
	if warned {
		return out, []string{"schema parse warning count=1"}
	}
	return out, nil
}

func validMessageFileThreadingHeader(key, value string) bool {
	switch key {
	case "Message-ID", "In-Reply-To":
		return messageFileIDPattern.MatchString(value)
	case "References":
		return messageFileReferencesPattern.MatchString(value)
	default:
		return false
	}
}

func applyMessageBodyFallbacks(result *MessageFileResult) {
	result.BodyText = limitedMessageBody(strings.TrimSpace(result.BodyText))
	result.BodyHTML = limitedMessageBody(strings.TrimSpace(result.BodyHTML))
	if result.BodyText == "" && result.BodyHTML != "" {
		result.BodyText = messageFileHTMLToText(result.BodyHTML)
	}
}

func limitedMessageBody(input string) string {
	if len([]byte(input)) > maxMessageBodyBytes {
		return ""
	}
	return strings.TrimSpace(input)
}

func looksLikeHTML(input string) bool {
	trimmed := strings.TrimSpace(strings.ToLower(input))
	return strings.HasPrefix(trimmed, "<!doctype html") ||
		strings.HasPrefix(trimmed, "<html") ||
		strings.HasPrefix(trimmed, "<body") ||
		strings.HasPrefix(trimmed, "<p") ||
		strings.Contains(trimmed, "</")
}

func messageFileHTMLToText(input string) string {
	withoutScripts := messageFileScriptPattern.ReplaceAllString(input, " ")
	withoutTags := messageFileTagPattern.ReplaceAllString(withoutScripts, " ")
	unescaped := html.UnescapeString(withoutTags)
	return strings.TrimSpace(messageFileWhitespacePattern.ReplaceAllString(unescaped, " "))
}
