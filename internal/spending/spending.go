// Package spending adds up spending by month and category.
package spending

import (
	"cmp"
	"fmt"
	"math/big"
	"slices"
	"time"
)

// Transaction is one bank transaction with its category.
type Transaction struct {
	Date        time.Time
	Category    string
	AmountCents *big.Int // negative for money spent, as in bankexport.Transaction
}

// CategoryAmount is what was spent in one category.
type CategoryAmount struct {
	Category    string
	AmountCents *big.Int // positive for money spent
}

// Month is the spending of one calendar month.
type Month struct {
	Month      string // YYYY-MM, such as "2026-01"
	Categories []CategoryAmount
	TotalCents *big.Int // positive for money spent
}

type monthKey struct {
	year  int
	month int
}

func (k monthKey) String() string {
	return fmt.Sprintf("%04d-%02d", k.year, k.month)
}

type monthSpending struct {
	categories map[string]*big.Int
	hasAmount  bool
}

// ByMonth returns the spending of each calendar month, oldest first.
// Transactions in the category "Income" are left out. Any other transaction
// counts as spending, or as a refund that lowers its category in the month it
// arrives. Months with no spending or refund are left out, while a category
// with a transaction is listed even when its amount is zero. Amounts in the
// result are positive for money spent and are exact integer cents of any size.
func ByMonth(transactions []Transaction) []Month {
	byMonth := make(map[monthKey]*monthSpending)
	for _, tx := range transactions {
		if tx.Category == "Income" {
			continue
		}
		year, month, _ := tx.Date.Date()
		key := monthKey{year: year, month: int(month)}
		data := byMonth[key]
		if data == nil {
			data = &monthSpending{categories: make(map[string]*big.Int)}
			byMonth[key] = data
		}

		// A negative input amount is money spent, reported as a positive sum.
		spent := new(big.Int)
		if tx.AmountCents != nil {
			spent.Neg(tx.AmountCents)
		}
		if spent.Sign() != 0 {
			data.hasAmount = true
		}
		sum := data.categories[tx.Category]
		if sum == nil {
			sum = new(big.Int)
			data.categories[tx.Category] = sum
		}
		sum.Add(sum, spent)
	}

	keys := make([]monthKey, 0, len(byMonth))
	for key := range byMonth {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, func(a, b monthKey) int {
		if c := cmp.Compare(a.year, b.year); c != 0 {
			return c
		}
		return cmp.Compare(a.month, b.month)
	})

	months := make([]Month, 0, len(keys))
	for _, key := range keys {
		data := byMonth[key]
		if !data.hasAmount {
			continue
		}

		categories := make([]CategoryAmount, 0, len(data.categories))
		total := new(big.Int)
		for name, amount := range data.categories {
			categories = append(categories, CategoryAmount{
				Category:    name,
				AmountCents: new(big.Int).Set(amount),
			})
			total.Add(total, amount)
		}
		slices.SortFunc(categories, func(a, b CategoryAmount) int {
			if c := b.AmountCents.Cmp(a.AmountCents); c != 0 {
				return c
			}
			return cmp.Compare(a.Category, b.Category)
		})
		months = append(months, Month{
			Month:      key.String(),
			Categories: categories,
			TotalCents: total,
		})
	}
	return months
}
