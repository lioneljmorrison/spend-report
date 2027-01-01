// Package category reads category rules and assigns categories to transactions.
package category

import (
	"encoding/csv"
	"fmt"
	"io"
	"strings"
	"unicode"

	"github.com/lioneljmorrison/spend-report/export"
)

// Other is the category of a transaction that no rule matches.
const Other = "Other"

// rule is one match/category pair from the rules file, with its match folded
// to the smallest rune in each unicode.SimpleFold cycle.
type rule struct {
	match    string
	category string
}

// Rules are the category rules, in the order of their file.
type Rules struct {
	rules []rule
}

// readerErrors remembers the first non-EOF error from the input while passing
// bytes and errors through unchanged to encoding/csv.
type readerErrors struct {
	r   io.Reader
	err error
}

func (c *readerErrors) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if err != nil && err != io.EOF && c.err == nil {
		c.err = err
	}
	return n, err
}

// foldCase maps each rune of s to the smallest rune in its unicode.SimpleFold
// cycle, so letters that differ only by case compare equal.
func foldCase(s string) string {
	return strings.Map(func(r rune) rune {
		smallest := r
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			if f < smallest {
				smallest = f
			}
		}
		return smallest
	}, s)
}

// Read reads a category rules file.
func Read(r io.Reader) (Rules, error) {
	in := &readerErrors{r: r}
	cr := csv.NewReader(in)
	cr.FieldsPerRecord = 2

	// The first record is the header, not a rule.
	_, err := cr.Read()
	if in.err != nil {
		return Rules{}, in.err
	}
	if err == io.EOF {
		return Rules{}, nil
	}
	if err != nil {
		return Rules{}, fmt.Errorf("category: invalid header: %w", err)
	}

	var rules []rule
	for {
		record, err := cr.Read()
		if in.err != nil {
			return Rules{}, in.err
		}
		if err == io.EOF {
			return Rules{rules: rules}, nil
		}
		if err != nil {
			return Rules{}, fmt.Errorf("category: %w", err)
		}

		rules = append(rules, rule{
			match:    foldCase(record[0]),
			category: record[1],
		})
	}
}

// Category returns the category of t.
func (r Rules) Category(t export.Transaction) string {
	description := foldCase(t.Description)
	for _, rule := range r.rules {
		if strings.Contains(description, rule.match) {
			return rule.category
		}
	}
	return Other
}
