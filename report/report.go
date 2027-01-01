// Package report groups spending by month and category.
package report

import (
	"cmp"
	"fmt"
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

// ByMonth returns one Month for each calendar month with a transaction in
// spends, oldest first. Categories are ordered by descending amount, with ties
// broken by ascending category name, and Total is the sum of their amounts.
func ByMonth(spends []Spend) []Month {
	sums := make(map[monthKey]map[string]int64)
	for _, s := range spends {
		key := monthKey{year: s.Date.Year(), month: s.Date.Month()}
		if sums[key] == nil {
			sums[key] = make(map[string]int64)
		}
		sums[key][s.Category] += s.Amount
	}

	keys := make([]monthKey, 0, len(sums))
	for key := range sums {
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
		var total int64
		for category, sum := range byCategory {
			amount := -sum
			entries = append(entries, Entry{Category: category, Amount: amount})
			total += amount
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
			Total:      total,
		})
	}
	return months
}
