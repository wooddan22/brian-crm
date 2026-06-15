package localmail

type Scanner interface {
	Scan(cursor ScanCursor) ([]Message, ScanCursor, error)
}

type AppleMailScanner struct {
	MailSQLitePath string
}

func (s AppleMailScanner) Scan(cursor ScanCursor) ([]Message, ScanCursor, error) {
	// The first scaffold defines the sync boundary only. Real Apple Mail SQLite
	// extraction should be added in a later phase with fixture-backed tests.
	return []Message{}, cursor, nil
}
