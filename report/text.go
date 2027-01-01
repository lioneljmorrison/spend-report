package report

import (
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/lioneljmorrison/spend-report/export"
)

// WriteText writes the report in text format: one section per month in the
// order given, followed by a section listing any skipped rows. Amounts are
// exact cents with two digits after the decimal point.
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
	return nil
}

func writeLine(w io.Writer, line string) error {
	_, err := io.WriteString(w, line+"\n")
	return err
}

func writeAmountLine(w io.Writer, name string, cents int64) error {
	pad := 20 - utf8.RuneCountInString(name)
	if pad < 0 {
		pad = 0
	}
	return writeLine(w, "  "+name+strings.Repeat(" ", pad)+formatCents(cents))
}

// formatCents renders exact cents with two fractional digits, right-aligned in
// a field of 12 characters. It avoids floating point so every int64 value,
// including math.MinInt64, is exact.
func formatCents(cents int64) string {
	sign := ""
	mag := uint64(cents)
	if cents < 0 {
		sign = "-"
		mag = ^mag + 1
	}
	s := fmt.Sprintf("%s%d.%02d", sign, mag/100, mag%100)
	if n := len(s); n < 12 {
		return strings.Repeat(" ", 12-n) + s
	}
	return s
}
