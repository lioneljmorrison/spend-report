// Package export reads a bank export of transactions.
package export

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// Transaction is one row of a bank export.
type Transaction struct {
	Date        time.Time // midnight UTC on the day in the file
	Description string    // without the spaces around it
	Amount      int64     // in hundredths: -4.5 in the file is -450; negative is money spent
	Category    string    // assigned from the categories rules, or Other
}

// Skipped describes one data row that could not be read as a transaction.
type Skipped struct {
	Line   int    // 1-based physical line where the record starts
	Reason string // why the row was skipped
}

// Read returns every usable transaction and every skipped data row, both in
// file order. Skipped rows are reported with their physical start line (counting
// blank and multiline field lines) and the reason they were skipped. It returns
// a non-nil error when the input or header cannot be read, or when broken
// quoting in a data row runs past its start line.
func Read(r io.Reader) ([]Transaction, []Skipped, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, nil, fmt.Errorf("export: reading input: %w", err)
	}

	csvr := csv.NewReader(bytes.NewReader(data))
	csvr.TrimLeadingSpace = true // spaces before a quoted value too
	csvr.FieldsPerRecord = 3

	if _, err := csvr.Read(); err != nil { // the first row is the header, not a transaction
		return nil, nil, fmt.Errorf("export: reading header: %w", err)
	}

	var (
		tx      []Transaction
		skipped []Skipped
	)
	for {
		rec, err := csvr.Read()
		if err == io.EOF {
			return tx, skipped, nil
		}
		if err != nil {
			var perr *csv.ParseError
			if !errors.As(err, &perr) {
				return nil, nil, fmt.Errorf("export: reading row: %w", err)
			}
			if errors.Is(perr.Err, csv.ErrFieldCount) {
				skipped = append(skipped, Skipped{
					Line:   perr.StartLine,
					Reason: fmt.Sprintf("expected 3 columns, found %d", len(rec)),
				})
				continue
			}
			if perr.Line != perr.StartLine {
				return nil, nil, fmt.Errorf("export: reading row: %w", err)
			}
			skipped = append(skipped, Skipped{Line: perr.StartLine, Reason: perr.Error()})
			continue
		}
		tr, reason := parseRow(rec)
		if reason != "" {
			startLine, _ := csvr.FieldPos(0)
			skipped = append(skipped, Skipped{Line: startLine, Reason: reason})
			continue
		}
		tx = append(tx, tr)
	}
}

// parseRow returns a transaction, or the reason the row cannot be used.
func parseRow(rec []string) (Transaction, string) {
	date, reason := parseDate(strings.TrimSpace(rec[0]))
	if reason != "" {
		return Transaction{}, reason
	}
	amount, reason := parseAmount(strings.TrimSpace(rec[2]))
	if reason != "" {
		return Transaction{}, reason
	}
	return Transaction{
		Date:        date,
		Description: strings.TrimSpace(rec[1]),
		Amount:      amount,
	}, ""
}

// parseDate reads a strict YYYY-MM-DD date at midnight UTC.
func parseDate(s string) (time.Time, string) {
	if len(s) != 10 || s[4] != '-' || s[7] != '-' || !isDigits(s[:4]) || !isDigits(s[5:7]) || !isDigits(s[8:10]) {
		return time.Time{}, fmt.Sprintf("bad date %q", s)
	}
	year, _ := strconv.Atoi(s[:4])
	month, _ := strconv.Atoi(s[5:7])
	day, _ := strconv.Atoi(s[8:10])
	date := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if date.Year() != year || int(date.Month()) != month || date.Day() != day {
		return time.Time{}, fmt.Sprintf("bad date %q", s)
	}
	return date, ""
}

// parseAmount reads an amount as whole hundredths with integers only:
// an optional minus sign, digits, and optionally a point with one or two digits.
func parseAmount(s string) (int64, string) {
	orig := s
	negative := false
	if strings.HasPrefix(s, "-") {
		negative = true
		s = s[1:]
	}
	whole, frac, hasFrac := strings.Cut(s, ".")
	if whole == "" || !isDigits(whole) {
		return 0, fmt.Sprintf("bad amount %q", orig)
	}
	if hasFrac && (len(frac) < 1 || len(frac) > 2 || !isDigits(frac)) {
		return 0, fmt.Sprintf("bad amount %q", orig)
	}

	// Combine the sign, whole digits and two fraction digits into one signed
	// integer string so ParseInt checks the whole value, including its range.
	var b strings.Builder
	if negative {
		b.WriteByte('-')
	}
	b.WriteString(whole)
	switch len(frac) {
	case 0:
		b.WriteString("00")
	case 1:
		b.WriteByte(frac[0])
		b.WriteByte('0')
	case 2:
		b.WriteString(frac)
	}
	amount, err := strconv.ParseInt(b.String(), 10, 64)
	if err != nil {
		return 0, fmt.Sprintf("bad amount %q", orig)
	}
	return amount, ""
}

func isDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
