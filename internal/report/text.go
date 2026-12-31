// Package report formats a spending report as text.
package report

import (
	"fmt"
	"math/big"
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
// they are given. Amounts are formatted from integer cents without floats.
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
	return b.String()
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
