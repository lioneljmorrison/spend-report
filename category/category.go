// Package category reads category rules and classifies descriptions.
package category

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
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
			return nil, rec.join(err)
		}
		if rec.err != nil {
			return nil, rec.err
		}
		if len(record) != 2 {
			return nil, rec.join(fmt.Errorf("expected 2 columns in rule, found %d", len(record)))
		}
		rules = append(rules, Rule{Match: record[0], Category: record[1]})
	}
}

// Find returns the category of the first rule whose Match appears anywhere in
// description, ignoring case, or Other when no rule matches.
func Find(rules []Rule, description string) string {
	lower := strings.ToLower(description)
	for _, rule := range rules {
		if strings.Contains(lower, strings.ToLower(rule.Match)) {
			return rule.Category
		}
	}
	return Other
}
