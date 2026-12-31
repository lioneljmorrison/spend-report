package report

import (
	"encoding/json"

	"github.com/lioneljmorrison/spend-report/bank"
	"github.com/lioneljmorrison/spend-report/spending"
)

type jsonReport struct {
	Months  []jsonMonth      `json:"months"`
	Skipped []jsonSkippedRow `json:"skipped"`
}

type jsonMonth struct {
	Month      string         `json:"month"`
	Categories []jsonCategory `json:"categories"`
	Total      string         `json:"total"`
}

type jsonCategory struct {
	Category string `json:"category"`
	Amount   string `json:"amount"`
}

type jsonSkippedRow struct {
	Line   int    `json:"line"`
	Reason string `json:"reason"`
}

// JSON returns the whole JSON report for the given months and skipped rows,
// keeping the order of months, categories and skipped rows as given.
// Either argument may be nil.
func JSON(months []spending.Month, skipped []bank.SkippedRow) (string, error) {
	out := jsonReport{
		Months:  make([]jsonMonth, 0, len(months)),
		Skipped: make([]jsonSkippedRow, 0, len(skipped)),
	}
	for _, m := range months {
		categories := make([]jsonCategory, 0, len(m.Categories))
		for _, c := range m.Categories {
			categories = append(categories, jsonCategory{
				Category: c.Name,
				Amount:   formatAmount(c.AmountCents),
			})
		}
		out.Months = append(out.Months, jsonMonth{
			Month:      m.Month,
			Categories: categories,
			Total:      formatAmount(m.TotalCents),
		})
	}
	for _, row := range skipped {
		out.Skipped = append(out.Skipped, jsonSkippedRow{
			Line:   row.Line,
			Reason: row.Reason,
		})
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return "", err
	}
	return string(data) + "\n", nil
}
