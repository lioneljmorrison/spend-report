// Package export reads bank export CSV files into transactions.
package export

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// Transaction is a single row of a bank export.
type Transaction struct {
	Date        time.Time
	Description string
	Amount      int64 // cents; negative is money spent
}

// Read reads a whole bank export from r, skipping the header row.
func Read(r io.Reader) ([]Transaction, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = 3

	if _, err := cr.Read(); err != nil {
		if err == io.EOF {
			return nil, nil
		}
		return nil, err
	}

	var transactions []Transaction
	for {
		record, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}

		date, err := time.Parse("2006-01-02", strings.TrimSpace(record[0]))
		if err != nil {
			return nil, err
		}
		amount, err := parseCents(strings.TrimSpace(record[2]))
		if err != nil {
			return nil, err
		}

		transactions = append(transactions, Transaction{
			Date:        date.UTC(),
			Description: strings.TrimSpace(record[1]),
			Amount:      amount,
		})
	}
	return transactions, nil
}

// parseCents parses an amount of the form [-]digits[.d|dd] into exact cents.
func parseCents(s string) (int64, error) {
	invalid := fmt.Errorf("invalid amount %q", s)
	if s == "" {
		return 0, invalid
	}

	neg := false
	if s[0] == '-' {
		neg = true
		s = s[1:]
	}
	whole, frac, hasDot := strings.Cut(s, ".")
	if whole == "" || !allDigits(whole) {
		return 0, invalid
	}
	if !hasDot {
		frac = "00"
	} else {
		if len(frac) < 1 || len(frac) > 2 || !allDigits(frac) {
			return 0, invalid
		}
		if len(frac) == 1 {
			frac += "0"
		}
	}

	cents, err := strconv.ParseInt(whole+frac, 10, 64)
	if err != nil {
		return 0, invalid
	}
	if neg {
		cents = -cents
	}
	return cents, nil
}

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
