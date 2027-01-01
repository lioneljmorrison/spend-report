package report

import (
	"encoding/csv"
	"io"
)

// WriteCSV writes the report in CSV format: the header month,category,amount
// followed by one row for each category of each month, in the order given. It
// writes no totals and no skipped rows.
func WriteCSV(w io.Writer, months []Month) error {
	cw := csv.NewWriter(w)
	if err := cw.Write([]string{"month", "category", "amount"}); err != nil {
		return err
	}
	for _, m := range months {
		for _, e := range m.Categories {
			if err := cw.Write([]string{m.Month, e.Category, formatCents(e.Amount)}); err != nil {
				return err
			}
		}
	}
	cw.Flush()
	return cw.Error()
}
