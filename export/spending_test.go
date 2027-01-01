package export_test

import (
	"testing"

	"github.com/lioneljmorrison/spend-report/export"
)

func checkMonths(t *testing.T, got, want []export.MonthSpending) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d months, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		g := got[i]
		if g.Month != w.Month {
			t.Errorf("month %d: got %q, want %q", i, g.Month, w.Month)
		}
		if g.Total != w.Total {
			t.Errorf("month %s: got total %d, want %d", w.Month, g.Total, w.Total)
		}
		if len(g.Categories) != len(w.Categories) {
			t.Errorf("month %s: got %d categories, want %d: %+v", w.Month, len(g.Categories), len(w.Categories), g.Categories)
			continue
		}
		for j, wc := range w.Categories {
			gc := g.Categories[j]
			if gc.Category != wc.Category || gc.Amount != wc.Amount {
				t.Errorf("month %s category %d: got %+v, want %+v", w.Month, j, gc, wc)
			}
		}
	}
}

func mustByMonth(t *testing.T, entries []export.Categorised) []export.MonthSpending {
	t.Helper()
	got, err := export.ByMonth(entries)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestByMonthEmpty(t *testing.T) {
	for _, in := range [][]export.Categorised{nil, []export.Categorised{}} {
		got, err := export.ByMonth(in)
		if got != nil || err != nil {
			t.Errorf("ByMonth(%v) = %+v, %v; want nil, nil", in, got, err)
		}
	}
}

func TestByMonthMonthsOldestFirst(t *testing.T) {
	entries := []export.Categorised{
		{Date: day(2026, 3, 19), Category: "Travel", Amount: -1200},
		{Date: day(2025, 12, 31), Category: "Home", Amount: -100},
		{Date: day(2026, 1, 5), Category: "Groceries", Amount: -2500},
		{Date: day(2026, 3, 2), Category: "Groceries", Amount: -500},
		{Date: day(2026, 1, 28), Category: "Travel", Amount: -300},
	}
	checkMonths(t, mustByMonth(t, entries), []export.MonthSpending{
		{
			Month: "2025-12",
			Categories: []export.CategorySpending{
				{Category: "Home", Amount: 100},
			},
			Total: 100,
		},
		{
			Month: "2026-01",
			Categories: []export.CategorySpending{
				{Category: "Groceries", Amount: 2500},
				{Category: "Travel", Amount: 300},
			},
			Total: 2800,
		},
		{
			Month: "2026-03",
			Categories: []export.CategorySpending{
				{Category: "Travel", Amount: 1200},
				{Category: "Groceries", Amount: 500},
			},
			Total: 1700,
		},
	})
}

func TestByMonthSumsTransactionsBeforeOrdering(t *testing.T) {
	entries := []export.Categorised{
		{Date: day(2026, 4, 1), Category: "Groceries", Amount: -3000},
		{Date: day(2026, 4, 4), Category: "Travel", Amount: -5000},
		{Date: day(2026, 4, 9), Category: "Groceries", Amount: -2500},
	}
	checkMonths(t, mustByMonth(t, entries), []export.MonthSpending{
		{
			Month: "2026-04",
			Categories: []export.CategorySpending{
				{Category: "Groceries", Amount: 5500},
				{Category: "Travel", Amount: 5000},
			},
			Total: 10500,
		},
	})
}

func TestByMonthOrdersCategoriesByAmountThenName(t *testing.T) {
	entries := []export.Categorised{
		{Date: day(2026, 5, 1), Category: "Zoo", Amount: 0},
		{Date: day(2026, 5, 2), Category: "Art", Amount: 0},
		{Date: day(2026, 5, 3), Category: "Travel", Amount: -700},
		{Date: day(2026, 5, 4), Category: "Home", Amount: -2000},
		{Date: day(2026, 5, 5), Category: "Groceries", Amount: -700},
		{Date: day(2026, 5, 6), Category: "Pets", Amount: -700},
	}
	checkMonths(t, mustByMonth(t, entries), []export.MonthSpending{
		{
			Month: "2026-05",
			Categories: []export.CategorySpending{
				{Category: "Home", Amount: 2000},
				{Category: "Groceries", Amount: 700},
				{Category: "Pets", Amount: 700},
				{Category: "Travel", Amount: 700},
				{Category: "Art", Amount: 0},
				{Category: "Zoo", Amount: 0},
			},
			Total: 4100,
		},
	})
}

func TestByMonthTotalsAreExactCents(t *testing.T) {
	entries := []export.Categorised{
		{Date: day(2026, 6, 1), Category: "Groceries", Amount: -9007199254740993},
		{Date: day(2026, 6, 2), Category: "Groceries", Amount: -1},
		{Date: day(2026, 6, 3), Category: "Travel", Amount: -1},
	}
	checkMonths(t, mustByMonth(t, entries), []export.MonthSpending{
		{
			Month: "2026-06",
			Categories: []export.CategorySpending{
				{Category: "Groceries", Amount: 9007199254740994},
				{Category: "Travel", Amount: 1},
			},
			Total: 9007199254740995,
		},
	})
}

func TestByMonthExcludesIncomeAndOffsetsRefunds(t *testing.T) {
	entries := []export.Categorised{
		{Date: day(2026, 7, 1), Category: "Groceries", Amount: -1000},
		{Date: day(2026, 7, 2), Category: "Groceries", Amount: 1000},
		{Date: day(2026, 7, 3), Category: "Home", Amount: -300},
		{Date: day(2026, 7, 4), Category: "Home", Amount: 500},
		{Date: day(2026, 7, 5), Category: "Income", Amount: 250000},
		{Date: day(2026, 8, 1), Category: "Income", Amount: 180000},
	}
	checkMonths(t, mustByMonth(t, entries), []export.MonthSpending{
		{
			Month: "2026-07",
			Categories: []export.CategorySpending{
				{Category: "Groceries", Amount: 0},
				{Category: "Home", Amount: -200},
			},
			Total: -200,
		},
	})
}
