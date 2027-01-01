// Package report groups spending by month and category.
package report

import (
	"cmp"
	"fmt"
	"math/big"
	"slices"
	"time"
)

// Spend is one transaction attributed to a category.
type Spend struct {
	Date     time.Time
	Category string
	Amount   int64 // cents; negative is money spent
}

// Entry is the money spent in one category in one month.
type Entry struct {
	Category string
	Amount   int64 // cents; money spent in the category, positive
}

// Month is the spending summary for one calendar month.
type Month struct {
	Month      string // "YYYY-MM"
	Categories []Entry
	Total      int64 // cents; sum of Categories' Amounts
}

type monthKey struct {
	year  int
	month time.Month
}

func (k monthKey) String() string {
	return fmt.Sprintf("%04d-%02d", k.year, k.month)
}

// ByMonth returns one Month for each calendar month with at least one
// transaction outside the "Income" category whose Amount is not 0, oldest
// first. Months whose transactions outside "Income" are all 0 are left out.
// Transactions in "Income" are ignored. Every category with a transaction in a
// returned month is listed, including those summing to 0. Categories are
// ordered by descending amount, with ties broken by ascending category name,
// and Total is the sum of their amounts. It returns an error if any category
// amount or monthly total does not fit in an int64.
func ByMonth(spends []Spend) ([]Month, error) {
	sums := make(map[monthKey]map[string]*big.Int)
	active := make(map[monthKey]bool)
	for _, s := range spends {
		if s.Category == "Income" {
			continue
		}
		key := monthKey{year: s.Date.Year(), month: s.Date.Month()}
		if s.Amount != 0 {
			active[key] = true
		}
		if sums[key] == nil {
			sums[key] = make(map[string]*big.Int)
		}
		if sums[key][s.Category] == nil {
			sums[key][s.Category] = new(big.Int)
		}
		sums[key][s.Category].Add(sums[key][s.Category], big.NewInt(s.Amount))
	}

	keys := make([]monthKey, 0, len(sums))
	for key := range sums {
		if !active[key] {
			continue
		}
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
		byCategory := sums[key]
		entries := make([]Entry, 0, len(byCategory))
		total := new(big.Int)
		for category, sum := range byCategory {
			amount := new(big.Int).Neg(sum)
			if !amount.IsInt64() {
				return nil, fmt.Errorf("category %q amount in %s exceeds int64", category, key)
			}
			entries = append(entries, Entry{Category: category, Amount: amount.Int64()})
			total.Add(total, amount)
		}
		if !total.IsInt64() {
			return nil, fmt.Errorf("month %s total exceeds int64", key)
		}
		slices.SortFunc(entries, func(a, b Entry) int {
			if c := cmp.Compare(b.Amount, a.Amount); c != 0 {
				return c
			}
			return cmp.Compare(a.Category, b.Category)
		})
		months = append(months, Month{
			Month:      key.String(),
			Categories: entries,
			Total:      total.Int64(),
		})
	}
	return months, nil
}
