// Package bankexport reads transactions from a bank export CSV file.
package bankexport

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math/big"
	"strings"
	"time"
)

// Transaction is one row of a bank export.
type Transaction struct {
	Date        time.Time
	Description string
	AmountCents *big.Int
}

var header = []string{"Date", "Description", "Amount"}

const byteOrderMark = "\xef\xbb\xbf"

// Skipped is a row left out of the export, with its 1-based starting line and
// the reason it was skipped.
type Skipped struct {
	Line   int
	Reason string
}

// Read returns the valid transactions in the bank export CSV in file order, the
// skipped rows in file order, and an error. A leading UTF-8 byte-order mark is
// ignored. Rows with the wrong number of columns, a bad date, or a bad amount
// are left out and reported as skipped rows with their 1-based starting line
// and a reason. It returns an error if the header is invalid or the CSV cannot
// be read.
func Read(r io.Reader) ([]Transaction, []Skipped, error) {
	cr := csv.NewReader(stripByteOrderMark(r))
	cr.FieldsPerRecord = -1 // Validate field counts here, treating blank lines as no row.

	fields, err := cr.Read()
	if err != nil {
		return nil, nil, fmt.Errorf("bankexport: read header: %w", err)
	}
	if !isHeader(fields) {
		return nil, nil, fmt.Errorf("bankexport: invalid header %q, want Date,Description,Amount", fields)
	}

	var transactions []Transaction
	var skipped []Skipped
	for {
		fields, err := cr.Read()
		if errors.Is(err, io.EOF) {
			return transactions, skipped, nil
		}
		if err != nil {
			return nil, nil, fmt.Errorf("bankexport: read row: %w", err)
		}
		if isBlankRecord(fields) {
			continue
		}
		line, _ := cr.FieldPos(0)
		if len(fields) != len(header) {
			skipped = append(skipped, Skipped{
				Line:   line,
				Reason: fmt.Sprintf("expected %d columns, found %d", len(header), len(fields)),
			})
			continue
		}

		tx, reason := parseTransaction(fields)
		if reason != "" {
			skipped = append(skipped, Skipped{Line: line, Reason: reason})
			continue
		}
		transactions = append(transactions, tx)
	}
}

// stripByteOrderMark returns a reader like r with one leading UTF-8 byte-order
// mark removed, if present. It peeks at the first three bytes on a bufio.Reader
// so readers that return fewer bytes than asked for still work, and discards
// them only when they are exactly the mark. Any read error is kept after the
// bytes already read, so it is still reported by Read.
func stripByteOrderMark(r io.Reader) io.Reader {
	br := bufio.NewReader(r)
	prefix, err := br.Peek(len(byteOrderMark))
	if bytes.Equal(prefix, []byte(byteOrderMark)) {
		_, _ = br.Discard(len(byteOrderMark))
	}
	if err != nil && err != io.EOF && err != bufio.ErrBufferFull {
		// Peek consumed r's error to report the short prefix. Keep it with
		// those bytes so callers see the same error, not EOF or a bad header.
		return &prefixWithError{data: append([]byte(nil), prefix...), err: err}
	}
	return br
}

// prefixWithError returns data before err, allowing both from one Read so a
// short, failed read is not mistaken for a complete line.
type prefixWithError struct {
	data []byte
	err  error
}

func (r *prefixWithError) Read(p []byte) (int, error) {
	n := copy(p, r.data)
	r.data = r.data[n:]
	if len(r.data) > 0 {
		return n, nil
	}
	err := r.err
	r.err = nil
	return n, err
}

func isHeader(fields []string) bool {
	if len(fields) != len(header) {
		return false
	}
	for i, want := range header {
		if strings.TrimSpace(fields[i]) != want {
			return false
		}
	}
	return true
}

// isBlankRecord reports whether a record came from a line of unquoted spaces
// or tabs. encoding/csv drops truly empty lines; a one-field record holding ""
// is a quoted empty row, not a blank line.
func isBlankRecord(fields []string) bool {
	return len(fields) == 1 && fields[0] != "" && strings.TrimSpace(fields[0]) == ""
}

// parseTransaction returns the reason a row cannot be used, or "" if it is valid.
func parseTransaction(fields []string) (Transaction, string) {
	dateText := strings.TrimSpace(fields[0])
	date, err := parseDate(dateText)
	if err != nil {
		return Transaction{}, fmt.Sprintf("bad date \"%s\"", dateText)
	}
	amountText := strings.TrimSpace(fields[2])
	cents, err := parseAmountCents(amountText)
	if err != nil {
		return Transaction{}, fmt.Sprintf("bad amount \"%s\"", amountText)
	}
	return Transaction{
		Date:        date,
		Description: strings.TrimSpace(fields[1]),
		AmountCents: cents,
	}, ""
}

func parseDate(s string) (time.Time, error) {
	if len(s) != len(time.DateOnly) || s[4] != '-' || s[7] != '-' || !allDigits(s[:4]) || !allDigits(s[5:7]) || !allDigits(s[8:]) {
		return time.Time{}, fmt.Errorf("invalid date %q, want YYYY-MM-DD", s)
	}
	date, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid date %q: %w", s, err)
	}
	return date, nil
}

// parseAmountCents converts -?[0-9]+(\.[0-9]{1,2})? directly to integer cents.
func parseAmountCents(s string) (*big.Int, error) {
	invalid := func() (*big.Int, error) {
		return nil, fmt.Errorf("invalid amount %q", s)
	}

	negative := strings.HasPrefix(s, "-")
	if negative {
		s = s[1:]
	}
	whole, frac, hasPoint := strings.Cut(s, ".")
	if !allDigits(whole) || (hasPoint && (!allDigits(frac) || len(frac) < 1 || len(frac) > 2)) {
		return invalid()
	}

	digits := whole + frac + strings.Repeat("0", 2-len(frac))
	cents, ok := new(big.Int).SetString(digits, 10)
	if !ok {
		return invalid()
	}
	if negative {
		cents.Neg(cents)
	}
	return cents, nil
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
