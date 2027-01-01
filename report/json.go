package report

import (
	"encoding/json"
	"io"

	"github.com/lioneljmorrison/spend-report/export"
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

// WriteJSON writes the report in JSON format, with months, their categories and
// totals, and skipped rows in the order given. Amounts are exact strings with
// two fractional digits.
func WriteJSON(w io.Writer, months []Month, skipped []export.SkippedRow) error {
	jm := make([]jsonMonth, 0, len(months))
	for _, m := range months {
		categories := make([]jsonCategory, 0, len(m.Categories))
		for _, e := range m.Categories {
			categories = append(categories, jsonCategory{
				Category: e.Category,
				Amount:   formatCents(e.Amount),
			})
		}
		jm = append(jm, jsonMonth{
			Month:      m.Month,
			Categories: categories,
			Total:      formatCents(m.Total),
		})
	}
	js := make([]jsonSkippedRow, 0, len(skipped))
	for _, s := range skipped {
		js = append(js, jsonSkippedRow{Line: s.Line, Reason: s.Reason})
	}

	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(jsonReport{Months: jm, Skipped: js})
}
