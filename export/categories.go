package export

import (
	"fmt"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Rule maps a match substring to a category.
type Rule struct {
	Match    string
	Category string
}

// Rules is an ordered list of category rules.
type Rules []Rule

// ReadRules reads a category rules file and returns its rules in file order.
func ReadRules(r io.Reader) (Rules, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("categories: read: %w", err)
	}

	s := string(data)
	pos, line := 0, 1
	var rules Rules
	headerSeen := false

	for {
		skipBlankLines(s, &pos, &line)
		if pos >= len(s) {
			break
		}

		startLine := line
		fields, err := readRecord(s, &pos, &line)
		if err != nil {
			return nil, fmt.Errorf("categories: line %d: %w", startLine, err)
		}
		if !headerSeen {
			if len(fields) != 2 || fields[0] != "Match" || fields[1] != "Category" {
				return nil, fmt.Errorf("categories: line %d: header %q, want Match,Category", startLine, fields)
			}
			headerSeen = true
			continue
		}

		if len(fields) != 2 {
			return nil, fmt.Errorf("categories: line %d: got %d columns, want 2", startLine, len(fields))
		}
		rules = append(rules, Rule{
			Match:    fields[0],
			Category: fields[1],
		})
	}

	if !headerSeen {
		return nil, fmt.Errorf("categories: missing header")
	}
	return rules, nil
}

// foldRune maps r to a consistent representative of its unicode.SimpleFold
// cycle, so case variants (including Σ, σ and ς) fold to the same rune.
func foldRune(r rune) rune {
	rep := r
	for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
		if f < rep {
			rep = f
		}
	}
	return rep
}

func foldCase(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			b.WriteByte(s[i])
		} else {
			b.WriteRune(foldRune(r))
		}
		i += size
	}
	return b.String()
}

// CategoryOf returns the category of the first rule whose Match occurs in
// description, ignoring case, or "Other" if no rule matches.
func (rs Rules) CategoryOf(description string) string {
	folded := foldCase(description)
	for _, rule := range rs {
		if strings.Contains(folded, foldCase(rule.Match)) {
			return rule.Category
		}
	}
	return "Other"
}
