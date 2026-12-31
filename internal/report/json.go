package report

import (
	"encoding/json"
	"io"

	"github.com/lioneljmorrison/spend-report/internal/export"
)

type jsonReport struct {
	Months  []jsonMonth   `json:"months"`
	Skipped []jsonSkipped `json:"skipped"`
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

type jsonSkipped struct {
	Line   int    `json:"line"`
	Reason string `json:"reason"`
}

// WriteJSON writes the spending report for months and skipped rows as JSON.
// Amounts and totals are exact signed hundredths with two digits after the
// decimal point, formatted as strings. Months and skipped rows keep their
// supplied order.
func WriteJSON(w io.Writer, months []MonthSpend, skipped []export.Skipped) error {
	out := jsonReport{
		Months:  make([]jsonMonth, 0, len(months)),
		Skipped: make([]jsonSkipped, 0, len(skipped)),
	}
	for _, month := range months {
		jm := jsonMonth{
			Month:      month.Month,
			Categories: make([]jsonCategory, 0, len(month.Categories)),
			Total:      formatHundredths(month.Total),
		}
		for _, category := range month.Categories {
			jm.Categories = append(jm.Categories, jsonCategory{
				Category: category.Category,
				Amount:   formatHundredths(category.Amount),
			})
		}
		out.Months = append(out.Months, jm)
	}
	for _, row := range skipped {
		out.Skipped = append(out.Skipped, jsonSkipped{Line: row.Line, Reason: row.Reason})
	}

	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}
