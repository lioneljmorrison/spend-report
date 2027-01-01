package export

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Categorised is a transaction with its assigned category.
type Categorised struct {
	Date     time.Time
	Category string
	Amount   int64 // in cents; negative is money spent, as in Transaction
}

// CategorySpending is the spending in one category in one month.
type CategorySpending struct {
	Category string
	Amount   int64 // in cents spent
}

// MonthSpending is the spending in one month, by category, and its total.
type MonthSpending struct {
	Month      string // YYYY-MM
	Categories []CategorySpending
	Total      int64 // in cents spent
}

type monthKey struct {
	year  int
	month time.Month
}

func (k monthKey) compare(other monthKey) int {
	if c := cmp.Compare(k.year, other.year); c != 0 {
		return c
	}
	return cmp.Compare(k.month, other.month)
}

// ByMonth groups already-categorised transactions by calendar month and
// category and reports cents spent. Transactions in the Income category are
// left out, as are the months that contain only such transactions. Months run
// oldest first; within a month, categories run from largest amount to smallest,
// with equal amounts ordered by category name. Every category with a
// transaction is kept, even at zero or below.
func ByMonth(transactions []Categorised) []MonthSpending {
	if len(transactions) == 0 {
		return nil
	}

	byMonth := make(map[monthKey]map[string]int64)
	for _, tx := range transactions {
		if tx.Category == "Income" {
			continue
		}
		key := monthKey{tx.Date.Year(), tx.Date.Month()}
		byCategory := byMonth[key]
		if byCategory == nil {
			byCategory = make(map[string]int64)
			byMonth[key] = byCategory
		}
		byCategory[tx.Category] -= tx.Amount
	}

	keys := make([]monthKey, 0, len(byMonth))
	for key := range byMonth {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, monthKey.compare)

	months := make([]MonthSpending, 0, len(keys))
	for _, key := range keys {
		byCategory := byMonth[key]
		categories := make([]CategorySpending, 0, len(byCategory))
		var total int64
		for category, amount := range byCategory {
			categories = append(categories, CategorySpending{Category: category, Amount: amount})
			total += amount
		}
		slices.SortFunc(categories, func(a, b CategorySpending) int {
			if c := cmp.Compare(b.Amount, a.Amount); c != 0 {
				return c
			}
			return strings.Compare(a.Category, b.Category)
		})
		months = append(months, MonthSpending{
			Month:      fmt.Sprintf("%04d-%02d", key.year, key.month),
			Categories: categories,
			Total:      total,
		})
	}
	return months
}
