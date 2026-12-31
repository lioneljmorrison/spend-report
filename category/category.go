// Package category reads category rules and assigns categories to transactions.
package category

import (
	"encoding/csv"
	"errors"
	"io"
	"os"
	"strings"

	"github.com/lioneljmorrison/spend-report/bank"
)

// Rule puts a transaction whose description contains Match in Category.
type Rule struct {
	Match    string
	Category string
}

// Rules are category rules in the order of their file.
type Rules []Rule

var header = []string{"Match", "Category"}

// ReadRules loads the rules from the named file.
func ReadRules(path string) (Rules, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	rules, readErr := readRules(f)
	closeErr := f.Close()
	if readErr != nil {
		return nil, readErr
	}
	if closeErr != nil {
		return nil, closeErr
	}
	return rules, nil
}

func readRules(r io.Reader) (Rules, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = len(header)

	fields, err := cr.Read()
	if err != nil {
		return nil, err
	}
	for i, want := range header {
		if fields[i] != want {
			return nil, errors.New("category: invalid rules header")
		}
	}

	var rules Rules
	for {
		fields, err := cr.Read()
		if errors.Is(err, io.EOF) {
			return rules, nil
		}
		if err != nil {
			return nil, err
		}
		if len(fields) != len(header) {
			return nil, errors.New("category: invalid rule record")
		}
		rules = append(rules, Rule{Match: fields[0], Category: fields[1]})
	}
}

// Category returns the category of the first rule that matches tx, or "Other".
func (r Rules) Category(tx bank.Transaction) string {
	description := strings.ToLower(tx.Description)
	for _, rule := range r {
		if strings.Contains(description, strings.ToLower(rule.Match)) {
			return rule.Category
		}
	}
	return "Other"
}
