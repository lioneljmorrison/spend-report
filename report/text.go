// Package report formats spending reports.
package report

import (
	"fmt"
	"math/big"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/lioneljmorrison/spend-report/bank"
	"github.com/lioneljmorrison/spend-report/spending"
)

const (
	nameWidth   = 20
	amountWidth = 12
)

// Text returns the whole text report for the given months and skipped rows.
// Either argument may be nil. When there is more than one month, the report
// ends with an "All months" section that adds up every category and total.
func Text(months []spending.Month, skipped []bank.SkippedRow) string {
	var b strings.Builder
	b.WriteString("Spending report\n")
	for _, m := range months {
		b.WriteByte('\n')
		b.WriteString(m.Month)
		b.WriteByte('\n')
		for _, c := range m.Categories {
			writeLine(&b, c.Name, c.AmountCents)
		}
		writeLine(&b, "Total", m.TotalCents)
	}
	if len(skipped) > 0 {
		b.WriteString("\nSkipped rows\n")
		for _, row := range skipped {
			fmt.Fprintf(&b, "  line %d: %s\n", row.Line, row.Reason)
		}
	}
	if len(months) > 1 {
		writeAllMonths(&b, months)
	}
	return b.String()
}

// writeAllMonths appends the final section that sums each category and total
// across all months, without changing the amounts of the given months.
func writeAllMonths(b *strings.Builder, months []spending.Month) {
	sums := make(map[string]*big.Int)
	total := new(big.Int)
	for _, m := range months {
		for _, c := range m.Categories {
			sum := sums[c.Name]
			if sum == nil {
				sum = new(big.Int)
				sums[c.Name] = sum
			}
			if c.AmountCents != nil {
				sum.Add(sum, c.AmountCents)
			}
		}
		if m.TotalCents != nil {
			total.Add(total, m.TotalCents)
		}
	}
	categories := make([]spending.Category, 0, len(sums))
	for name, sum := range sums {
		categories = append(categories, spending.Category{Name: name, AmountCents: sum})
	}
	sort.Slice(categories, func(i, j int) bool {
		cmp := categories[i].AmountCents.Cmp(categories[j].AmountCents)
		if cmp != 0 {
			return cmp > 0
		}
		return categories[i].Name < categories[j].Name
	})
	b.WriteString("\nAll months\n")
	for _, c := range categories {
		writeLine(b, c.Name, c.AmountCents)
	}
	writeLine(b, "Total", total)
}

func writeLine(b *strings.Builder, name string, cents *big.Int) {
	b.WriteString("  ")
	b.WriteString(name)
	if pad := nameWidth - utf8.RuneCountInString(name); pad > 0 {
		b.WriteString(strings.Repeat(" ", pad))
	}
	b.WriteString(formatAmount(cents))
	b.WriteByte('\n')
}

// formatAmount renders an exact number of cents with two decimal places,
// right-aligned in amountWidth characters, with no digit grouping.
func formatAmount(cents *big.Int) string {
	if cents == nil {
		cents = new(big.Int)
	}
	sign := ""
	if cents.Sign() < 0 {
		sign = "-"
	}
	digits := new(big.Int).Abs(cents).String()
	if len(digits) < 3 {
		digits = strings.Repeat("0", 3-len(digits)) + digits
	}
	amount := sign + digits[:len(digits)-2] + "." + digits[len(digits)-2:]
	if pad := amountWidth - len(amount); pad > 0 {
		amount = strings.Repeat(" ", pad) + amount
	}
	return amount
}
