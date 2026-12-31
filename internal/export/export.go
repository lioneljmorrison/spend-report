// Package export reads a bank export of transactions.
package export

import (
	"encoding/csv"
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

// Read returns every transaction in the export, in file order.
// It returns a non-nil error when a row or the reader cannot be read.
func Read(r io.Reader) ([]Transaction, error) {
	csvr := csv.NewReader(r)
	csvr.TrimLeadingSpace = true // spaces before a quoted value too
	csvr.FieldsPerRecord = 3

	if _, err := csvr.Read(); err != nil { // the first row is the header, not a transaction
		return nil, fmt.Errorf("export: reading header: %w", err)
	}

	var tx []Transaction
	for {
		rec, err := csvr.Read()
		if err == io.EOF {
			return tx, nil
		}
		if err != nil {
			return nil, fmt.Errorf("export: reading row %d: %w", len(tx)+2, err)
		}
		tr, err := parseRow(rec)
		if err != nil {
			return nil, err
		}
		tx = append(tx, tr)
	}
}

func parseRow(rec []string) (Transaction, error) {
	date, err := parseDate(strings.TrimSpace(rec[0]))
	if err != nil {
		return Transaction{}, err
	}
	amount, err := parseAmount(strings.TrimSpace(rec[2]))
	if err != nil {
		return Transaction{}, err
	}
	return Transaction{
		Date:        date,
		Description: strings.TrimSpace(rec[1]),
		Amount:      amount,
	}, nil
}

// parseDate reads a strict YYYY-MM-DD date at midnight UTC.
func parseDate(s string) (time.Time, error) {
	if len(s) != 10 || s[4] != '-' || s[7] != '-' || !isDigits(s[:4]) || !isDigits(s[5:7]) || !isDigits(s[8:10]) {
		return time.Time{}, fmt.Errorf("export: bad date %q", s)
	}
	year, _ := strconv.Atoi(s[:4])
	month, _ := strconv.Atoi(s[5:7])
	day, _ := strconv.Atoi(s[8:10])
	date := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if date.Year() != year || int(date.Month()) != month || date.Day() != day {
		return time.Time{}, fmt.Errorf("export: bad date %q", s)
	}
	return date, nil
}

// parseAmount reads an amount as whole hundredths with integers only:
// an optional minus sign, digits, and optionally a point with one or two digits.
func parseAmount(s string) (int64, error) {
	orig := s
	negative := false
	if strings.HasPrefix(s, "-") {
		negative = true
		s = s[1:]
	}
	whole, frac, hasFrac := strings.Cut(s, ".")
	if whole == "" || !isDigits(whole) {
		return 0, fmt.Errorf("export: bad amount %q", orig)
	}
	if hasFrac && (len(frac) < 1 || len(frac) > 2 || !isDigits(frac)) {
		return 0, fmt.Errorf("export: bad amount %q", orig)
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
		return 0, fmt.Errorf("export: bad amount %q: %w", orig, err)
	}
	return amount, nil
}

func isDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
