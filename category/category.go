// Package category reads category rules and assigns categories to transactions.
package category

import (
	"encoding/csv"
	"fmt"
	"io"
	"unicode"
	"unicode/utf8"

	"github.com/lioneljmorrison/spend-report/export"
)

// Other is the category of a transaction that no rule matches.
const Other = "Other"

// rule is one match/category pair from the rules file, with its match folded
// into the units returned by foldCase.
type rule struct {
	match    []rune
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

// invalidUnit is the folded unit of the invalid UTF-8 byte b, which has no
// case and is equal only to the same invalid byte. Every valid folded rune is
// non-negative, so these units cannot match a character or another byte.
func invalidUnit(b byte) rune {
	return -1 - rune(b)
}

// foldCase turns s into units for case-insensitive comparison: each valid
// rune becomes the smallest rune in its unicode.SimpleFold cycle, and each
// invalid UTF-8 byte becomes its own negative unit. A real U+FFFD has decoded
// width 3 and folds as a rune, whereas an invalid byte has decoded width 1.
func foldCase(s string) []rune {
	var units []rune
	for i := 0; i < len(s); {
		r, width := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && width == 1 {
			units = append(units, invalidUnit(s[i]))
			i++
			continue
		}
		smallest := r
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			if f < smallest {
				smallest = f
			}
		}
		units = append(units, smallest)
		i += width
	}
	return units
}

// containsUnits reports whether needle appears as a contiguous run of units
// in haystack, comparing whole units rather than their encoded bytes.
func containsUnits(haystack, needle []rune) bool {
	if len(needle) > len(haystack) {
		return false
	}
	for i := 0; i <= len(haystack)-len(needle); i++ {
		found := true
		for j, unit := range needle {
			if haystack[i+j] != unit {
				found = false
				break
			}
		}
		if found {
			return true
		}
	}
	return false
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

// Category returns the category of t: the category of the first rule whose
// match appears anywhere in t.Description, ignoring case. An invalid UTF-8
// byte has no case and matches only the same invalid byte; it never matches a
// different invalid byte, a real U+FFFD, or a byte inside a valid character.
// If no rule matches, Category returns Other.
func (r Rules) Category(t export.Transaction) string {
	description := foldCase(t.Description)
	for _, rule := range r.rules {
		if containsUnits(description, rule.match) {
			return rule.category
		}
	}
	return Other
}
