// Package bankexport reads transactions from a bank export CSV file.
package bankexport

import (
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

// Read reads every transaction in the bank export CSV, in record order.
// It returns an error if the header or any row is malformed.
func Read(r io.Reader) ([]Transaction, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1 // Validate field counts here, treating blank lines as no row.

	fields, err := cr.Read()
	if err != nil {
		return nil, fmt.Errorf("bankexport: read header: %w", err)
	}
	if !isHeader(fields) {
		return nil, fmt.Errorf("bankexport: invalid header %q, want Date,Description,Amount", fields)
	}

	var transactions []Transaction
	for {
		fields, err := cr.Read()
		if errors.Is(err, io.EOF) {
			return transactions, nil
		}
		if err != nil {
			return nil, fmt.Errorf("bankexport: read row: %w", err)
		}
		if isBlankRecord(fields) {
			continue
		}
		if len(fields) != len(header) {
			return nil, fmt.Errorf("bankexport: row has %d fields, want %d", len(fields), len(header))
		}

		tx, err := parseTransaction(fields)
		if err != nil {
			line, _ := cr.FieldPos(0)
			return nil, fmt.Errorf("bankexport: line %d: %w", line, err)
		}
		transactions = append(transactions, tx)
	}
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

func isBlankRecord(fields []string) bool {
	return len(fields) == 1 && strings.TrimSpace(fields[0]) == ""
}

func parseTransaction(fields []string) (Transaction, error) {
	date, err := parseDate(strings.TrimSpace(fields[0]))
	if err != nil {
		return Transaction{}, err
	}
	cents, err := parseAmountCents(strings.TrimSpace(fields[2]))
	if err != nil {
		return Transaction{}, err
	}
	return Transaction{
		Date:        date,
		Description: strings.TrimSpace(fields[1]),
		AmountCents: cents,
	}, nil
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
