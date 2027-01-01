// Package export reads bank exports into transactions.
package export

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"time"
)

// Transaction is one row of a bank export.
type Transaction struct {
	Date        time.Time // midnight UTC on the day in the export
	Description string    // without the spaces around it, otherwise as written
	Amount      int64     // in cents; negative is money spent, positive is money coming in
}

const dateLayout = "2006-01-02"

// readerErrors remembers the first non-EOF error from the input while passing
// bytes and errors through unchanged to encoding/csv.
type readerErrors struct {
	r   io.Reader
	err error
}

func (c *readerErrors) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if err != nil && err != io.EOF && c.err == nil {
		c.err = err
	}
	return n, err
}

// Skipped is one data row that could not be read as a transaction.
type Skipped struct {
	Line   int    // one-based physical line where the record starts
	Reason string // why the row was skipped
}

// Read reads a bank export and returns its transactions and skipped rows in the
// order of the file. A bad date, bad amount, or wrong column count skips only
// that row. Broken quoting in a data row is reported as a skipped record with
// the line where the record starts and the text of the CSV error, and reading
// resumes with the next record returned by encoding/csv. An unclosed quote can
// consume the rest of the input as one skipped record. An invalid header or an
// input failure is fatal.
func Read(r io.Reader) ([]Transaction, []Skipped, error) {
	in := &readerErrors{r: r}
	cr := csv.NewReader(in)
	cr.TrimLeadingSpace = true
	cr.FieldsPerRecord = 3

	// The first record is the header, not a transaction. Any three names are
	// accepted, but a wrong field count or broken quoting is fatal.
	_, err := cr.Read()
	if in.err != nil {
		return nil, nil, in.err
	}
	if err == io.EOF {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}

	// From here on, wrong column counts are reported per row rather than
	// stopping the reader.
	cr.FieldsPerRecord = -1

	var transactions []Transaction
	var skipped []Skipped
	for {
		record, err := cr.Read()
		if in.err != nil {
			return nil, nil, in.err
		}
		if err == io.EOF {
			return transactions, skipped, nil
		}
		var pe *csv.ParseError
		if errors.As(err, &pe) {
			skipped = append(skipped, Skipped{
				Line:   pe.StartLine,
				Reason: err.Error(),
			})
			continue
		}
		if err != nil {
			return nil, nil, err
		}

		line, _ := cr.FieldPos(0)
		if len(record) != 3 {
			skipped = append(skipped, Skipped{
				Line:   line,
				Reason: fmt.Sprintf("expected 3 columns, found %d", len(record)),
			})
			continue
		}

		dateText := strings.TrimSpace(record[0])
		date, err := time.Parse(dateLayout, dateText)
		if err != nil {
			skipped = append(skipped, Skipped{
				Line:   line,
				Reason: fmt.Sprintf("bad date %q", dateText),
			})
			continue
		}
		amountText := strings.TrimSpace(record[2])
		amount, err := parseCents(amountText)
		if err != nil {
			skipped = append(skipped, Skipped{
				Line:   line,
				Reason: fmt.Sprintf("bad amount %q", amountText),
			})
			continue
		}
		transactions = append(transactions, Transaction{
			Date:        date,
			Description: strings.TrimSpace(record[1]),
			Amount:      amount,
		})
	}
}

// parseCents turns an export amount into whole cents using integer arithmetic only.
func parseCents(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, errors.New("empty amount")
	}

	negative := false
	if s[0] == '-' {
		negative = true
		s = s[1:]
	}

	whole, frac := s, ""
	if i := strings.IndexByte(s, '.'); i >= 0 {
		whole, frac = s[:i], s[i+1:]
		if len(frac) < 1 || len(frac) > 2 || !allDigits(frac) {
			return 0, errors.New("invalid fractional digits")
		}
	}
	if whole == "" || !allDigits(whole) {
		return 0, errors.New("invalid whole digits")
	}

	var fracCents int64
	if len(frac) == 1 {
		fracCents = int64(frac[0]-'0') * 10
	} else if len(frac) == 2 {
		fracCents = int64(frac[0]-'0')*10 + int64(frac[1]-'0')
	}

	// math.MaxInt64 / 100 is 92233720368547758, leaving 7 fractional cents for
	// positive amounts and 8 for negative ones.
	const maxWhole = math.MaxInt64 / 100
	maxFrac := int64(math.MaxInt64 % 100)
	if negative {
		maxFrac = -(math.MinInt64 % 100)
	}

	var wholeCents int64
	for i := 0; i < len(whole); i++ {
		digit := int64(whole[i] - '0')
		if wholeCents > (maxWhole-digit)/10 {
			return 0, errors.New("amount out of range")
		}
		wholeCents = wholeCents*10 + digit
	}
	if wholeCents == maxWhole && fracCents > maxFrac {
		return 0, errors.New("amount out of range")
	}

	if negative {
		return -wholeCents*100 - fracCents, nil
	}
	return wholeCents*100 + fracCents, nil
}

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
