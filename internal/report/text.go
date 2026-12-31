// Package report formats a spending report as text.
package report

import (
	"cmp"
	"fmt"
	"math/big"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/lioneljmorrison/spend-report/internal/bankexport"
	"github.com/lioneljmorrison/spend-report/internal/spending"
)

const (
	nameWidth   = 20
	amountWidth = 12
)

// Text returns the text report for the months and skipped rows, in the order
// they are given. When there is more than one month, it ends with an "All months"
// section that adds up each category over those months, followed by the total
// of everything. Amounts are formatted from integer cents without floats, and
// the given months are not modified.
func Text(months []spending.Month, skipped []bankexport.Skipped) string {
	var b strings.Builder
	b.WriteString("Spending report\n")
	for _, m := range months {
		b.WriteString("\n")
		b.WriteString(m.Month)
		b.WriteString("\n")
		for _, c := range m.Categories {
			writeAmountLine(&b, c.Category, c.AmountCents)
		}
		writeAmountLine(&b, "Total", m.TotalCents)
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

// writeAllMonths appends the section that sums every category of the given
// months, largest sum first with equal sums by name, then the total.
func writeAllMonths(b *strings.Builder, months []spending.Month) {
	sums := make(map[string]*big.Int)
	for _, m := range months {
		for _, c := range m.Categories {
			sum := sums[c.Category]
			if sum == nil {
				sum = new(big.Int)
				sums[c.Category] = sum
			}
			sum.Add(sum, centsOrZero(c.AmountCents))
		}
	}

	categories := make([]spending.CategoryAmount, 0, len(sums))
	total := new(big.Int)
	for name, sum := range sums {
		categories = append(categories, spending.CategoryAmount{Category: name, AmountCents: sum})
		total.Add(total, sum)
	}
	slices.SortFunc(categories, func(a, b spending.CategoryAmount) int {
		if c := b.AmountCents.Cmp(a.AmountCents); c != 0 {
			return c
		}
		return cmp.Compare(a.Category, b.Category)
	})

	b.WriteString("\nAll months\n")
	for _, c := range categories {
		writeAmountLine(b, c.Category, c.AmountCents)
	}
	writeAmountLine(b, "Total", total)
}

func centsOrZero(cents *big.Int) *big.Int {
	if cents == nil {
		return new(big.Int)
	}
	return cents
}

func writeAmountLine(b *strings.Builder, name string, cents *big.Int) {
	b.WriteString("  ")
	b.WriteString(padRight(name, nameWidth))
	b.WriteString(formatAmount(cents))
	b.WriteString("\n")
}

// formatAmount returns the exact amount from integer cents with two decimal
// places, padded on the left to amountWidth characters.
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
	return padLeft(amount, amountWidth)
}

func padRight(s string, width int) string {
	if n := width - utf8.RuneCountInString(s); n > 0 {
		return s + strings.Repeat(" ", n)
	}
	return s
}

func padLeft(s string, width int) string {
	if n := width - utf8.RuneCountInString(s); n > 0 {
		return strings.Repeat(" ", n) + s
	}
	return s
}
