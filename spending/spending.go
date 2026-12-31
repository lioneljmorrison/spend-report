// Package spending adds up bank transactions by month and category.
package spending

import (
	"math/big"
	"sort"

	"github.com/lioneljmorrison/spend-report/bank"
	"github.com/lioneljmorrison/spend-report/category"
)

// Category is what was spent in one category in a month.
type Category struct {
	Name        string   // the category's name, as category.Rules.Category gives it
	AmountCents *big.Int // exact amount in cents, positive for money spent; never nil
}

// Month is what was spent in one calendar month.
type Month struct {
	Month      string     // the month as YYYY-MM, such as "2028-01"
	Categories []Category // largest amount first, equal amounts by name
	TotalCents *big.Int   // exact sum of the amounts of Categories; never nil
}

// ByMonth adds up transactions by month and category, oldest month first.
// Transactions in the category "Income" are left out. AmountCents is negative
// for money spent, so each other transaction's amount is negated before adding
// it up: money coming in is a refund that lowers its category in the month it
// arrives, which can take the category and the month's total to zero or below.
// Months with no spending or refund, or with only 0.00 transactions, are left
// out. The transactions and their amounts are untouched.
func ByMonth(transactions []bank.Transaction, rules category.Rules) []Month {
	type totals struct {
		month      Month
		categories map[string]*big.Int
		active     bool
	}
	byName := make(map[string]*totals)
	for _, tx := range transactions {
		name := rules.Category(tx)
		if name == "Income" {
			continue
		}
		key := tx.Date.Format("2006-01")
		m := byName[key]
		if m == nil {
			m = &totals{
				month:      Month{Month: key, TotalCents: new(big.Int)},
				categories: make(map[string]*big.Int),
			}
			byName[key] = m
		}

		amount := new(big.Int).Neg(tx.AmountCents)
		if amount.Sign() != 0 {
			m.active = true
		}
		cents := m.categories[name]
		if cents == nil {
			cents = new(big.Int)
			m.categories[name] = cents
		}
		cents.Add(cents, amount)
		m.month.TotalCents.Add(m.month.TotalCents, amount)
	}

	keys := make([]string, 0, len(byName))
	for key, m := range byName {
		if m.active {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)

	months := make([]Month, 0, len(keys))
	for _, key := range keys {
		m := byName[key]
		for name, cents := range m.categories {
			m.month.Categories = append(m.month.Categories, Category{Name: name, AmountCents: cents})
		}
		sort.Slice(m.month.Categories, func(i, j int) bool {
			cmp := m.month.Categories[i].AmountCents.Cmp(m.month.Categories[j].AmountCents)
			if cmp != 0 {
				return cmp > 0
			}
			return m.month.Categories[i].Name < m.month.Categories[j].Name
		})
		months = append(months, m.month)
	}
	return months
}
