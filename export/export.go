// Package export reads bank export CSV files into transactions.
package export

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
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
	rec := &sourceErrorRecorder{r: r}
	cr := csv.NewReader(&spacedQuoteReader{src: rec, fieldStart: true})
	cr.FieldsPerRecord = -1

	header, err := cr.Read()
	if rec.err != nil {
		return nil, nil, rec.join(err)
	}
	if err == io.EOF {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	if len(header) != 3 {
		return nil, nil, fmt.Errorf("expected 3 columns in header, found %d", len(header))
	}

	var transactions []Transaction
	var skipped []SkippedRow
	for {
		record, err := cr.Read()
		if rec.err != nil {
			return nil, nil, rec.join(err)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			var parseErr *csv.ParseError
			if errors.As(err, &parseErr) {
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

// sourceErrorRecorder wraps an io.Reader and records the last non-EOF error it
// returned. encoding/csv may replace or swallow a read error, so Read checks the
// recorder to tell source failures apart from CSV parse errors.
type sourceErrorRecorder struct {
	r   io.Reader
	err error
}

func (rec *sourceErrorRecorder) Read(p []byte) (int, error) {
	n, err := rec.r.Read(p)
	if err != nil && err != io.EOF {
		rec.err = err
	}
	return n, err
}

func (rec *sourceErrorRecorder) join(err error) error {
	if rec.err == nil || errors.Is(err, rec.err) {
		return err
	}
	return errors.Join(err, rec.err)
}

// spacedQuoteReader removes whitespace outside quoted fields between the start
// of a field and its opening quote, and between a closing quote and a comma,
// record ending, or EOF. Bytes inside quoted fields and all newlines are kept
// verbatim, so strict CSV decoding, quoted contents, and physical line numbers
// are preserved.
type spacedQuoteReader struct {
	src io.Reader

	buf     []byte // unprocessed input
	eof     bool
	readErr error // non-EOF error from src, awaiting one delivery

	out     []byte // normalized bytes ready for the caller
	pending []byte // whitespace outside quotes awaiting a following delimiter

	quoted     bool // currently inside a quoted field
	fieldStart bool // at the beginning of a field
	afterQuote bool // just closed a quoted field
	badLine    bool // current physical line has invalid quoting

	emptyReads int // consecutive (0, nil) reads from src
}

const maxEmptyReads = 100

func (s *spacedQuoteReader) Read(p []byte) (int, error) {
	for {
		if len(s.out) > 0 {
			n := copy(p, s.out)
			s.out = s.out[n:]
			if len(s.out) == 0 {
				s.out = s.out[:0]
			}
			return n, nil
		}
		if s.advance() {
			continue
		}
		// Trailing whitespace at EOF is dropped only after a closing quote.
		if !s.quoted && !s.afterQuote && len(s.pending) > 0 {
			s.out = append(s.out, s.pending...)
			s.pending = s.pending[:0]
			continue
		}
		if s.readErr != nil {
			// Hand the source error to the caller once, then stop reading src
			// and report EOF on every later call. Repeating a read error such
			// as bufio.ErrBufferFull would make callers retry forever.
			err := s.readErr
			s.readErr = nil
			s.eof = true
			return 0, err
		}
		return 0, io.EOF
	}
}

// fill pulls more input from src, saving any non-EOF read error for one later
// delivery and never reading src again after an error.
//
// A (0, nil) read is no progress, not EOF: it is retried until the source
// makes progress, returns an error, or repeatedly stalls.
func (s *spacedQuoteReader) fill() {
	for !s.eof && s.readErr == nil {
		var chunk [4096]byte
		n, err := s.src.Read(chunk[:])
		if n > 0 {
			s.buf = append(s.buf, chunk[:n]...)
			s.emptyReads = 0
		} else if err == nil {
			s.emptyReads++
			if s.emptyReads >= maxEmptyReads {
				s.readErr = io.ErrNoProgress
				return
			}
			continue
		}
		if err != nil {
			if err == io.EOF {
				s.eof = true
			} else {
				s.readErr = err
			}
		}
		return
	}
}

// nextRune decodes the first rune of the buffered input, reading more bytes if
// the rune is incomplete. It reports false once the input is exhausted.
func (s *spacedQuoteReader) nextRune() (rune, int, bool) {
	for {
		if len(s.buf) == 0 && (s.eof || s.readErr != nil) {
			return 0, 0, false
		}
		if len(s.buf) > 0 && (utf8.FullRune(s.buf) || s.eof || s.readErr != nil) {
			break
		}
		before := len(s.buf)
		s.fill()
		if len(s.buf) == before && !s.eof && s.readErr == nil {
			break // source made no progress; decode what is available
		}
	}
	if len(s.buf) == 0 {
		return 0, 0, false
	}
	r, size := utf8.DecodeRune(s.buf)
	return r, size, true
}

// advance consumes one rune, updating state and queuing normalized bytes.
// It reports whether it consumed anything.
func (s *spacedQuoteReader) advance() bool {
	r, size, ok := s.nextRune()
	if !ok {
		return false
	}

	switch {
	case r == '\n':
		s.buf = s.buf[size:]
		if s.quoted {
			s.out = append(s.out, '\n')
		} else {
			if !s.afterQuote {
				s.out = append(s.out, s.pending...)
			}
			s.pending = s.pending[:0]
			s.out = append(s.out, '\n')
			s.fieldStart = true
			s.afterQuote = false
			s.badLine = false
		}
	case s.quoted && r == '"':
		s.buf = s.buf[size:]
		s.out = append(s.out, '"')
		if r2, _, ok2 := s.nextRune(); ok2 && r2 == '"' {
			s.buf = s.buf[1:] // doubled quote inside the field
			s.out = append(s.out, '"')
		} else {
			s.quoted = false
			s.afterQuote = true
		}
	case s.quoted:
		raw := s.buf[:size]
		s.buf = s.buf[size:]
		s.out = append(s.out, raw...)
	case isBoundarySpace(r):
		raw := s.buf[:size]
		s.buf = s.buf[size:]
		s.pending = append(s.pending, raw...)
	case r == '"':
		s.buf = s.buf[1:]
		if s.fieldStart && !s.badLine {
			s.pending = s.pending[:0]
			s.out = append(s.out, '"')
			s.quoted = true
			s.fieldStart = false
			s.afterQuote = false
		} else {
			s.out = append(s.out, s.pending...)
			s.pending = s.pending[:0]
			s.out = append(s.out, '"')
			s.fieldStart = false
			s.afterQuote = false
			s.badLine = true
		}
	case r == ',':
		s.buf = s.buf[1:]
		if !s.afterQuote {
			s.out = append(s.out, s.pending...)
		}
		s.pending = s.pending[:0]
		s.out = append(s.out, ',')
		s.fieldStart = true
		s.afterQuote = false
	default:
		raw := s.buf[:size]
		s.buf = s.buf[size:]
		s.out = append(s.out, s.pending...)
		s.pending = s.pending[:0]
		s.out = append(s.out, raw...)
		s.fieldStart = false
		if s.afterQuote {
			s.badLine = true
		}
		s.afterQuote = false
	}
	return true
}

func isBoundarySpace(r rune) bool {
	return r != '\n' && unicode.IsSpace(r)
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
