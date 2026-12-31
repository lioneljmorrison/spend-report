// Package export reads a bank export of transactions.
package export

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lioneljmorrison/spend-report/internal/csvrow"
)

// Transaction is one row of a bank export.
type Transaction struct {
	Date        time.Time // midnight UTC on the day
	Description string
	Amount      int64 // in cents; negative is money spent
}

// Skipped is a row that could not be read.
type Skipped struct {
	Line   int // line of the file the row starts on, counting from 1
	Reason string
}

// headerNames are the required column names in order. Read checks the first
// row's parsed column names against them, so a header with quotes or spaces
// around its names is accepted.
var headerNames = []string{"Date", "Description", "Amount"}

// Read reads a whole bank export.
//
// Every row comes back either as a Transaction or as a Skipped row with its
// line and the reason it could not be read. A file that is not an export, or
// that cannot be read to its end, is an error and nothing else is returned.
func Read(r io.Reader) ([]Transaction, []Skipped, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, nil, fmt.Errorf("export: reading the file: %w", err)
	}
	rows := csvrow.NewReader(data)

	// The shared reader passes over blank lines, so the header must also be
	// checked to be on line 1.
	head, ok := rows.Next()
	if !ok || head.Line != 1 || head.BadQuoting || !slices.Equal(head.Fields, headerNames) {
		return nil, nil, fmt.Errorf("export: not a bank export: first line is not the header %q", strings.Join(headerNames, ","))
	}

	var txs []Transaction
	var skipped []Skipped
	for {
		row, ok := rows.Next()
		if !ok {
			break
		}
		if row.BadQuoting {
			skipped = append(skipped, Skipped{Line: row.Line, Reason: "bad quoting"})
			continue
		}
		fields := row.Fields
		if len(fields) != 3 {
			skipped = append(skipped, Skipped{Line: row.Line, Reason: fmt.Sprintf("expected 3 columns, found %d", len(fields))})
			continue
		}
		date, dateOK := parseDate(fields[0])
		if !dateOK {
			skipped = append(skipped, Skipped{Line: row.Line, Reason: fmt.Sprintf("bad date %q", fields[0])})
			continue
		}
		amount, amountOK := parseAmount(fields[2])
		if !amountOK {
			skipped = append(skipped, Skipped{Line: row.Line, Reason: fmt.Sprintf("bad amount %q", fields[2])})
			continue
		}
		txs = append(txs, Transaction{Date: date, Description: fields[1], Amount: amount})
	}
	return txs, skipped, nil
}

// parseDate reads YYYY-MM-DD with all its zeros and checks it is a real day.
func parseDate(s string) (time.Time, bool) {
	if len(s) != 10 || s[4] != '-' || s[7] != '-' {
		return time.Time{}, false
	}
	for _, i := range []int{0, 1, 2, 3, 5, 6, 8, 9} {
		if s[i] < '0' || s[i] > '9' {
			return time.Time{}, false
		}
	}
	year, _ := strconv.Atoi(s[0:4])
	month, _ := strconv.Atoi(s[5:7])
	day, _ := strconv.Atoi(s[8:10])
	t := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if t.Year() != year || int(t.Month()) != month || t.Day() != day {
		return time.Time{}, false // not a real calendar day
	}
	return t, true
}

// parseAmount reads an optional minus sign, digits, and optionally a point
// with one or two digits, and returns the whole cents. It never goes through
// a float, so amounts past 2^53 stay exact.
func parseAmount(s string) (int64, bool) {
	neg := false
	if strings.HasPrefix(s, "-") {
		neg = true
		s = s[1:]
	}
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 {
		return 0, false // no digits at all
	}
	whole, frac := s[:i], ""
	if i < len(s) {
		if s[i] != '.' {
			return 0, false
		}
		j := i + 1
		for j < len(s) && s[j] >= '0' && s[j] <= '9' {
			j++
		}
		if j == i+1 || j > i+3 { // the point needs one or two digits
			return 0, false
		}
		frac = s[i+1 : j]
		if j != len(s) {
			return 0, false
		}
	}
	for len(frac) < 2 {
		frac += "0"
	}
	digits := strings.TrimLeft(whole+frac, "0")
	if digits == "" {
		return 0, true
	}
	if neg {
		digits = "-" + digits // keep the full signed range, including MinInt64
	}
	cents, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return 0, false // the cents do not fit in an int64
	}
	return cents, true
}
