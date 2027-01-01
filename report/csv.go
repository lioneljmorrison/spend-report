package report

import (
	"encoding/csv"
	"fmt"
	"io"

	"github.com/lioneljmorrison/spend-report/spending"
)

// CSV writes the spending report as CSV to w, in the order given: the header
// month,category,amount, then one row for each category of each month. It
// neither sorts, filters nor adds up the months or categories, and writes
// neither totals nor skipped rows. Months are written as YYYY-MM, and amounts
// are written in full from their exact cent values with two digits after the
// point. CSV returns an error if writing to w fails.
func CSV(w io.Writer, months []spending.Month) error {
	out := csv.NewWriter(w)
	if err := out.Write([]string{"month", "category", "amount"}); err != nil {
		return fmt.Errorf("report: %w", err)
	}
	for _, m := range months {
		month := fmt.Sprintf("%04d-%02d", m.Year, m.Month)
		for _, c := range m.Categories {
			if err := out.Write([]string{month, c.Category, formatAmount(c.Amount)}); err != nil {
				return fmt.Errorf("report: %w", err)
			}
		}
	}
	out.Flush()
	if err := out.Error(); err != nil {
		return fmt.Errorf("report: %w", err)
	}
	return nil
}
