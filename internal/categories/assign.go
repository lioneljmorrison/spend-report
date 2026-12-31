package categories

import (
	"strings"
	"unicode"

	"github.com/lioneljmorrison/spend-report/internal/export"
)

// Assign sets the Category of every transaction in tx in place, replacing any
// category already there. Each transaction gets the Category of the first rule
// whose Match appears anywhere in its Description, ignoring case, or Other when
// no rule matches.
func Assign(rules []Rule, tx []export.Transaction) {
	foldedRules := make([]Rule, len(rules))
	for i, rule := range rules {
		foldedRules[i] = Rule{Match: fold(rule.Match), Category: rule.Category}
	}
	for i := range tx {
		desc := fold(tx[i].Description)
		category := "Other"
		for _, rule := range foldedRules {
			if strings.Contains(desc, rule.Match) {
				category = rule.Category
				break
			}
		}
		tx[i].Category = category
	}
}

// fold maps each rune to the smallest rune in its Unicode simple case-folding
// group, giving one common representative for all case-fold-equivalent strings.
func fold(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		b.WriteRune(foldRune(r))
	}
	return b.String()
}

func foldRune(r rune) rune {
	min := r
	for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
		if f < min {
			min = f
		}
	}
	return min
}
