package report

import (
	"fmt"
	"io"

	"github.com/lioneljmorrison/spend-report/internal/export"
)

// WriteText writes the spending report for months and skipped rows in plain
// text. All amounts are formatted as exact signed hundredths with two digits
// after the decimal point.
func WriteText(w io.Writer, months []MonthSpend, skipped []export.Skipped) error {
	if _, err := io.WriteString(w, "Spending report\n"); err != nil {
		return err
	}
	for _, month := range months {
		if _, err := fmt.Fprintf(w, "\n%s\n", month.Month); err != nil {
			return err
		}
		for _, category := range month.Categories {
			if err := writeTextRow(w, category.Category, category.Amount); err != nil {
				return err
			}
		}
		if err := writeTextRow(w, "Total", month.Total); err != nil {
			return err
		}
	}
	if len(skipped) > 0 {
		if _, err := io.WriteString(w, "\nSkipped rows\n"); err != nil {
			return err
		}
		for _, row := range skipped {
			if _, err := fmt.Fprintf(w, "  line %d: %s\n", row.Line, row.Reason); err != nil {
				return err
			}
		}
	}
	return nil
}

func writeTextRow(w io.Writer, name string, amount int64) error {
	_, err := fmt.Fprintf(w, "  %-20s%12s\n", name, formatHundredths(amount))
	return err
}

// formatHundredths converts an exact count of hundredths into a signed decimal
// string with two fractional digits, without going through floating point.
func formatHundredths(amount int64) string {
	negative := amount < 0
	var magnitude uint64
	if negative {
		// -amount would overflow for math.MinInt64.
		magnitude = uint64(-(amount + 1)) + 1
	} else {
		magnitude = uint64(amount)
	}
	sign := ""
	if negative {
		sign = "-"
	}
	return fmt.Sprintf("%s%d.%02d", sign, magnitude/100, magnitude%100)
}
