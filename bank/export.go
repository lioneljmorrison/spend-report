// Package bank reads bank export CSV files into transactions.
package bank

import (
	"bufio"
	"encoding/csv"
	"errors"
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

var header = []string{"Date", "Description", "Amount"}

// ReadExport opens the named bank export and decodes all of its transactions.
func ReadExport(path string) ([]Transaction, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	transactions, readErr := readExport(f)
	closeErr := f.Close()
	if readErr != nil {
		return nil, readErr
	}
	if closeErr != nil {
		return nil, closeErr
	}
	return transactions, nil
}

func readExport(r io.Reader) ([]Transaction, error) {
	cr := csv.NewReader(&exportReader{br: bufio.NewReader(r)})
	cr.FieldsPerRecord = len(header)

	fields, err := cr.Read()
	if err != nil {
		return nil, err
	}
	for i, want := range header {
		if strings.Trim(fields[i], " ") != want {
			return nil, errors.New("bank: invalid export header")
		}
	}

	var transactions []Transaction
	for {
		fields, err := cr.Read()
		if errors.Is(err, io.EOF) {
			return transactions, nil
		}
		if err != nil {
			return nil, err
		}
		if len(fields) != len(header) {
			return nil, errors.New("bank: invalid transaction record")
		}
		date, err := time.Parse(time.DateOnly, strings.Trim(fields[0], " "))
		if err != nil {
			return nil, err
		}
		cents, err := parseAmount(strings.Trim(fields[2], " "))
		if err != nil {
			return nil, err
		}
		transactions = append(transactions, Transaction{
			Date:        date,
			Description: strings.Trim(fields[1], " "),
			AmountCents: cents,
		})
	}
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

type cleanState int

const (
	fieldStart cleanState = iota
	inQuotes
	afterClosingQuote
	inUnquoted
)

// exportReader removes spaces immediately outside quoted fields so that a
// strict encoding/csv reader accepts them. Everything else is passed through
// unchanged; the reader tracks quote pairs itself so commas, line breaks, and
// doubled quotes inside a quoted field are never mistaken for field boundaries.
type exportReader struct {
	br      *bufio.Reader
	state   cleanState
	pending []byte
	out     []byte
	done    bool
}

func (e *exportReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for len(e.out) == 0 && !e.done {
		if err := e.step(); err != nil {
			return 0, err
		}
	}
	if len(e.out) == 0 {
		return 0, io.EOF
	}
	n := copy(p, e.out)
	e.out = e.out[n:]
	return n, nil
}

func (e *exportReader) step() error {
	switch e.state {
	case fieldStart:
		b, err := e.br.ReadByte()
		if err != nil {
			if errors.Is(err, io.EOF) {
				e.out = append(e.out, e.pending...)
				e.pending = e.pending[:0]
				e.done = true
				return nil
			}
			return err
		}
		if b == ' ' {
			e.pending = append(e.pending, b)
			return nil
		}
		if b == '"' {
			e.pending = e.pending[:0]
			e.out = append(e.out, '"')
			e.state = inQuotes
		} else if b == ',' || b == '\r' || b == '\n' {
			e.out = append(e.out, e.pending...)
			e.pending = e.pending[:0]
			e.out = append(e.out, b)
		} else {
			e.out = append(e.out, e.pending...)
			e.pending = e.pending[:0]
			e.out = append(e.out, b)
			e.state = inUnquoted
		}
	case inQuotes:
		b, err := e.br.ReadByte()
		if err != nil {
			if errors.Is(err, io.EOF) {
				// Leave the unclosed quote for encoding/csv to reject.
				e.done = true
				return nil
			}
			return err
		}
		if b != '"' {
			e.out = append(e.out, b)
			return nil
		}
		next, err := e.br.ReadByte()
		if err != nil {
			if !errors.Is(err, io.EOF) {
				return err
			}
			e.out = append(e.out, '"')
			e.state = afterClosingQuote
			return nil
		}
		if next == '"' {
			e.out = append(e.out, '"', '"')
			return nil
		}
		if err := e.br.UnreadByte(); err != nil {
			return err
		}
		e.out = append(e.out, '"')
		e.state = afterClosingQuote
	case afterClosingQuote:
		b, err := e.br.ReadByte()
		if err != nil {
			if errors.Is(err, io.EOF) {
				e.pending = e.pending[:0]
				e.done = true
				return nil
			}
			return err
		}
		if b == ' ' {
			e.pending = append(e.pending, b)
			return nil
		}
		if b == ',' || b == '\r' || b == '\n' {
			e.pending = e.pending[:0]
			e.out = append(e.out, b)
			e.state = fieldStart
			return nil
		}
		e.out = append(e.out, e.pending...)
		e.pending = e.pending[:0]
		e.out = append(e.out, b)
		e.state = inUnquoted
	case inUnquoted:
		b, err := e.br.ReadByte()
		if err != nil {
			if errors.Is(err, io.EOF) {
				e.done = true
				return nil
			}
			return err
		}
		e.out = append(e.out, b)
		if b == ',' || b == '\r' || b == '\n' {
			e.state = fieldStart
		}
	}
	return nil
}
