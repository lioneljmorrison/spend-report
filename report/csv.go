package report

import (
	"encoding/csv"
	"strings"

	"github.com/lioneljmorrison/spend-report/spending"
)

// CSV returns the whole CSV report for the given months. It has a header row
// and one row for each category of each month, in the order given.
func CSV(months []spending.Month) (string, error) {
	var b strings.Builder
	w := csv.NewWriter(&b)
	if err := w.Write([]string{"month", "category", "amount"}); err != nil {
		return "", err
	}
	for _, m := range months {
		for _, c := range m.Categories {
			if err := w.Write([]string{m.Month, c.Name, formatAmount(c.AmountCents)}); err != nil {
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
