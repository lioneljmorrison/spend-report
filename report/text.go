// Package report writes spending reports as text, CSV or JSON.
package report

import (
	"fmt"
	"io"
	"math/big"
	"strings"
	"unicode/utf8"

	"github.com/lioneljmorrison/spend-report/export"
	"github.com/lioneljmorrison/spend-report/spending"
)

const (
	nameWidth   = 20
	amountWidth = 12
)

// Text writes the spending report as text to w, in the order given: the
// "Spending report" heading, a section for each month, and, when skipped is
// not empty, a "Skipped rows" section. It neither sorts, filters nor adds up
// the months, categories, totals or skipped rows. Amounts are written in full
// from their exact cent values with two digits after the point. Text returns
// an error if writing to w fails.
func Text(w io.Writer, months []spending.Month, skipped []export.Skipped) error {
	write := func(s string) error {
		if _, err := io.WriteString(w, s); err != nil {
			return fmt.Errorf("report: %w", err)
		}
		return nil
	}
	row := func(name string, cents *big.Int) error {
		return write("  " + padRight(name, nameWidth) + padLeft(formatAmount(cents), amountWidth) + "\n")
	}

	if err := write("Spending report\n"); err != nil {
		return err
	}
	for _, m := range months {
		if err := write(fmt.Sprintf("\n%04d-%02d\n", m.Year, m.Month)); err != nil {
			return err
		}
		for _, c := range m.Categories {
			if err := row(c.Category, c.Amount); err != nil {
				return err
			}
		}
		if err := row("Total", m.Total); err != nil {
			return err
		}
	}
	if len(skipped) > 0 {
		if err := write("\nSkipped rows\n"); err != nil {
			return err
		}
		for _, s := range skipped {
			if err := write(fmt.Sprintf("  line %d: %s\n", s.Line, s.Reason)); err != nil {
				return err
			}
		}
	}
	return nil
}

// formatAmount writes cents as an amount with two digits after the point,
// keeping the minus sign for negative amounts smaller than one unit.
func formatAmount(cents *big.Int) string {
	negative := cents.Sign() < 0
	abs := new(big.Int).Abs(cents)
	whole, frac := new(big.Int).QuoRem(abs, big.NewInt(100), new(big.Int))
	sign := ""
	if negative {
		sign = "-"
	}
	return fmt.Sprintf("%s%s.%02d", sign, whole.String(), frac.Int64())
}

// padRight pads s on the right with spaces to at least width characters.
func padRight(s string, width int) string {
	if n := utf8.RuneCountInString(s); n < width {
		return s + strings.Repeat(" ", width-n)
	}
	return s
}

// padLeft pads s on the left with spaces to at least width characters.
func padLeft(s string, width int) string {
	if n := utf8.RuneCountInString(s); n < width {
		return strings.Repeat(" ", width-n) + s
	}
	return s
}
