// Package category reads the rules that put a transaction in a category.
package category

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"

	"github.com/lioneljmorrison/spend-report/internal/csvrow"
)

// Other is the category of a transaction that no rule matches.
const Other = "Other"

// Income is the category of transactions that are not spending.
const Income = "Income"

// Rule puts the transactions whose description contains Match in Category.
type Rule struct {
	Match    string
	Category string
}

// Rules are the rules of a categories file, in the order of the file.
type Rules []Rule

// headerNames are the required column names in order. Read checks the first
// row's parsed column names against them, so a header with quotes or spaces
// around its names is accepted.
var headerNames = []string{"Match", "Category"}

// Read reads a whole categories file.
//
// One bad row refuses the whole file: leaving a rule out would quietly put
// transactions in the wrong category. With an error, no rules are returned.
func Read(r io.Reader) (Rules, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("category: reading the file: %w", err)
	}
	rows := csvrow.NewReader(data)

	// The shared reader passes over blank lines, so the header must also be
	// checked to be on line 1.
	head, ok := rows.Next()
	if !ok || head.Line != 1 || head.BadQuoting || !slices.Equal(head.Fields, headerNames) {
		return nil, fmt.Errorf("category: not a categories file: first line is not the header %q", strings.Join(headerNames, ","))
	}

	var rules Rules
	for {
		row, ok := rows.Next()
		if !ok {
			break
		}
		if row.BadQuoting {
			return nil, fmt.Errorf("category: line %d: bad quoting", row.Line)
		}
		if len(row.Fields) != 2 {
			return nil, fmt.Errorf("category: line %d: expected 2 columns, found %d", row.Line, len(row.Fields))
		}
		match, name := row.Fields[0], row.Fields[1]
		if strings.Trim(match, " ") == "" {
			return nil, fmt.Errorf("category: line %d: empty match", row.Line)
		}
		if strings.Trim(name, " ") == "" {
			return nil, fmt.Errorf("category: line %d: empty category", row.Line)
		}
		rules = append(rules, Rule{Match: match, Category: name})
	}
	return rules, nil
}

// foldRune maps r to the smallest rune in its Unicode simple case-folding
// cycle, giving every case-equivalent letter one common representative.
func foldRune(r rune) rune {
	rep := r
	for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
		if f < rep {
			rep = f
		}
	}
	return rep
}

// fold maps a string to its case-folded representative rune by rune.
func fold(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		b.WriteRune(foldRune(r))
	}
	return b.String()
}

// Category returns the category of a transaction with this description.
// It works on nil Rules, which match nothing.
func (rs Rules) Category(description string) string {
	folded := fold(description)
	for _, rule := range rs {
		if strings.Contains(folded, fold(rule.Match)) {
			return rule.Category
		}
	}
	return Other
}
