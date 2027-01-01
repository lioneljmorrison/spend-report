package report

import (
	"cmp"
	"fmt"
	"io"
	"math/big"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/lioneljmorrison/spend-report/export"
)

// WriteText writes the report in text format: one section per month in the
// order given, followed by a section listing any skipped rows, and finally an
// "All months" section summing every category when there is more than one
// month. Amounts are exact cents with two digits after the decimal point.
func WriteText(w io.Writer, months []Month, skipped []export.SkippedRow) error {
	if err := writeLine(w, "Spending report"); err != nil {
		return err
	}
	for _, m := range months {
		if err := writeLine(w, ""); err != nil {
			return err
		}
		if err := writeLine(w, m.Month); err != nil {
			return err
		}
		for _, e := range m.Categories {
			if err := writeAmountLine(w, e.Category, e.Amount); err != nil {
				return err
			}
		}
		if err := writeAmountLine(w, "Total", m.Total); err != nil {
			return err
		}
	}
	if len(skipped) > 0 {
		if err := writeLine(w, ""); err != nil {
			return err
		}
		if err := writeLine(w, "Skipped rows"); err != nil {
			return err
		}
		for _, s := range skipped {
			if err := writeLine(w, fmt.Sprintf("  line %d: %s", s.Line, s.Reason)); err != nil {
				return err
			}
		}
	}
	if len(months) > 1 {
		return writeAllMonths(w, months)
	}
	return nil
}

type summedEntry struct {
	category string
	amount   *big.Int
}

// writeAllMonths sums the categories of every month with arbitrary precision
// and writes them in the same order as a month's categories, followed by Total.
func writeAllMonths(w io.Writer, months []Month) error {
	byCategory := make(map[string]*big.Int)
	total := new(big.Int)
	for _, m := range months {
		for _, e := range m.Categories {
			sum := byCategory[e.Category]
			if sum == nil {
				sum = new(big.Int)
				byCategory[e.Category] = sum
			}
			cents := big.NewInt(e.Amount)
			sum.Add(sum, cents)
			total.Add(total, cents)
		}
	}

	entries := make([]summedEntry, 0, len(byCategory))
	for category, sum := range byCategory {
		entries = append(entries, summedEntry{category: category, amount: sum})
	}
	slices.SortFunc(entries, func(a, b summedEntry) int {
		if c := b.amount.Cmp(a.amount); c != 0 {
			return c
		}
		return cmp.Compare(a.category, b.category)
	})

	if err := writeLine(w, ""); err != nil {
		return err
	}
	if err := writeLine(w, "All months"); err != nil {
		return err
	}
	for _, e := range entries {
		if err := writeBigAmountLine(w, e.category, e.amount); err != nil {
			return err
		}
	}
	return writeBigAmountLine(w, "Total", total)
}

func writeLine(w io.Writer, line string) error {
	_, err := io.WriteString(w, line+"\n")
	return err
}

func writeAmountLine(w io.Writer, name string, cents int64) error {
	return writeNamedAmount(w, name, formatCents(cents))
}

func writeBigAmountLine(w io.Writer, name string, cents *big.Int) error {
	return writeNamedAmount(w, name, formatBigCents(cents))
}

func writeNamedAmount(w io.Writer, name, amount string) error {
	pad := 20 - utf8.RuneCountInString(name)
	if pad < 0 {
		pad = 0
	}
	if n := len(amount); n < 12 {
		amount = strings.Repeat(" ", 12-n) + amount
	}
	return writeLine(w, "  "+name+strings.Repeat(" ", pad)+amount)
}

// formatCents renders exact cents with two fractional digits. It avoids
// floating point so every int64 value, including math.MinInt64, is exact.
func formatCents(cents int64) string {
	sign := ""
	mag := uint64(cents)
	if cents < 0 {
		sign = "-"
		mag = ^mag + 1
	}
	return fmt.Sprintf("%s%d.%02d", sign, mag/100, mag%100)
}

// formatBigCents renders exact cents of any size with two fractional digits.
func formatBigCents(cents *big.Int) string {
	sign := ""
	mag := new(big.Int).Set(cents)
	if mag.Sign() < 0 {
		sign = "-"
		mag.Neg(mag)
	}
	whole, frac := new(big.Int).QuoRem(mag, big.NewInt(100), new(big.Int))
	return fmt.Sprintf("%s%s.%02d", sign, whole.String(), frac.Int64())
}
