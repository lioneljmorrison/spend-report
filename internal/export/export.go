// Package export reads a bank export of transactions.
package export

import (
	"bytes"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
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

// headerLine spells out the required column names in order, which Read checks
// against the first row's parsed values.
const headerLine = "Date,Description,Amount"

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
	p := &parser{data: data, line: 1}

	head, ok, end := p.parseLine()
	if !ok || len(head) != 3 || head[0] != "Date" || head[1] != "Description" || head[2] != "Amount" {
		return nil, nil, fmt.Errorf("export: not a bank export: first line is not the header %q", headerLine)
	}
	p.skipLine(end)

	var txs []Transaction
	var skipped []Skipped
	for p.pos < len(p.data) {
		start, startLine := p.pos, p.line
		lineEnd := p.physicalLineEnd(start)
		if isBlank(p.data[start:lineEnd], lineEnd < len(p.data)) {
			p.pos, p.line = lineEnd+1, startLine+1
			continue
		}
		fields, ok, end := p.parseLine()
		if !ok {
			skipped = append(skipped, Skipped{Line: startLine, Reason: "bad quoting"})
			// Only the line the row starts on is lost; reading resumes on
			// the very next line, however far the open quote seemed to run.
			p.pos, p.line = lineEnd+1, startLine+1
			continue
		}
		p.skipLine(end)
		if len(fields) != 3 {
			skipped = append(skipped, Skipped{Line: startLine, Reason: fmt.Sprintf("expected 3 columns, found %d", len(fields))})
			continue
		}
		date, dateOK := parseDate(fields[0])
		if !dateOK {
			skipped = append(skipped, Skipped{Line: startLine, Reason: fmt.Sprintf("bad date %q", fields[0])})
			continue
		}
		amount, amountOK := parseAmount(fields[2])
		if !amountOK {
			skipped = append(skipped, Skipped{Line: startLine, Reason: fmt.Sprintf("bad amount %q", fields[2])})
			continue
		}
		txs = append(txs, Transaction{Date: date, Description: fields[1], Amount: amount})
	}
	return txs, skipped, nil
}

// parser walks the bytes of an export, keeping the line the position is on.
type parser struct {
	data []byte
	pos  int
	line int // the line number of data[pos], counting from 1
}

// parseLine parses the logical line that starts at p.pos. It returns the
// values of its columns, whether the quoting is sound, and the index of the
// line ending (len(data) at the end of the file). It does not move p.
func (p *parser) parseLine() (fields []string, ok bool, end int) {
	i := p.pos
	for {
		value, next, fieldOK := parseField(p.data, i)
		if !fieldOK {
			return nil, false, 0
		}
		fields = append(fields, value)
		if next >= len(p.data) || p.data[next] != ',' {
			return fields, true, next
		}
		i = next + 1
	}
}

// skipLine moves p past the line that parseLine ended at, counting the line
// breaks inside a quoted value as lines of their own.
func (p *parser) skipLine(end int) {
	next := end
	if end < len(p.data) {
		if p.data[end] == '\n' {
			next = end + 1
		} else { // a '\r' of a CRLF ending; parseField only returns it then
			next = end + 2
		}
	}
	p.line += bytes.Count(p.data[p.pos:next], []byte{'\n'})
	p.pos = next
}

// physicalLineEnd returns the index of the line break that ends the physical
// line starting at start, or len(data) if the line runs to the end.
func (p *parser) physicalLineEnd(start int) int {
	if i := bytes.IndexByte(p.data[start:], '\n'); i >= 0 {
		return start + i
	}
	return len(p.data)
}

// parseField reads the value that starts at i. A value may be quoted; spaces
// outside the quotes are ignored, spaces inside them belong to the value.
// It returns the value and the index where the field ends: at the ',' that
// separates it from the next column, at the line break that ends the row, or
// at the end of the data. ok is false when the quoting is broken.
func parseField(data []byte, i int) (value string, end int, ok bool) {
	for i < len(data) && data[i] == ' ' {
		i++
	}
	if i < len(data) && data[i] == '"' {
		var sb strings.Builder
		i++ // the opening quote
		closed := false
		for i < len(data) {
			if data[i] == '"' {
				if i+1 < len(data) && data[i+1] == '"' {
					sb.WriteByte('"') // a quote written as ""
					i += 2
					continue
				}
				closed = true
				i++
				break
			}
			sb.WriteByte(data[i])
			i++
		}
		if !closed {
			return "", 0, false
		}
		value = sb.String()
		for i < len(data) && data[i] == ' ' {
			i++
		}
		// After the closing quote only spaces may come, then the comma or
		// the end of the line.
		if i < len(data) && data[i] != ',' && data[i] != '\n' && !(data[i] == '\r' && i+1 < len(data) && data[i+1] == '\n') {
			return "", 0, false
		}
		return value, i, true
	}
	// An unquoted value runs to the comma or the end of the line; a quote
	// anywhere in it is broken quoting.
	start := i
	for i < len(data) && data[i] != ',' && data[i] != '\n' {
		if data[i] == '"' {
			return "", 0, false
		}
		i++
	}
	raw := string(data[start:i])
	if i < len(data) && i > start && data[i] == '\n' && raw[len(raw)-1] == '\r' {
		raw = raw[:len(raw)-1] // the '\r' of a CRLF ending
	}
	return strings.Trim(raw, " "), i, true
}

// isBlank reports whether a physical line holds nothing but spaces, after
// excluding the one '\r' that immediately precedes its '\n'.
func isBlank(line []byte, hasLF bool) bool {
	if hasLF && len(line) > 0 && line[len(line)-1] == '\r' {
		line = line[:len(line)-1]
	}
	return strings.Trim(string(line), " ") == ""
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
