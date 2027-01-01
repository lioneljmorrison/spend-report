// Package spending adds up categorised transactions by month.
package spending

import (
	"math/big"
	"sort"
	"time"

	"github.com/lioneljmorrison/spend-report/export"
)

// Entry is a transaction with the category it is in.
type Entry struct {
	Transaction export.Transaction
	Category    string
}

// CategoryAmount is what was spent in one category in a month.
type CategoryAmount struct {
	Category string
	Amount   *big.Int // in cents; positive is money spent
}

// Month is the spending of one calendar month.
type Month struct {
	Year       int
	Month      time.Month
	Categories []CategoryAmount // largest amount first, equal amounts by name
	Total      *big.Int         // in cents; the sum of the amounts in Categories
}

// monthKey identifies a calendar month.
type monthKey struct {
	year  int
	month time.Month
}

// ByMonth adds up the spending in entries for each month, oldest month first.
// The entries have amounts of zero or below and categories other than Income.
// For such entries, it returns one month for each calendar month with a
// transaction of negative amount. Amounts are exact, using integers only, so
// negating and adding large export cents never overflows or loses precision.
func ByMonth(entries []Entry) []Month {
	amounts := make(map[monthKey]map[string]*big.Int)
	active := make(map[monthKey]bool)

	for _, e := range entries {
		key := monthKey{year: e.Transaction.Date.Year(), month: e.Transaction.Date.Month()}
		categories := amounts[key]
		if categories == nil {
			categories = make(map[string]*big.Int)
			amounts[key] = categories
		}
		amount := categories[e.Category]
		if amount == nil {
			amount = new(big.Int)
			categories[e.Category] = amount
		}
		// Transaction amounts are signed in cents; spending is their negation.
		amount.Sub(amount, big.NewInt(e.Transaction.Amount))
		if e.Transaction.Amount < 0 {
			active[key] = true
		}
	}

	keys := make([]monthKey, 0, len(active))
	for key := range active {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].year != keys[j].year {
			return keys[i].year < keys[j].year
		}
		return keys[i].month < keys[j].month
	})

	months := make([]Month, 0, len(keys))
	for _, key := range keys {
		categories := amounts[key]
		list := make([]CategoryAmount, 0, len(categories))
		total := new(big.Int)
		for name, amount := range categories {
			list = append(list, CategoryAmount{Category: name, Amount: amount})
			total.Add(total, amount)
		}
		sort.Slice(list, func(i, j int) bool {
			if cmp := list[i].Amount.Cmp(list[j].Amount); cmp != 0 {
				return cmp > 0
			}
			return list[i].Category < list[j].Category
		})
		months = append(months, Month{
			Year:       key.year,
			Month:      key.month,
			Categories: list,
			Total:      total,
		})
	}
	return months
}
