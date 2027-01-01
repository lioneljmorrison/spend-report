// Package export reads bank exports in the CSV layout described in README.md.
package export

import (
	"fmt"
	"io"
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Transaction is one row of a bank export.
type Transaction struct {
	Date        time.Time // midnight UTC on the day in the file
	Description string    // without the spaces around it
	Amount      int64     // in cents; negative is money spent, positive is money coming in
}

// Skipped is a row of a bank export that was left out because it cannot be read.
type Skipped struct {
	Line   int    // the line of the file the row starts on; the first line is 1
	Reason string // why the row cannot be read
}

// Read reads a bank export and returns its transactions in the order of the file.
func Read(r io.Reader) ([]Transaction, error) {
	transactions, _, err := read(r, false)
	if err != nil {
		return nil, err
	}
	return transactions, nil
}

// ReadWithSkipped reads a bank export and returns the transactions it can read
// and the rows it left out, both in the order of the file.
func ReadWithSkipped(r io.Reader) ([]Transaction, []Skipped, error) {
	return read(r, true)
}

// read implements Read and ReadWithSkipped. When keepSkipped is false, the
// first row that cannot be read fails the whole file; otherwise such a row is
// recorded in skipped and reading continues.
func read(r io.Reader, keepSkipped bool) ([]Transaction, []Skipped, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, nil, fmt.Errorf("export: read: %w", err)
	}

	s := string(data)
	pos, line := 0, 1
	var transactions []Transaction
	var skipped []Skipped
	headerSeen := false

	for {
		skipBlankLines(s, &pos, &line)
		if pos >= len(s) {
			break
		}

		startLine := line
		fields, err := readRecord(s, &pos, &line)
		if err != nil {
			return nil, skipped, fmt.Errorf("export: line %d: %w", startLine, err)
		}
		if !headerSeen {
			if len(fields) != 3 || fields[0] != "Date" || fields[1] != "Description" || fields[2] != "Amount" {
				return nil, skipped, fmt.Errorf("export: line %d: header %q, want Date,Description,Amount", startLine, fields)
			}
			headerSeen = true
			continue
		}

		var reason string
		var rowErr error
		switch {
		case len(fields) != 3:
			reason = fmt.Sprintf("expected 3 columns, found %d", len(fields))
			rowErr = fmt.Errorf("got %d columns, want 3", len(fields))
		default:
			date, err := parseDate(fields[0])
			if err != nil {
				reason = fmt.Sprintf("bad date %q", fields[0])
				rowErr = err
			} else if amount, err := parseCents(fields[2]); err != nil {
				reason = fmt.Sprintf("bad amount %q", fields[2])
				rowErr = err
			} else {
				transactions = append(transactions, Transaction{
					Date:        date,
					Description: fields[1],
					Amount:      amount,
				})
				continue
			}
		}
		if !keepSkipped {
			return nil, skipped, fmt.Errorf("export: line %d: %w", startLine, rowErr)
		}
		skipped = append(skipped, Skipped{Line: startLine, Reason: reason})
	}

	if !headerSeen {
		return nil, skipped, fmt.Errorf("export: missing header")
	}
	return transactions, skipped, nil
}

// isRecordBreak reports whether s[pos] starts a record terminator.
func isRecordBreak(s string, pos int) bool {
	return s[pos] == '\n' || (s[pos] == '\r' && pos+1 < len(s) && s[pos+1] == '\n')
}

// skipSpace advances *pos past surrounding whitespace using the same rules as
// strings.TrimSpace (unicode.IsSpace), without crossing a record boundary.
func skipSpace(s string, pos *int) {
	for *pos < len(s) && !isRecordBreak(s, *pos) {
		r, size := utf8.DecodeRuneInString(s[*pos:])
		if !unicode.IsSpace(r) {
			return
		}
		*pos += size
	}
}

// skipBlankLines moves past lines made only of whitespace.
func skipBlankLines(s string, pos, line *int) {
	for *pos < len(s) {
		start := *pos
		skipSpace(s, pos)
		if *pos >= len(s) {
			return
		}
		if isRecordBreak(s, *pos) {
			if s[*pos] == '\r' {
				*pos += 2
			} else {
				*pos++
			}
			*line++
			continue
		}
		*pos = start
		return
	}
}

// readRecord parses one CSV record starting at *pos, advancing *pos and *line
// past its terminating newline (if any). Surrounding whitespace around each
// field is ignored; a field may be quoted, with "" standing for a literal quote
// and whitespace inside the quotes kept.
func readRecord(s string, pos, line *int) ([]string, error) {
	var fields []string
	for {
		field, err := readField(s, pos, line)
		if err != nil {
			return nil, err
		}
		fields = append(fields, field)

		switch {
		case *pos >= len(s):
			return fields, nil
		case s[*pos] == ',':
			*pos++
		case s[*pos] == '\r' && *pos+1 < len(s) && s[*pos+1] == '\n':
			*pos += 2
			*line++
			return fields, nil
		case s[*pos] == '\n':
			*pos++
			*line++
			return fields, nil
		default:
			return nil, fmt.Errorf("unexpected character %q after field", s[*pos])
		}
	}
}

func readField(s string, pos, line *int) (string, error) {
	skipSpace(s, pos)
	if *pos < len(s) && s[*pos] == '"' {
		var b strings.Builder
		*pos++
		for {
			if *pos >= len(s) {
				return "", fmt.Errorf("unterminated quoted field")
			}
			switch {
			case s[*pos] == '"':
				if *pos+1 < len(s) && s[*pos+1] == '"' {
					b.WriteByte('"')
					*pos += 2
					continue
				}
				*pos++
				skipSpace(s, pos)
				return b.String(), nil
			case s[*pos] == '\n':
				*line++
				b.WriteByte(s[*pos])
				*pos++
			default:
				b.WriteByte(s[*pos])
				*pos++
			}
		}
	}

	start := *pos
	for *pos < len(s) {
		c := s[*pos]
		if c == ',' || isRecordBreak(s, *pos) {
			break
		}
		if c == '"' {
			return "", fmt.Errorf("unexpected quote in unquoted field")
		}
		*pos++
	}
	return strings.TrimSpace(s[start:*pos]), nil
}

func parseDate(s string) (time.Time, error) {
	if len(s) != 10 || s[4] != '-' || s[7] != '-' {
		return time.Time{}, fmt.Errorf("bad date %q", s)
	}
	for i := 0; i < len(s); i++ {
		if i == 4 || i == 7 {
			continue
		}
		if s[i] < '0' || s[i] > '9' {
			return time.Time{}, fmt.Errorf("bad date %q", s)
		}
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return time.Time{}, fmt.Errorf("bad date %q", s)
	}
	return t, nil
}

// parseCents parses an amount of the form -?[0-9]+(\.[0-9]{1,2})? into whole
// cents using integer arithmetic only.
func parseCents(s string) (int64, error) {
	original := s
	neg := false
	if strings.HasPrefix(s, "-") {
		neg = true
		s = s[1:]
	}

	whole, frac := s, ""
	if dot := strings.IndexByte(s, '.'); dot >= 0 {
		whole, frac = s[:dot], s[dot+1:]
		if len(frac) < 1 || len(frac) > 2 {
			return 0, fmt.Errorf("bad amount %q", original)
		}
	}

	if whole == "" {
		return 0, fmt.Errorf("bad amount %q", original)
	}
	limit := uint64(math.MaxInt64)
	if neg {
		limit++ // negative amounts can reach math.MinInt64
	}
	var cents uint64
	addDigit := func(d uint64) error {
		if cents > (limit-d)/10 {
			return fmt.Errorf("amount out of range: %q", original)
		}
		cents = cents*10 + d
		return nil
	}
	for i := 0; i < len(whole); i++ {
		if whole[i] < '0' || whole[i] > '9' {
			return 0, fmt.Errorf("bad amount %q", original)
		}
		if err := addDigit(uint64(whole[i] - '0')); err != nil {
			return 0, err
		}
	}
	for i := 0; i < len(frac); i++ {
		if frac[i] < '0' || frac[i] > '9' {
			return 0, fmt.Errorf("bad amount %q", original)
		}
		if err := addDigit(uint64(frac[i] - '0')); err != nil {
			return 0, err
		}
	}
	for i := len(frac); i < 2; i++ {
		if err := addDigit(0); err != nil {
			return 0, err
		}
	}
	if neg {
		if cents == limit {
			return math.MinInt64, nil
		}
		return -int64(cents), nil
	}
	return int64(cents), nil
}
