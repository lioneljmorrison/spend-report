package spending_test

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/lioneljmorrison/spend-report/category"
	"github.com/lioneljmorrison/spend-report/export"
	"github.com/lioneljmorrison/spend-report/spending"
)

// entry is a transaction in the category. Its cents are signed as in an export:
// negative is money spent.
func entry(year int, month time.Month, day int, category string, cents int64) spending.Entry {
	return spending.Entry{
		Transaction: export.Transaction{
			Date:        time.Date(year, month, day, 0, 0, 0, 0, time.UTC),
			Description: "Corner Cafe",
			Amount:      cents,
		},
		Category: category,
	}
}

// checkMonths compares each month, written as
// "2026-01: Groceries 8525, Travel 2000; total 10525", with want.
func checkMonths(t *testing.T, months []spending.Month, want []string) {
	t.Helper()
	var got []string
	for _, m := range months {
		line := fmt.Sprintf("%04d-%02d:", m.Year, int(m.Month))
		for i, c := range m.Categories {
			if i > 0 {
				line += ","
			}
			line += fmt.Sprintf(" %s %v", c.Category, c.Amount)
		}
		got = append(got, line+fmt.Sprintf("; total %v", m.Total))
	}
	if !slices.Equal(got, want) {
		t.Errorf("months:\n got %q\nwant %q", got, want)
	}
}

// TestByMonthSamples adds up the rows of the samples that are money spent.
func TestByMonthSamples(t *testing.T) {
	tests := []struct {
		sample string
		want   []string
	}{
		{"one-month", []string{
			"2026-01: Groceries 8525, Travel 2000, Other 1550, Eating out 450; total 12525",
		}},
		{"refunds", []string{
			"2026-01: Groceries 1875, Home 1875; total 3750",
			"2026-02: Home 6000, Groceries 4210; total 10210",
			"2026-03: Groceries 999, Home -6000; total -5001",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.sample, func(t *testing.T) {
			dir := filepath.Join("..", "samples", tt.sample)
			rulesFile, err := os.Open(filepath.Join(dir, "categories.csv"))
			if err != nil {
				t.Fatal(err)
			}
			defer rulesFile.Close()
			rules, err := category.Read(rulesFile)
			if err != nil {
				t.Fatalf("category.Read: %v", err)
			}

			exportFile, err := os.Open(filepath.Join(dir, "export.csv"))
			if err != nil {
				t.Fatal(err)
			}
			defer exportFile.Close()
			transactions, _, err := export.Read(exportFile)
			if err != nil {
				t.Fatalf("export.Read: %v", err)
			}

			var entries []spending.Entry
			for _, tr := range transactions {
				entries = append(entries, spending.Entry{Transaction: tr, Category: rules.Category(tr)})
			}
			checkMonths(t, spending.ByMonth(entries), tt.want)
		})
	}
}

func TestByMonthRefundsLowerCategory(t *testing.T) {
	tests := []struct {
		name    string
		entries []spending.Entry
		want    []string
	}{
		{"refund in the same month", []spending.Entry{
			entry(2026, time.May, 2, "Travel", -500),
			entry(2026, time.May, 9, "Travel", 200),
		}, []string{"2026-05: Travel 300; total 300"}},
		{"refund takes a category to zero", []spending.Entry{
			entry(2026, time.May, 2, "Home", -500),
			entry(2026, time.May, 9, "Home", 500),
			entry(2026, time.May, 10, "Travel", -100),
		}, []string{"2026-05: Travel 100, Home 0; total 100"}},
		{"refund takes a category below zero", []spending.Entry{
			entry(2026, time.May, 2, "Home", -500),
			entry(2026, time.May, 9, "Home", 800),
		}, []string{"2026-05: Home -300; total -300"}},
		{"refund in a later month", []spending.Entry{
			entry(2026, time.May, 30, "Home", -500),
			entry(2026, time.June, 2, "Home", 200),
		}, []string{
			"2026-05: Home 500; total 500",
			"2026-06: Home -200; total -200",
		}},
		{"refund with no spending in its month", []spending.Entry{
			entry(2026, time.June, 2, "Home", 200),
		}, []string{"2026-06: Home -200; total -200"}},
		{"refund in another category than the spending", []spending.Entry{
			entry(2026, time.May, 2, "Travel", -100),
			entry(2026, time.May, 3, "Home", 40),
		}, []string{"2026-05: Travel 100, Home -40; total 60"}},
		{"refund cancels spending to a zero month", []spending.Entry{
			entry(2026, time.May, 1, "Travel", -500),
			entry(2026, time.May, 9, "Travel", 500),
		}, []string{"2026-05: Travel 0; total 0"}},
		{"zero category beside a refund alone", []spending.Entry{
			entry(2026, time.May, 1, "Eating out", 0),
			entry(2026, time.May, 2, "Home", 500),
		}, []string{"2026-05: Eating out 0, Home -500; total -500"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkMonths(t, spending.ByMonth(tt.entries), tt.want)
		})
	}
}

func TestByMonthLeavesIncomeOut(t *testing.T) {
	tests := []struct {
		name    string
		entries []spending.Entry
		want    []string
	}{
		{"salary is not in its month", []spending.Entry{
			entry(2026, time.May, 1, "Income", 210000),
			entry(2026, time.May, 2, "Travel", -500),
		}, []string{"2026-05: Travel 500; total 500"}},
		{"money out as Income is not spending", []spending.Entry{
			entry(2026, time.May, 1, "Income", -300),
			entry(2026, time.May, 2, "Travel", -500),
		}, []string{"2026-05: Travel 500; total 500"}},
		{"zero Income beside another category", []spending.Entry{
			entry(2026, time.May, 1, "Income", 0),
			entry(2026, time.May, 2, "Travel", -200),
		}, []string{"2026-05: Travel 200; total 200"}},
		{"Income alone leaves its month out", []spending.Entry{
			entry(2026, time.April, 28, "Income", 210000),
			entry(2026, time.May, 2, "Travel", -200),
		}, []string{"2026-05: Travel 200; total 200"}},
		{"income in lower case is not Income", []spending.Entry{
			entry(2026, time.May, 1, "Travel", -500),
			entry(2026, time.May, 2, "income", 200),
		}, []string{"2026-05: Travel 500, income -200; total 300"}},
		{"INCOME in upper case is not Income", []spending.Entry{
			entry(2026, time.May, 1, "Travel", -500),
			entry(2026, time.May, 2, "INCOME", -300),
		}, []string{"2026-05: Travel 500, INCOME 300; total 800"}},
		{"Income in the month of a refund", []spending.Entry{
			entry(2026, time.May, 1, "Home", -200),
			entry(2026, time.May, 2, "Home", 50),
			entry(2026, time.May, 3, "Income", 100000),
		}, []string{"2026-05: Home 150; total 150"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkMonths(t, spending.ByMonth(tt.entries), tt.want)
		})
	}
}

func TestByMonthAddsUp(t *testing.T) {
	tests := []struct {
		name    string
		entries []spending.Entry
		want    []string
	}{
		{"no entries", nil, nil},
		{"one entry", []spending.Entry{
			entry(2026, time.May, 2, "Travel", -320),
		}, []string{"2026-05: Travel 320; total 320"}},
		{"identical entries both count", []spending.Entry{
			entry(2026, time.May, 2, "Travel", -320),
			entry(2026, time.May, 2, "Travel", -320),
		}, []string{"2026-05: Travel 640; total 640"}},
		{"a category with others in between", []spending.Entry{
			entry(2026, time.May, 2, "Groceries", -1000),
			entry(2026, time.May, 3, "Travel", -250),
			entry(2026, time.May, 4, "Groceries", -5),
			entry(2026, time.May, 5, "Travel", -50),
			entry(2026, time.May, 6, "Groceries", -100),
		}, []string{"2026-05: Groceries 1105, Travel 300; total 1405"}},
		{"first and last day of a month", []spending.Entry{
			entry(2026, time.April, 30, "Travel", -1),
			entry(2026, time.May, 1, "Travel", -20),
			entry(2026, time.May, 31, "Travel", -300),
			entry(2026, time.June, 1, "Travel", -4000),
		}, []string{
			"2026-04: Travel 1; total 1",
			"2026-05: Travel 320; total 320",
			"2026-06: Travel 4000; total 4000",
		}},
		{"same month of different years", []spending.Entry{
			entry(2025, time.May, 2, "Travel", -100),
			entry(2026, time.May, 2, "Travel", -200),
		}, []string{
			"2025-05: Travel 100; total 100",
			"2026-05: Travel 200; total 200",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkMonths(t, spending.ByMonth(tt.entries), tt.want)
		})
	}
}

func TestByMonthRunsFromOldestToNewest(t *testing.T) {
	tests := []struct {
		name    string
		entries []spending.Entry
		want    []string
	}{
		{"newest first in the entries", []spending.Entry{
			entry(2026, time.March, 1, "Travel", -300),
			entry(2026, time.February, 1, "Travel", -200),
			entry(2026, time.January, 1, "Travel", -100),
		}, []string{
			"2026-01: Travel 100; total 100",
			"2026-02: Travel 200; total 200",
			"2026-03: Travel 300; total 300",
		}},
		{"months mixed in the entries", []spending.Entry{
			entry(2026, time.February, 1, "Travel", -200),
			entry(2026, time.January, 30, "Travel", -100),
			entry(2026, time.February, 9, "Travel", -20),
			entry(2026, time.January, 2, "Travel", -10),
		}, []string{
			"2026-01: Travel 110; total 110",
			"2026-02: Travel 220; total 220",
		}},
		{"across a new year", []spending.Entry{
			entry(2026, time.January, 1, "Travel", -100),
			entry(2025, time.December, 31, "Travel", -1200),
			entry(2026, time.December, 1, "Travel", -2400),
			entry(2025, time.February, 1, "Travel", -200),
		}, []string{
			"2025-02: Travel 200; total 200",
			"2025-12: Travel 1200; total 1200",
			"2026-01: Travel 100; total 100",
			"2026-12: Travel 2400; total 2400",
		}},
		{"months between without entries are left out", []spending.Entry{
			entry(2026, time.October, 1, "Travel", -1000),
			entry(2026, time.February, 1, "Travel", -200),
		}, []string{
			"2026-02: Travel 200; total 200",
			"2026-10: Travel 1000; total 1000",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkMonths(t, spending.ByMonth(tt.entries), tt.want)
		})
	}
}

func TestByMonthPutsLargestCategoryFirst(t *testing.T) {
	tests := []struct {
		name    string
		entries []spending.Entry
		want    []string
	}{
		{"smallest first in the entries", []spending.Entry{
			entry(2026, time.May, 1, "Eating out", -900),
			entry(2026, time.May, 2, "Groceries", -2000),
			entry(2026, time.May, 3, "Travel", -10000),
		}, []string{"2026-05: Travel 10000, Groceries 2000, Eating out 900; total 12900"}},
		{"by the sum, not the largest entry", []spending.Entry{
			entry(2026, time.May, 1, "Home", -500),
			entry(2026, time.May, 2, "Travel", -300),
			entry(2026, time.May, 3, "Travel", -300),
		}, []string{"2026-05: Travel 600, Home 500; total 1100"}},
		{"Other has no special place", []spending.Entry{
			entry(2026, time.May, 1, "Groceries", -100),
			entry(2026, time.May, 2, category.Other, -300),
			entry(2026, time.May, 3, "Travel", -100),
			entry(2026, time.May, 4, "Home", -400),
		}, []string{"2026-05: Home 400, Other 300, Groceries 100, Travel 100; total 900"}},
		{"each month has its own order", []spending.Entry{
			entry(2026, time.May, 1, "Groceries", -100),
			entry(2026, time.May, 2, "Travel", -200),
			entry(2026, time.June, 1, "Groceries", -400),
			entry(2026, time.June, 2, "Travel", -300),
		}, []string{
			"2026-05: Travel 200, Groceries 100; total 300",
			"2026-06: Groceries 400, Travel 300; total 700",
		}},
		{"equal amounts go by name", []spending.Entry{
			entry(2026, time.May, 1, "Travel", -500),
			entry(2026, time.May, 1, "Home", -500),
			entry(2026, time.May, 1, "Books", -500),
			entry(2026, time.May, 1, "Other", -500),
			entry(2026, time.May, 1, "Groceries", -500),
			entry(2026, time.May, 1, "Eating out", -500),
		}, []string{"2026-05: Books 500, Eating out 500, Groceries 500, Home 500, Other 500, Travel 500; total 3000"}},
		{"equal sums go by name below a larger one", []spending.Entry{
			entry(2026, time.May, 1, "Home", -300),
			entry(2026, time.May, 2, "Travel", -501),
			entry(2026, time.May, 3, "Groceries", -500),
			entry(2026, time.May, 4, "Home", -200),
		}, []string{"2026-05: Travel 501, Groceries 500, Home 500; total 1501"}},
		{"equal amounts with names in upper and lower case", []spending.Entry{
			entry(2026, time.May, 1, "zebra", -500),
			entry(2026, time.May, 2, "apple", -500),
			entry(2026, time.May, 3, "Zebra", -500),
			entry(2026, time.May, 4, "Apple", -500),
		}, []string{"2026-05: Apple 500, Zebra 500, apple 500, zebra 500; total 2000"}},
		{"equal amounts with a name outside ASCII", []spending.Entry{
			entry(2026, time.May, 1, "Épicerie", -500),
			entry(2026, time.May, 2, "Zebra", -500),
			entry(2026, time.May, 3, "Eating out", -500),
		}, []string{"2026-05: Eating out 500, Zebra 500, Épicerie 500; total 1500"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkMonths(t, spending.ByMonth(tt.entries), tt.want)
		})
	}
}

func TestByMonthZeroAmounts(t *testing.T) {
	tests := []struct {
		name    string
		entries []spending.Entry
		want    []string
	}{
		{"a category at zero is listed", []spending.Entry{
			entry(2026, time.May, 1, "Eating out", 0),
			entry(2026, time.May, 2, "Travel", -200),
		}, []string{"2026-05: Travel 200, Eating out 0; total 200"}},
		{"categories at zero go by name", []spending.Entry{
			entry(2026, time.May, 1, "Home", 0),
			entry(2026, time.May, 2, "Travel", -200),
			entry(2026, time.May, 3, "Groceries", 0),
		}, []string{"2026-05: Travel 200, Groceries 0, Home 0; total 200"}},
		{"a month with only zero amounts is left out", []spending.Entry{
			entry(2026, time.April, 1, "Home", 0),
			entry(2026, time.April, 2, "Travel", 0),
			entry(2026, time.May, 2, "Travel", -200),
		}, []string{"2026-05: Travel 200; total 200"}},
		{"no month is left", []spending.Entry{
			entry(2026, time.April, 1, "Home", 0),
		}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkMonths(t, spending.ByMonth(tt.entries), tt.want)
		})
	}
}

func TestByMonthKeepsAmountsExact(t *testing.T) {
	tests := []struct {
		name    string
		entries []spending.Entry
		want    []string
	}{
		// More cents than a float64 can count one by one.
		{"sum beyond a float64", []spending.Entry{
			entry(2026, time.May, 1, "Home", -9007199254740993),
			entry(2026, time.May, 2, "Home", -2),
		}, []string{"2026-05: Home 9007199254740995; total 9007199254740995"}},
		{"order beyond a float64", []spending.Entry{
			entry(2026, time.May, 1, "Groceries", -9007199254740992),
			entry(2026, time.May, 2, "Home", -9007199254740993),
		}, []string{"2026-05: Home 9007199254740993, Groceries 9007199254740992; total 18014398509481985"}},
		// The smallest int64 has no positive counterpart.
		{"largest amount an export can spend", []spending.Entry{
			entry(2026, time.May, 1, "Home", math.MinInt64),
		}, []string{"2026-05: Home 9223372036854775808; total 9223372036854775808"}},
		{"category beyond an int64 still comes first", []spending.Entry{
			entry(2026, time.May, 1, "Groceries", -100),
			entry(2026, time.May, 2, "Home", -math.MaxInt64),
			entry(2026, time.May, 3, "Home", -math.MaxInt64),
		}, []string{"2026-05: Home 18446744073709551614, Groceries 100; total 18446744073709551714"}},
		{"only the total is beyond an int64", []spending.Entry{
			entry(2026, time.May, 1, "Groceries", -1),
			entry(2026, time.May, 2, "Home", -math.MaxInt64),
		}, []string{"2026-05: Home 9223372036854775807, Groceries 1; total 9223372036854775808"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkMonths(t, spending.ByMonth(tt.entries), tt.want)
		})
	}
}
