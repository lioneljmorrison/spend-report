package report

import (
	"encoding/json"
	"fmt"
	"io"
	"unicode/utf8"

	"github.com/lioneljmorrison/spend-report/export"
	"github.com/lioneljmorrison/spend-report/spending"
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

// JSON writes the spending report as one indented JSON object to w, ending in a
// newline, in the order given: months and skipped, with each month's categories
// and the skipped rows kept in the order they were given. It neither sorts,
// filters nor adds up the months, categories, totals or skipped rows. Months
// are written as YYYY-MM, and amounts and totals are written in full from their
// exact cent values with two digits after the point. Empty lists are written as
// []. A category name that is not valid UTF-8 is refused with an error and
// nothing is written. JSON still returns an error if writing to w fails.
func JSON(w io.Writer, months []spending.Month, skipped []export.Skipped) error {
	for _, m := range months {
		for _, c := range m.Categories {
			if !utf8.ValidString(c.Category) {
				return fmt.Errorf("report: category %q is not valid UTF-8", c.Category)
			}
		}
	}

	out := jsonReport{
		Months:  make([]jsonMonth, 0, len(months)),
		Skipped: make([]jsonSkipped, 0, len(skipped)),
	}
	for _, m := range months {
		categories := make([]jsonCategory, 0, len(m.Categories))
		for _, c := range m.Categories {
			categories = append(categories, jsonCategory{
				Category: c.Category,
				Amount:   formatAmount(c.Amount),
			})
		}
		out.Months = append(out.Months, jsonMonth{
			Month:      fmt.Sprintf("%04d-%02d", m.Year, m.Month),
			Categories: categories,
			Total:      formatAmount(m.Total),
		})
	}
	for _, s := range skipped {
		out.Skipped = append(out.Skipped, jsonSkipped{
			Line:   s.Line,
			Reason: s.Reason,
		})
	}

	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		return fmt.Errorf("report: %w", err)
	}
	return nil
}
