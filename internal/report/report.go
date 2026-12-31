// Package report summarises spending by month and category.
package report

import (
	"cmp"
	"slices"

	"github.com/lioneljmorrison/spend-report/internal/export"
)

// CategorySpend is the total spent in one category during a month, in
// positive hundredths (so -5420 in an export is 5420 spent).
type CategorySpend struct {
	Category string
	Amount   int64
}

// MonthSpend is the spending summary for one calendar month.
type MonthSpend struct {
	Month      string
	Categories []CategorySpend
	Total      int64
}

// ByMonth groups tx by calendar month (YYYY-MM in UTC) and category, negating
// each amount so spending is positive hundredths. Every category with a
// transaction in a month is listed, even at 0. Empty months are omitted;
// months run oldest to newest, and categories run from largest amount to
// smallest, breaking ties by name.
func ByMonth(tx []export.Transaction) []MonthSpend {
	byMonth := map[string]map[string]int64{}
	for _, t := range tx {
		month := t.Date.UTC().Format("2006-01")
		if byMonth[month] == nil {
			byMonth[month] = map[string]int64{}
		}
		byMonth[month][t.Category] += -t.Amount
	}

	months := make([]MonthSpend, 0, len(byMonth))
	for month, amounts := range byMonth {
		cats := make([]CategorySpend, 0, len(amounts))
		var total int64
		for category, amount := range amounts {
			cats = append(cats, CategorySpend{Category: category, Amount: amount})
			total += amount
		}
		slices.SortFunc(cats, func(a, b CategorySpend) int {
			if c := cmp.Compare(b.Amount, a.Amount); c != 0 {
				return c
			}
			return cmp.Compare(a.Category, b.Category)
		})
		months = append(months, MonthSpend{Month: month, Categories: cats, Total: total})
	}
	slices.SortFunc(months, func(a, b MonthSpend) int {
		return cmp.Compare(a.Month, b.Month)
	})
	return months
}
