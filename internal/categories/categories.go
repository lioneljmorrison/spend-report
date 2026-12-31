// Package categories reads category rules and finds the category of a transaction.
package categories

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Other is the category of a transaction that no rule matches.
const Other = "Other"

// Rule puts the transactions whose description contains Match in Category.
type Rule struct {
	Match    string
	Category string
}

var header = []string{"Match", "Category"}

// Read returns the rules in file order. It returns a non-nil error when the
// header is not Match,Category, when a row does not have exactly two columns, or
// when the CSV is invalid. A file with only the header is valid and has no rules.
func Read(r io.Reader) ([]Rule, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = len(header)

	fields, err := cr.Read()
	if err != nil {
		return nil, fmt.Errorf("categories: read header: %w", err)
	}
	if !isHeader(fields) {
		return nil, fmt.Errorf("categories: invalid header %q, want Match,Category", fields)
	}

	var rules []Rule
	for {
		fields, err := cr.Read()
		if errors.Is(err, io.EOF) {
			return rules, nil
		}
		if err != nil {
			return nil, fmt.Errorf("categories: read row: %w", err)
		}
		rules = append(rules, Rule{Match: fields[0], Category: fields[1]})
	}
}

func isHeader(fields []string) bool {
	if len(fields) != len(header) {
		return false
	}
	for i, want := range header {
		if strings.TrimSpace(fields[i]) != want {
			return false
		}
	}
	return true
}

// Find returns the Category of the first rule whose Match appears anywhere in
// description, ignoring upper and lower case, or Other when no rule matches.
func Find(rules []Rule, description string) string {
	lower := strings.ToLower(description)
	for _, rule := range rules {
		if strings.Contains(lower, strings.ToLower(rule.Match)) {
			return rule.Category
		}
	}
	return Other
}
