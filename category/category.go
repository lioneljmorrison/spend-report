// Package category reads category rules and classifies descriptions.
package category

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

// Rule is one row of the categories file.
type Rule struct {
	Match    string
	Category string
}

// Other is the category of a transaction that no rule matches.
const Other = "Other"

// readErrorRecorder wraps an io.Reader and records the last non-EOF error it
// returned. encoding/csv may report a parse error instead of the underlying
// read error, or swallow one such as bufio.ErrBufferFull, so ReadRules surfaces
// the recorded error whether cr.Read failed or appeared to succeed.
type readErrorRecorder struct {
	r   io.Reader
	err error
}

func (rec *readErrorRecorder) Read(p []byte) (int, error) {
	n, err := rec.r.Read(p)
	if err != nil && err != io.EOF {
		rec.err = err
	}
	return n, err
}

func (rec *readErrorRecorder) join(err error) error {
	if rec.err != nil && !errors.Is(err, rec.err) {
		return errors.Join(err, rec.err)
	}
	return err
}

// checkUTF8Fields rejects records containing fields that are not valid UTF-8,
// since Go's JSON encoder replaces invalid bytes with U+FFFD.
func checkUTF8Fields(fields []string) error {
	for _, field := range fields {
		if !utf8.ValidString(field) {
			return errors.New("invalid UTF-8 in categories file")
		}
	}
	return nil
}

// ReadRules reads the categories CSV from r, skipping the header row and
// returning one Rule for each data row in file order.
func ReadRules(r io.Reader) ([]Rule, error) {
	rec := &readErrorRecorder{r: r}
	cr := csv.NewReader(rec)

	header, err := cr.Read()
	if err == io.EOF {
		if rec.err != nil {
			return nil, rec.err
		}
		return nil, nil
	}
	if err != nil {
		return nil, rec.join(err)
	}
	if rec.err != nil {
		return nil, rec.err
	}
	if err := checkUTF8Fields(header); err != nil {
		return nil, rec.join(err)
	}
	if len(header) != 2 {
		return nil, rec.join(fmt.Errorf("expected 2 columns in header, found %d", len(header)))
	}
	if header[0] != "Match" || header[1] != "Category" {
		return nil, rec.join(fmt.Errorf("expected header Match,Category, found %q,%q", header[0], header[1]))
	}

	var rules []Rule
	for {
		record, err := cr.Read()
		if err == io.EOF {
			if rec.err != nil {
				return nil, rec.err
			}
			return rules, nil
		}
		if err != nil {
			// encoding/csv returns the fields alongside ErrFieldCount, so a
			// wrong-field-count record can still be checked for invalid UTF-8.
			if rec.err == nil && errors.Is(err, csv.ErrFieldCount) {
				if utf8Err := checkUTF8Fields(record); utf8Err != nil {
					return nil, rec.join(utf8Err)
				}
			}
			return nil, rec.join(err)
		}
		if rec.err != nil {
			return nil, rec.err
		}
		if err := checkUTF8Fields(record); err != nil {
			return nil, rec.join(err)
		}
		rules = append(rules, Rule{Match: record[0], Category: record[1]})
	}
}

// foldCase brings s to a common form for case-insensitive comparison. Upper
// casing first unifies letters with several lower-case forms (such as ς/σ/Σ,
// ϑ/θ/Θ, ſ/s/S, µ/μ/Μ and ı/i/I); lower casing afterwards preserves matches
// that only lower casing brings together (such as İ/i and the ohm sign U+2126/ω).
func foldCase(s string) string {
	return strings.ToLower(strings.ToUpper(s))
}

// Find returns the category of the first rule whose Match appears anywhere in
// description, ignoring case, or Other when no rule matches.
func Find(rules []Rule, description string) string {
	folded := foldCase(description)
	for _, rule := range rules {
		if strings.Contains(folded, foldCase(rule.Match)) {
			return rule.Category
		}
	}
	return Other
}
