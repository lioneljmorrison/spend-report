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

// SkippedRow reports one data record that could not be read.
type SkippedRow struct {
	Line   int    // 1-based line where the record starts
	Reason string // why the record was rejected
}

// Read reads a whole bank export from r, skipping the header row and any data
// records that cannot be read. It returns the usable transactions and one
// SkippedRow for each rejected data record, in input order.
func Read(r io.Reader) ([]Transaction, []SkippedRow, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1

	header, err := cr.Read()
	if err != nil {
		if err == io.EOF {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	if len(header) != 3 {
		return nil, nil, fmt.Errorf("expected 3 columns in header, found %d", len(header))
	}

	var transactions []Transaction
	var skipped []SkippedRow
	for {
		record, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			parseErr, ok := err.(*csv.ParseError)
			if ok {
				skipped = append(skipped, SkippedRow{
					Line:   parseErr.StartLine,
					Reason: fmt.Sprintf("bad CSV: %s", parseErr.Err.Error()),
				})
				continue
			}
			return nil, nil, err
		}

		line, _ := cr.FieldPos(0)
		if len(record) != 3 {
			skipped = append(skipped, SkippedRow{
				Line:   line,
				Reason: fmt.Sprintf("expected 3 columns, found %d", len(record)),
			})
			continue
		}

		dateText := strings.TrimSpace(record[0])
		date, err := time.Parse("2006-01-02", dateText)
		if err != nil {
			skipped = append(skipped, SkippedRow{
				Line:   line,
				Reason: fmt.Sprintf("bad date %q", dateText),
			})
			continue
		}

		amountText := strings.TrimSpace(record[2])
		amount, err := parseCents(amountText)
		if err != nil {
			skipped = append(skipped, SkippedRow{
				Line:   line,
				Reason: fmt.Sprintf("bad amount %q", amountText),
			})
			continue
		}

		transactions = append(transactions, Transaction{
			Date:        date.UTC(),
			Description: strings.TrimSpace(record[1]),
			Amount:      amount,
		})
	}
	return transactions, skipped, nil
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

	centsText := whole + frac
	if neg {
		centsText = "-" + centsText
	}
	cents, err := strconv.ParseInt(centsText, 10, 64)
	if err != nil {
		return 0, invalid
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
