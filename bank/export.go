// Package bank reads bank export CSV files into transactions.
package bank

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math/big"
	"os"
	"strings"
	"time"
)

// Transaction is a single row of a bank export. AmountCents is the exact
// signed amount in cents, negative for money spent.
type Transaction struct {
	Date        time.Time
	Description string
	AmountCents *big.Int
}

// SkippedRow is a row of a bank export that could not be read.
type SkippedRow struct {
	Line   int    // the line of the file the row starts on; the first line is 1
	Reason string // why it could not be read
}

var header = []string{"Date", "Description", "Amount"}

// ReadExport opens the named bank export and returns its transactions together
// with the rows that could not be read and why.
func ReadExport(path string) ([]Transaction, []SkippedRow, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	transactions, skipped, readErr := readExport(f)
	closeErr := f.Close()
	if readErr != nil {
		return nil, nil, readErr
	}
	if closeErr != nil {
		return nil, nil, closeErr
	}
	return transactions, skipped, nil
}

func readExport(r io.Reader) ([]Transaction, []SkippedRow, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, nil, err
	}
	lines := splitLines(data)

	// The header is a single row, and an invalid or missing header is a file
	// error rather than a skipped row.
	i := 0
	for i < len(lines) && len(lines[i].text) == 0 {
		i++
	}
	if i >= len(lines) {
		return nil, nil, errors.New("bank: invalid export header")
	}
	fields, next, ok := parseRow(lines, i)
	if !ok || len(fields) != len(header) {
		return nil, nil, errors.New("bank: invalid export header")
	}
	for j, want := range header {
		if strings.Trim(fields[j], " ") != want {
			return nil, nil, errors.New("bank: invalid export header")
		}
	}
	i = next

	var transactions []Transaction
	var skipped []SkippedRow
	for i < len(lines) {
		if len(lines[i].text) == 0 {
			i++
			continue
		}
		start := i
		fields, next, ok := parseRow(lines, start)
		if !ok {
			skipped = append(skipped, SkippedRow{
				Line:   lines[start].num,
				Reason: "bank: broken quotes",
			})
			i = start + 1
			continue
		}
		i = next
		line := lines[start].num
		if len(fields) != len(header) {
			skipped = append(skipped, SkippedRow{
				Line:   line,
				Reason: fmt.Sprintf("expected %d columns, found %d", len(header), len(fields)),
			})
			continue
		}
		dateText := strings.Trim(fields[0], " ")
		date, err := time.Parse(time.DateOnly, dateText)
		if err != nil {
			skipped = append(skipped, SkippedRow{
				Line:   line,
				Reason: `bad date "` + dateText + `"`,
			})
			continue
		}
		amountText := strings.Trim(fields[2], " ")
		cents, err := parseAmount(amountText)
		if err != nil {
			skipped = append(skipped, SkippedRow{
				Line:   line,
				Reason: `bad amount "` + amountText + `"`,
			})
			continue
		}
		transactions = append(transactions, Transaction{
			Date:        date,
			Description: strings.Trim(fields[1], " "),
			AmountCents: cents,
		})
	}
	return transactions, skipped, nil
}

// parseAmount converts an amount written as digits with an optional leading
// minus and an optional point with one or two fractional digits to cents.
func parseAmount(s string) (*big.Int, error) {
	invalid := errors.New("bank: invalid amount")
	negative := false
	if strings.HasPrefix(s, "-") {
		negative = true
		s = s[1:]
	}
	dot := -1
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '.':
			if dot >= 0 {
				return nil, invalid
			}
			dot = i
		case s[i] >= '0' && s[i] <= '9':
		default:
			return nil, invalid
		}
	}
	whole, fraction := s, ""
	if dot >= 0 {
		whole, fraction = s[:dot], s[dot+1:]
		if len(fraction) < 1 || len(fraction) > 2 {
			return nil, invalid
		}
	}
	if whole == "" {
		return nil, invalid
	}
	if len(fraction) == 0 {
		fraction = "00"
	} else if len(fraction) == 1 {
		fraction += "0"
	}
	cents, ok := new(big.Int).SetString(whole+fraction, 10)
	if !ok {
		return nil, invalid
	}
	if negative {
		cents.Neg(cents)
	}
	return cents, nil
}

// sourceLine is one line of the export, without its line ending.
type sourceLine struct {
	text string
	num  int // 1-based line number in the file
}

// splitLines splits the input at \n or \r\n, keeping a \r that is not followed
// by \n as part of the line, except for a single trailing \r at end of input.
func splitLines(data []byte) []sourceLine {
	var lines []sourceLine
	for num := 1; len(data) > 0; num++ {
		idx := bytes.IndexByte(data, '\n')
		if idx < 0 {
			// As in encoding/csv, drop a single trailing \r before EOF.
			// Lone \r characters elsewhere stay part of the line.
			if data[len(data)-1] == '\r' {
				data = data[:len(data)-1]
			}
			lines = append(lines, sourceLine{text: string(data), num: num})
			break
		}
		text := data[:idx]
		if len(text) > 0 && text[len(text)-1] == '\r' {
			text = text[:len(text)-1]
		}
		lines = append(lines, sourceLine{text: string(text), num: num})
		data = data[idx+1:]
	}
	return lines
}

type rowState int

const (
	fieldStart rowState = iota
	inQuotes
	afterClosingQuote
	inUnquoted
)

// parseRow reads one row starting at lines[start] and reports the index of the
// first line after it. Spaces immediately outside quoted fields are ignored,
// and a sound quoted value may span several lines. It returns false when the
// row has broken quotes.
func parseRow(lines []sourceLine, start int) ([]string, int, bool) {
	var fields []string
	var field []byte
	var pending []byte // spaces just outside quotes
	quoted := false
	state := fieldStart

	finishField := func() {
		if quoted {
			fields = append(fields, string(field))
		} else {
			fields = append(fields, string(append(pending, field...)))
		}
		pending = pending[:0]
		field = field[:0]
		quoted = false
		state = fieldStart
	}

	for lineIdx := start; lineIdx < len(lines); lineIdx++ {
		text := lines[lineIdx].text
		for pos := 0; pos <= len(text); pos++ {
			atEnd := pos == len(text)
			var b byte
			if !atEnd {
				b = text[pos]
			}
			switch state {
			case fieldStart:
				if atEnd {
					finishField()
					return fields, lineIdx + 1, true
				}
				switch {
				case b == ' ':
					pending = append(pending, b)
				case b == '"':
					pending = pending[:0]
					quoted = true
					state = inQuotes
				case b == ',':
					finishField()
				default:
					field = append(field, pending...)
					pending = pending[:0]
					field = append(field, b)
					state = inUnquoted
				}
			case inQuotes:
				if atEnd {
					// The line break is inside the quoted value; go on with
					// the next line.
					field = append(field, '\n')
					break
				}
				if b != '"' {
					field = append(field, b)
					break
				}
				if pos+1 < len(text) {
					switch text[pos+1] {
					case '"':
						field = append(field, '"')
						pos++
					case ',':
						finishField()
						pos++ // consume the comma after the closing quote
					case ' ':
						state = afterClosingQuote
						pending = pending[:0]
					default:
						return nil, 0, false
					}
				} else {
					finishField()
					return fields, lineIdx + 1, true
				}
			case afterClosingQuote:
				if atEnd {
					finishField()
					return fields, lineIdx + 1, true
				}
				switch {
				case b == ' ':
					pending = append(pending, b)
				case b == ',':
					finishField()
				default:
					return nil, 0, false
				}
			case inUnquoted:
				if atEnd {
					finishField()
					return fields, lineIdx + 1, true
				}
				switch {
				case b == '"':
					return nil, 0, false
				case b == ',':
					finishField()
				default:
					field = append(field, b)
				}
			}
		}
	}
	// Reached the end of the file with a quote still open.
	return nil, 0, false
}
