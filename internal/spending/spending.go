// Package spending adds up what was spent each month, by category.
package spending

import (
	"cmp"
	"fmt"
	"math/big"
	"slices"
	"time"

	"github.com/lioneljmorrison/spend-report/internal/category"
	"github.com/lioneljmorrison/spend-report/internal/export"
)

// Category is what was spent in one category in one month.
type Category struct {
	Name   string
	Amount *big.Int // in cents; positive is money spent, negative is more refunded than spent
}

// Month is what was spent in one month.
type Month struct {
	Month      string     // YYYY-MM
	Categories []Category // largest amount first, equal amounts by name
	Total      *big.Int   // in cents; the sum of the amounts of Categories
}

// monthKey identifies a calendar month for sorting oldest first.
type monthKey struct {
	year  int
	month time.Month
}

// totals holds the amounts of one month while adding up. hasNonZero records
// whether the month has any spending or refund; an amount of 0 alone does not
// keep a month in the result.
type totals struct {
	categories map[string]*big.Int
	hasNonZero bool
}

// ByMonth adds up spending by month and category, oldest month first.
func ByMonth(txs []export.Transaction, rules category.Rules) []Month {
	byMonth := make(map[monthKey]*totals)
	for _, tx := range txs {
		name := rules.Category(tx.Description)
		if name == category.Income {
			continue
		}
		key := monthKey{tx.Date.Year(), tx.Date.Month()}
		m := byMonth[key]
		if m == nil {
			m = &totals{categories: make(map[string]*big.Int)}
			byMonth[key] = m
		}
		amount := m.categories[name]
		if amount == nil {
			amount = new(big.Int)
			m.categories[name] = amount
		}
		// An export amount is negative for money spent, so subtract it.
		// big.Int keeps the full range, including -MinInt64, exact.
		amount.Sub(amount, big.NewInt(tx.Amount))
		if tx.Amount != 0 {
			m.hasNonZero = true
		}
	}

	keys := make([]monthKey, 0, len(byMonth))
	for key := range byMonth {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, func(a, b monthKey) int {
		if a.year != b.year {
			return cmp.Compare(a.year, b.year)
		}
		return cmp.Compare(a.month, b.month)
	})

	var out []Month
	for _, key := range keys {
		m := byMonth[key]
		if !m.hasNonZero {
			continue
		}
		cats := make([]Category, 0, len(m.categories))
		total := new(big.Int)
		for name, amount := range m.categories {
			cats = append(cats, Category{Name: name, Amount: amount})
			total.Add(total, amount)
		}
		slices.SortFunc(cats, func(a, b Category) int {
			if c := b.Amount.Cmp(a.Amount); c != 0 {
				return c
			}
			return cmp.Compare(a.Name, b.Name)
		})
		out = append(out, Month{
			Month:      fmt.Sprintf("%04d-%02d", key.year, key.month),
			Categories: cats,
			Total:      total,
		})
	}
	return out
}
