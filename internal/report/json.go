package report

import (
	"encoding/json"
	"strings"

	"github.com/lioneljmorrison/spend-report/internal/bankexport"
	"github.com/lioneljmorrison/spend-report/internal/spending"
)

type jsonCategory struct {
	Category string `json:"category"`
	Amount   string `json:"amount"`
}

type jsonMonth struct {
	Month      string         `json:"month"`
	Categories []jsonCategory `json:"categories"`
	Total      string         `json:"total"`
}

type jsonSkipped struct {
	Line   int    `json:"line"`
	Reason string `json:"reason"`
}

type jsonReport struct {
	Months  []jsonMonth   `json:"months"`
	Skipped []jsonSkipped `json:"skipped"`
}

// JSON returns the whole JSON report for the months and skipped rows, indented
// by two spaces and ending with one newline. Amounts and totals are exact text
// with two decimal places, and the given months are not modified.
func JSON(months []spending.Month, skipped []bankexport.Skipped) (string, error) {
	out := jsonReport{
		Months:  make([]jsonMonth, 0, len(months)),
		Skipped: make([]jsonSkipped, 0, len(skipped)),
	}
	for _, m := range months {
		categories := make([]jsonCategory, 0, len(m.Categories))
		for _, c := range m.Categories {
			categories = append(categories, jsonCategory{
				Category: c.Category,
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
		out.Skipped = append(out.Skipped, jsonSkipped{
			Line:   row.Line,
			Reason: row.Reason,
		})
	}

	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		return "", err
	}
	return b.String(), nil
}
