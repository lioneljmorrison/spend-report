package report

import (
	"encoding/csv"
	"io"
)

// WriteCSV writes the spending report for months as CSV with LF line endings.
// The header is month,category,amount, followed by one row per category in
// report order, including zero balances. All amounts are formatted as exact
// signed hundredths with two digits after the decimal point.
func WriteCSV(w io.Writer, months []MonthSpend) error {
	csvw := csv.NewWriter(w)
	if err := csvw.Write([]string{"month", "category", "amount"}); err != nil {
		return err
	}
	for _, month := range months {
		for _, category := range month.Categories {
			row := []string{month.Month, category.Category, formatHundredths(category.Amount)}
			if err := csvw.Write(row); err != nil {
				return err
			}
		}
	}
	csvw.Flush()
	return csvw.Error()
}
