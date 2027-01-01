package report

import (
	"fmt"
	"io"

	"github.com/lioneljmorrison/spend-report/spending"
)

// Totals writes the "All months" section to w: a blank line, the heading, one
// row for each category of spending.Sum(months) and a Total row, in the same
// layout as a month's rows in Text. It writes nothing when there are fewer than
// two months, and goes after Text's output, at the end of the text report.
// Amounts are written in full from their exact cent values with two digits
// after the point. Totals returns an error if writing to w fails.
func Totals(w io.Writer, months []spending.Month) error {
	if len(months) < 2 {
		return nil
	}
	write := func(s string) error {
		if _, err := io.WriteString(w, s); err != nil {
			return fmt.Errorf("report: %w", err)
		}
		return nil
	}
	row := func(name, amount string) error {
		return write("  " + padRight(name, nameWidth) + padLeft(amount, amountWidth) + "\n")
	}

	if err := write("\nAll months\n"); err != nil {
		return err
	}
	sum := spending.Sum(months)
	for _, c := range sum.Categories {
		if err := row(c.Category, formatAmount(c.Amount)); err != nil {
			return err
		}
	}
	return row("Total", formatAmount(sum.Total))
}
