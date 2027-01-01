package export_test

import (
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/lioneljmorrison/spend-report/export"
)

func checkAllMonths(t *testing.T, entries []export.Categorised, want []export.CategorySpending, wantTotal int64) {
	t.Helper()
	got, total, err := export.AllMonths(mustByMonth(t, entries))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, want) {
		t.Errorf("got categories %+v, want %+v", got, want)
	}
	if total != wantTotal {
		t.Errorf("got total %d, want %d", total, wantTotal)
	}
}

func TestAllMonthsAddsUpByCategory(t *testing.T) {
	tests := []struct {
		name      string
		entries   []export.Categorised
		want      []export.CategorySpending
		wantTotal int64
	}{
		{
			"ordered by the sums, not by any one month",
			slices.Concat(
				amounts(1, "Groceries", -500),
				amounts(1, "Home", -400),
				amounts(2, "Travel", -600),
				amounts(2, "Home", -400),
			),
			[]export.CategorySpending{
				{Category: "Home", Amount: 800},
				{Category: "Travel", Amount: 600},
				{Category: "Groceries", Amount: 500},
			},
			1900,
		},
		{
			"equal sums by name",
			slices.Concat(
				amounts(1, "Travel", -700),
				amounts(2, "Pets", -300),
				amounts(2, "Groceries", -700),
				amounts(3, "Pets", -400),
			),
			[]export.CategorySpending{
				{Category: "Groceries", Amount: 700},
				{Category: "Pets", Amount: 700},
				{Category: "Travel", Amount: 700},
			},
			2100,
		},
		{
			"refunds take sums to zero and below",
			slices.Concat(
				amounts(1, "Books", -300),
				amounts(2, "Books", 300),
				amounts(2, "Art", 1000),
				amounts(3, "Art", -250),
			),
			[]export.CategorySpending{
				{Category: "Books", Amount: 0},
				{Category: "Art", Amount: -750},
			},
			-750,
		},
		{
			"exact cents",
			slices.Concat(
				amounts(1, "Home", -9007199254740992),
				amounts(2, "Home", -1),
				amounts(3, "Travel", -1),
			),
			[]export.CategorySpending{
				{Category: "Home", Amount: 9007199254740993},
				{Category: "Travel", Amount: 1},
			},
			9007199254740994,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkAllMonths(t, tt.entries, tt.want, tt.wantTotal)
		})
	}
}

// The command asks for the sums only when there are more months, but AllMonths
// answers for any months that ByMonth can return.
func TestAllMonthsOfOneMonthOrNone(t *testing.T) {
	tests := []struct {
		name      string
		entries   []export.Categorised
		want      []export.CategorySpending
		wantTotal int64
	}{
		{
			"one month with one category",
			amounts(1, "Home", -500, -25),
			[]export.CategorySpending{{Category: "Home", Amount: 525}},
			525,
		},
		{
			"one month with equal amounts and refunds",
			slices.Concat(
				amounts(1, "Art", 200),
				amounts(1, "Travel", -700),
				amounts(1, "Books", -300, 300),
				amounts(1, "Home", -700),
			),
			[]export.CategorySpending{
				{Category: "Home", Amount: 700},
				{Category: "Travel", Amount: 700},
				{Category: "Books", Amount: 0},
				{Category: "Art", Amount: -200},
			},
			1200,
		},
		{"no months", nil, nil, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkAllMonths(t, tt.entries, tt.want, tt.wantTotal)
		})
	}
}

// Every month fits in each of these; only the sum of the months does not.
func TestAllMonthsRefusesOutOfRangeSums(t *testing.T) {
	tests := []struct {
		name    string
		entries []export.Categorised
	}{
		{"category just above maximum", slices.Concat(
			amounts(1, "Home", -math.MaxInt64),
			amounts(2, "Home", -1),
		)},
		{"category just below minimum", slices.Concat(
			amounts(1, "Home", math.MaxInt64, 1),
			amounts(2, "Home", 1),
		)},
		{"category above maximum, total fits", slices.Concat(
			amounts(1, "Home", -math.MaxInt64),
			amounts(2, "Home", -1),
			amounts(2, "Travel", math.MaxInt64),
		)},
		{"category that wraps back into range", slices.Concat(
			amounts(1, "Home", -math.MaxInt64),
			amounts(2, "Home", -math.MaxInt64),
			amounts(3, "Home", -math.MaxInt64),
		)},
		{"only the total above maximum", slices.Concat(
			amounts(1, "Home", -math.MaxInt64),
			amounts(2, "Travel", -1),
		)},
		{"only the total below minimum", slices.Concat(
			amounts(1, "Home", math.MaxInt64, 1),
			amounts(2, "Travel", 1),
		)},
		{"total that wraps back into range", slices.Concat(
			amounts(1, "Home", -math.MaxInt64),
			amounts(2, "Travel", -math.MaxInt64),
			amounts(3, "Groceries", -3),
		)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, total, err := export.AllMonths(mustByMonth(t, tt.entries))
			if got != nil || total != 0 || !errors.Is(err, export.ErrOverflow) {
				t.Errorf("AllMonths = %+v, %d, %v; want nil, 0, ErrOverflow", got, total, err)
			}
		})
	}
}

func TestAllMonthsAcceptsSumsThatComeBackIntoRange(t *testing.T) {
	tests := []struct {
		name      string
		entries   []export.Categorised
		want      []export.CategorySpending
		wantTotal int64
	}{
		{
			"category from above maximum",
			slices.Concat(
				amounts(1, "Home", -math.MaxInt64),
				amounts(2, "Home", -1),
				amounts(3, "Home", 1),
			),
			[]export.CategorySpending{{Category: "Home", Amount: math.MaxInt64}},
			math.MaxInt64,
		},
		{
			"category from below minimum",
			slices.Concat(
				amounts(1, "Home", math.MaxInt64, 1),
				amounts(2, "Home", 1),
				amounts(3, "Home", -1),
			),
			[]export.CategorySpending{{Category: "Home", Amount: math.MinInt64}},
			math.MinInt64,
		},
		{
			"total from above maximum",
			slices.Concat(
				amounts(1, "Home", -math.MaxInt64),
				amounts(2, "Travel", -1),
				amounts(3, "Groceries", 1),
			),
			[]export.CategorySpending{
				{Category: "Home", Amount: math.MaxInt64},
				{Category: "Travel", Amount: 1},
				{Category: "Groceries", Amount: -1},
			},
			math.MaxInt64,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Categories may be added up in map order, which changes from one
			// call to the next, so one call could miss a refused running sum.
			for range 100 {
				checkAllMonths(t, tt.entries, tt.want, tt.wantTotal)
			}
		})
	}
}
