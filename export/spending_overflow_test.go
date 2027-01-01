package export_test

import (
	"errors"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lioneljmorrison/spend-report/export"
)

// amounts gives one transaction in the category for each amount, all in the
// same month of 2026.
func amounts(month time.Month, category string, cents ...int64) []export.Categorised {
	var entries []export.Categorised
	for _, c := range cents {
		entries = append(entries, export.Categorised{Date: day(2026, month, 1), Category: category, Amount: c})
	}
	return entries
}

// january is a report with January 2026 as its only month.
func january(total int64, categories ...export.CategorySpending) []export.MonthSpending {
	return []export.MonthSpending{{Month: "2026-01", Categories: categories, Total: total}}
}

func checkOverflow(t *testing.T, entries []export.Categorised) {
	t.Helper()
	got, err := export.ByMonth(entries)
	if got != nil || !errors.Is(err, export.ErrOverflow) {
		t.Errorf("ByMonth = %+v, %v; want nil, ErrOverflow", got, err)
	}
}

func TestByMonthRefusesOutOfRangeCategoryTotals(t *testing.T) {
	tests := []struct {
		name    string
		entries []export.Categorised
	}{
		{"minimum transaction", amounts(1, "Home", math.MinInt64)},
		{"just above maximum", amounts(1, "Home", -math.MaxInt64, -1)},
		{"just below minimum", amounts(1, "Home", math.MaxInt64, 2)},
		{"minimum transaction, month fits", slices.Concat(
			amounts(1, "Home", math.MinInt64),
			amounts(1, "Travel", 1),
		)},
		{"above maximum, month fits", slices.Concat(
			amounts(1, "Groceries", -math.MaxInt64, -1),
			amounts(1, "Travel", math.MaxInt64),
		)},
		{"below minimum, month fits", slices.Concat(
			amounts(1, "Travel", math.MaxInt64, 2),
			amounts(1, "Home", -math.MaxInt64),
		)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkOverflow(t, tt.entries)
		})
	}
}

// Every category fits here; only the month does not.
func TestByMonthRefusesOutOfRangeMonthlyTotals(t *testing.T) {
	tests := []struct {
		name    string
		entries []export.Categorised
	}{
		{"just above maximum", slices.Concat(
			amounts(1, "Home", -math.MaxInt64),
			amounts(1, "Travel", -1),
		)},
		{"just below minimum", slices.Concat(
			amounts(1, "Home", math.MaxInt64),
			amounts(1, "Travel", 2),
		)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkOverflow(t, tt.entries)
		})
	}
}

// Kept in 64 bits, these totals wrap all the way round to a value that looks
// like an ordinary amount.
func TestByMonthRefusesTotalsThatWrapBackIntoRange(t *testing.T) {
	tests := []struct {
		name    string
		entries []export.Categorised
	}{
		{"category of two minimum transactions", amounts(1, "Home", math.MinInt64, math.MinInt64)},
		{"category of three large payments", amounts(1, "Home", -math.MaxInt64, -math.MaxInt64, -math.MaxInt64)},
		{"category of large refunds", amounts(1, "Home", math.MaxInt64, math.MaxInt64, 2)},
		{"categories that cancel out", slices.Concat(
			amounts(1, "Home", math.MinInt64, math.MinInt64),
			amounts(1, "Travel", math.MaxInt64, math.MaxInt64, 2),
		)},
		{"month of large payments", slices.Concat(
			amounts(1, "Groceries", -math.MaxInt64),
			amounts(1, "Home", -math.MaxInt64),
			amounts(1, "Travel", -2),
		)},
		{"month of large refunds", slices.Concat(
			amounts(1, "Groceries", math.MaxInt64),
			amounts(1, "Home", math.MaxInt64),
			amounts(1, "Travel", 2),
		)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkOverflow(t, tt.entries)
		})
	}
}

func TestByMonthRefusesOverflowInAnyMonth(t *testing.T) {
	tests := []struct {
		name    string
		entries []export.Categorised
	}{
		{"first month", slices.Concat(
			amounts(1, "Travel", -math.MaxInt64, -1),
			amounts(2, "Home", -10),
		)},
		{"last month", slices.Concat(
			amounts(1, "Home", -10),
			amounts(2, "Travel", -math.MaxInt64, -1),
		)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkOverflow(t, tt.entries)
		})
	}
}

func TestByMonthAcceptsTotalsAtLimits(t *testing.T) {
	tests := []struct {
		name    string
		entries []export.Categorised
		want    []export.MonthSpending
	}{
		{
			"category at maximum",
			amounts(1, "Home", -math.MaxInt64),
			january(math.MaxInt64, export.CategorySpending{Category: "Home", Amount: math.MaxInt64}),
		},
		{
			"category at minimum",
			amounts(1, "Home", math.MaxInt64, 1),
			january(math.MinInt64, export.CategorySpending{Category: "Home", Amount: math.MinInt64}),
		},
		{
			"month at maximum",
			slices.Concat(amounts(1, "Home", -math.MaxInt64+1), amounts(1, "Travel", -1)),
			january(math.MaxInt64,
				export.CategorySpending{Category: "Home", Amount: math.MaxInt64 - 1},
				export.CategorySpending{Category: "Travel", Amount: 1},
			),
		},
		{
			"month at minimum",
			slices.Concat(amounts(1, "Home", math.MaxInt64), amounts(1, "Travel", 1)),
			january(math.MinInt64,
				export.CategorySpending{Category: "Travel", Amount: -1},
				export.CategorySpending{Category: "Home", Amount: -math.MaxInt64},
			),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkMonths(t, mustByMonth(t, tt.entries), tt.want)
		})
	}
}

func TestByMonthAcceptsCategoryTotalsThatComeBackIntoRange(t *testing.T) {
	tests := []struct {
		name  string
		cents []int64
		want  int64
	}{
		{"from above maximum", []int64{-math.MaxInt64, -1, 1}, math.MaxInt64},
		{"from below minimum", []int64{math.MaxInt64, 1, 1, -1}, math.MinInt64},
		{"minimum transaction first", []int64{math.MinInt64, 1}, math.MaxInt64},
		{"minimum transaction last", []int64{1, math.MinInt64}, math.MaxInt64},
		{"from beyond 64 bits of spending", []int64{math.MinInt64, math.MinInt64, math.MaxInt64, math.MaxInt64, 3}, -1},
		{"from beyond 64 bits of refunds", []int64{math.MaxInt64, math.MaxInt64, 3, math.MinInt64, math.MinInt64}, -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkMonths(t, mustByMonth(t, amounts(1, "Home", tt.cents...)),
				january(tt.want, export.CategorySpending{Category: "Home", Amount: tt.want}))
		})
	}
}

func TestByMonthAcceptsMonthlyTotalsThatComeBackIntoRange(t *testing.T) {
	tests := []struct {
		name    string
		entries []export.Categorised
		want    []export.MonthSpending
	}{
		{
			"from above maximum",
			slices.Concat(
				amounts(1, "Home", -math.MaxInt64),
				amounts(1, "Groceries", -1),
				amounts(1, "Travel", math.MaxInt64),
			),
			january(1,
				export.CategorySpending{Category: "Home", Amount: math.MaxInt64},
				export.CategorySpending{Category: "Groceries", Amount: 1},
				export.CategorySpending{Category: "Travel", Amount: -math.MaxInt64},
			),
		},
		{
			"from below minimum",
			slices.Concat(
				amounts(1, "Home", math.MaxInt64),
				amounts(1, "Groceries", 2),
				amounts(1, "Travel", -math.MaxInt64),
			),
			january(-2,
				export.CategorySpending{Category: "Travel", Amount: math.MaxInt64},
				export.CategorySpending{Category: "Groceries", Amount: -2},
				export.CategorySpending{Category: "Home", Amount: -math.MaxInt64},
			),
		},
		{
			"from beyond 64 bits",
			slices.Concat(
				amounts(1, "Home", -math.MaxInt64),
				amounts(1, "Groceries", -math.MaxInt64),
				amounts(1, "Pets", -3),
				amounts(1, "Zoo", math.MaxInt64),
				amounts(1, "Travel", math.MaxInt64),
			),
			january(3,
				export.CategorySpending{Category: "Groceries", Amount: math.MaxInt64},
				export.CategorySpending{Category: "Home", Amount: math.MaxInt64},
				export.CategorySpending{Category: "Pets", Amount: 3},
				export.CategorySpending{Category: "Travel", Amount: -math.MaxInt64},
				export.CategorySpending{Category: "Zoo", Amount: -math.MaxInt64},
			),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Categories may be added up in map order, which changes from one
			// call to the next, so one call could miss a refused running sum.
			for range 100 {
				checkMonths(t, mustByMonth(t, tt.entries), tt.want)
			}
		})
	}
}

func TestByMonthIgnoresOutOfRangeIncome(t *testing.T) {
	tests := []struct {
		name    string
		entries []export.Categorised
		want    []export.MonthSpending
	}{
		{"only income", amounts(1, "Income", math.MaxInt64, math.MaxInt64), nil},
		{"minimum income transaction", amounts(1, "Income", math.MinInt64), nil},
		{
			"income beside spending",
			slices.Concat(amounts(1, "Income", math.MaxInt64, math.MaxInt64), amounts(1, "Home", -100)),
			january(100, export.CategorySpending{Category: "Home", Amount: 100}),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkMonths(t, mustByMonth(t, tt.entries), tt.want)
		})
	}
}

func TestByMonthHandlesReaderMinimumAmount(t *testing.T) {
	transactions, err := export.Read(strings.NewReader(header + "2026-01-01,Harbour Rent,-92233720368547758.08\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(transactions) != 1 {
		t.Fatalf("got %d transactions, want 1", len(transactions))
	}
	entries := amounts(1, "Home", transactions[0].Amount)
	checkOverflow(t, entries)

	// A refund of one cent brings the same payment back into range.
	entries = append(entries, amounts(1, "Home", 1)...)
	checkMonths(t, mustByMonth(t, entries),
		january(math.MaxInt64, export.CategorySpending{Category: "Home", Amount: math.MaxInt64}))
}
