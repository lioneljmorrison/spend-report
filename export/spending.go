package export

import (
	"cmp"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strings"
	"time"
)

// ErrOverflow is returned when a final spending total is outside the int64 range.
var ErrOverflow = errors.New("export: spending total out of range")

// Categorised is a transaction with its assigned category.
type Categorised struct {
	Date     time.Time
	Category string
	Amount   int64 // in cents; negative is money spent, as in Transaction
}

// CategorySpending is the spending in one category, in one month or in total.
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
//
// Sums are kept exact regardless of how far a running total leaves the int64
// range. If any final category total or monthly total is outside the int64
// range, ByMonth returns nil and ErrOverflow.
func ByMonth(transactions []Categorised) ([]MonthSpending, error) {
	if len(transactions) == 0 {
		return nil, nil
	}

	byMonth := make(map[monthKey]map[string]*big.Int)
	for _, tx := range transactions {
		if tx.Category == "Income" {
			continue
		}
		key := monthKey{tx.Date.Year(), tx.Date.Month()}
		byCategory := byMonth[key]
		if byCategory == nil {
			byCategory = make(map[string]*big.Int)
			byMonth[key] = byCategory
		}
		sum := byCategory[tx.Category]
		if sum == nil {
			sum = new(big.Int)
			byCategory[tx.Category] = sum
		}
		sum.Sub(sum, big.NewInt(tx.Amount))
	}

	keys := make([]monthKey, 0, len(byMonth))
	for key := range byMonth {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, monthKey.compare)

	if len(keys) == 0 {
		return nil, nil
	}

	months := make([]MonthSpending, 0, len(keys))
	for _, key := range keys {
		byCategory := byMonth[key]
		categories := make([]CategorySpending, 0, len(byCategory))
		total := new(big.Int)
		for category, sum := range byCategory {
			if !sum.IsInt64() {
				return nil, ErrOverflow
			}
			amount := sum.Int64()
			categories = append(categories, CategorySpending{Category: category, Amount: amount})
			total.Add(total, sum)
		}
		if !total.IsInt64() {
			return nil, ErrOverflow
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
			Total:      total.Int64(),
		})
	}
	return months, nil
}

// AllMonths adds up the spending from months by category and in total.
// Categories run from largest amount to smallest, with equal amounts ordered by
// category name. Every category is kept, even at zero or below.
//
// Sums are kept exact regardless of how far a running total leaves the int64
// range. If any final category total or the final overall total is outside the
// int64 range, AllMonths returns nil and ErrOverflow.
func AllMonths(months []MonthSpending) ([]CategorySpending, int64, error) {
	byCategory := make(map[string]*big.Int)
	for _, month := range months {
		for _, c := range month.Categories {
			sum := byCategory[c.Category]
			if sum == nil {
				sum = new(big.Int)
				byCategory[c.Category] = sum
			}
			sum.Add(sum, big.NewInt(c.Amount))
		}
	}

	categories := make([]CategorySpending, 0, len(byCategory))
	total := new(big.Int)
	for category, sum := range byCategory {
		if !sum.IsInt64() {
			return nil, 0, ErrOverflow
		}
		categories = append(categories, CategorySpending{Category: category, Amount: sum.Int64()})
		total.Add(total, sum)
	}
	if !total.IsInt64() {
		return nil, 0, ErrOverflow
	}
	slices.SortFunc(categories, func(a, b CategorySpending) int {
		if c := cmp.Compare(b.Amount, a.Amount); c != 0 {
			return c
		}
		return strings.Compare(a.Category, b.Category)
	})
	return categories, total.Int64(), nil
}
