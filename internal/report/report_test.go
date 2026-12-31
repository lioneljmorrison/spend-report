package report_test

import (
	"slices"
	"testing"
	"time"

	"github.com/lioneljmorrison/spend-report/internal/export"
	"github.com/lioneljmorrison/spend-report/internal/report"
)

func date(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func checkMonths(t *testing.T, got, want []report.MonthSpend) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d months, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i].Month != want[i].Month {
			t.Errorf("month %d: Month = %q, want %q", i, got[i].Month, want[i].Month)
		}
		if got[i].Total != want[i].Total {
			t.Errorf("month %d (%s): Total = %d, want %d", i, got[i].Month, got[i].Total, want[i].Total)
		}
		if !slices.Equal(got[i].Categories, want[i].Categories) {
			t.Errorf("month %d (%s): Categories = %+v, want %+v", i, got[i].Month, got[i].Categories, want[i].Categories)
		}
	}
}

func TestByMonthEmpty(t *testing.T) {
	for _, tc := range []struct {
		name string
		tx   []export.Transaction
	}{
		{"nil slice", nil},
		{"empty slice", []export.Transaction{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := report.ByMonth(tc.tx)
			if len(got) != 0 {
				t.Fatalf("got %+v, want empty", got)
			}
		})
	}
}

func TestByMonthSumsCategoriesAndTotal(t *testing.T) {
	tx := []export.Transaction{
		{Date: date(2026, 1, 3), Description: "Greenway Grocers", Amount: -5420, Category: "Groceries"},
		{Date: date(2026, 1, 5), Description: "Corner Cafe", Amount: -450, Category: "Eating out"},
		{Date: date(2026, 1, 9), Description: "GREENWAY GROCERS 114", Amount: -3105, Category: "Groceries"},
		{Date: date(2026, 1, 12), Description: "City Buses", Amount: -2000, Category: "Travel"},
		{Date: date(2026, 1, 25), Description: "Harbour Books", Amount: -1550, Category: "Other"},
	}

	got := report.ByMonth(tx)
	want := []report.MonthSpend{
		{
			Month: "2026-01",
			Categories: []report.CategorySpend{
				{Category: "Groceries", Amount: 8525},
				{Category: "Travel", Amount: 2000},
				{Category: "Other", Amount: 1550},
				{Category: "Eating out", Amount: 450},
			},
			Total: 12525,
		},
	}
	checkMonths(t, got, want)
}

func TestByMonthOrdersMonthsOldestFirst(t *testing.T) {
	tx := []export.Transaction{
		{Date: date(2026, 4, 2), Description: "Corner Cafe", Amount: -500, Category: "Eating out"},
		{Date: date(2025, 12, 31), Description: "Harbour Books", Amount: -1200, Category: "Other"},
		{Date: date(2026, 1, 15), Description: "Greenway Grocers", Amount: -1875, Category: "Groceries"},
		{Date: date(2026, 4, 1), Description: "Greenway Grocers", Amount: -700, Category: "Groceries"},
	}

	got := report.ByMonth(tx)
	want := []report.MonthSpend{
		{
			Month:      "2025-12",
			Categories: []report.CategorySpend{{Category: "Other", Amount: 1200}},
			Total:      1200,
		},
		{
			Month:      "2026-01",
			Categories: []report.CategorySpend{{Category: "Groceries", Amount: 1875}},
			Total:      1875,
		},
		{
			Month: "2026-04",
			Categories: []report.CategorySpend{
				{Category: "Groceries", Amount: 700},
				{Category: "Eating out", Amount: 500},
			},
			Total: 1200,
		},
	}
	checkMonths(t, got, want)
}

func TestByMonthOrdersCategoriesByAmountThenName(t *testing.T) {
	tx := []export.Transaction{
		{Date: date(2026, 2, 1), Description: "Lamp & Co", Amount: -1875, Category: "Home"},
		{Date: date(2026, 2, 2), Description: "City Buses", Amount: -1875, Category: "Travel"},
		{Date: date(2026, 2, 3), Description: "Greenway Grocers", Amount: -1875, Category: "Groceries"},
		{Date: date(2026, 2, 4), Description: "Harbour Books", Amount: -3000, Category: "Other"},
		{Date: date(2026, 2, 5), Description: "Corner Cafe", Amount: -450, Category: "Eating out"},
	}

	got := report.ByMonth(tx)
	want := []report.MonthSpend{
		{
			Month: "2026-02",
			Categories: []report.CategorySpend{
				{Category: "Other", Amount: 3000},
				{Category: "Groceries", Amount: 1875},
				{Category: "Home", Amount: 1875},
				{Category: "Travel", Amount: 1875},
				{Category: "Eating out", Amount: 450},
			},
			Total: 9075,
		},
	}
	checkMonths(t, got, want)
}

func TestByMonthListsZeroAmountCategories(t *testing.T) {
	tx := []export.Transaction{
		{Date: date(2026, 3, 1), Description: "Greenway Grocers", Amount: -1875, Category: "Groceries"},
		{Date: date(2026, 3, 2), Description: "City Buses", Amount: 0, Category: "Travel"},
		{Date: date(2026, 3, 3), Description: "Corner Cafe", Amount: -450, Category: "Eating out"},
		{Date: date(2026, 3, 4), Description: "Lamp & Co", Amount: 0, Category: "Home"},
	}

	got := report.ByMonth(tx)
	want := []report.MonthSpend{
		{
			Month: "2026-03",
			Categories: []report.CategorySpend{
				{Category: "Groceries", Amount: 1875},
				{Category: "Eating out", Amount: 450},
				{Category: "Home", Amount: 0},
				{Category: "Travel", Amount: 0},
			},
			Total: 2325,
		},
	}
	checkMonths(t, got, want)
}
