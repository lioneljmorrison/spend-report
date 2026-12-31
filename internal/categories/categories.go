// Package categories reads the rules that assign categories to transactions.
package categories

import (
	"encoding/csv"
	"fmt"
	"io"
)

// Rule is one Match,Category row of a categories file.
type Rule struct {
	Match    string
	Category string
}

// strictReader wraps errors from the supplied reader so encoding/csv cannot
// mistake bufio.ErrBufferFull for its own buffer-full signal or a wrapped
// io.EOF for the end of the file. Bytes read alongside an error are preserved,
// and plain io.EOF passes through unchanged.
type strictReader struct {
	r io.Reader
}

func (s strictReader) Read(p []byte) (int, error) {
	n, err := s.r.Read(p)
	if err != nil && err != io.EOF {
		return n, fmt.Errorf("categories: reading input: %w", err)
	}
	return n, err
}

// ReadRules returns every rule in the categories file, in file order.
// It returns a non-nil error and no rules when a row or the reader cannot be read.
func ReadRules(r io.Reader) ([]Rule, error) {
	csvr := csv.NewReader(strictReader{r: r})
	csvr.FieldsPerRecord = 2

	if _, err := csvr.Read(); err != nil { // the first row is the header, not a rule
		return nil, fmt.Errorf("categories: reading header: %w", err)
	}

	var rules []Rule
	for {
		rec, err := csvr.Read()
		// Only io.EOF itself ends the file: a wrapped EOF is a reader failure,
		// even when it arrives after the last complete row.
		if err == io.EOF {
			return rules, nil
		}
		if err != nil {
			return nil, fmt.Errorf("categories: reading row %d: %w", len(rules)+2, err)
		}
		rules = append(rules, Rule{Match: rec[0], Category: rec[1]})
	}
}
