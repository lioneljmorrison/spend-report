package report

import (
	"encoding/csv"
	"strings"

	"github.com/lioneljmorrison/spend-report/internal/spending"
)

// CSV returns the whole CSV report for the months in the order they are given:
// the header month,category,amount followed by one row for each category of
// each month. It has no totals and no skipped rows, ends with one newline, and
// leaves the given months unchanged.
func CSV(months []spending.Month) (string, error) {
	var b strings.Builder
	w := csv.NewWriter(&b)
	if err := w.Write([]string{"month", "category", "amount"}); err != nil {
		return "", err
	}
	for _, m := range months {
		for _, c := range m.Categories {
			if err := w.Write([]string{m.Month, c.Category, formatAmount(c.AmountCents)}); err != nil {
				return "", err
			}
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return "", err
	}
	return b.String(), nil
}
