package spending_test

import (
	"fmt"
	"math"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/lioneljmorrison/spend-report/spending"
)

// checkSum compares the categories and total of spending.Sum(months), written
// as "Groceries 8525, Travel 2000; total 10525", with want.
func checkSum(t *testing.T, months []spending.Month, want string) {
	t.Helper()
	sum := spending.Sum(months)
	var parts []string
	for _, c := range sum.Categories {
		parts = append(parts, fmt.Sprintf("%s %v", c.Category, c.Amount))
	}
	got := strings.Join(parts, ", ") + fmt.Sprintf("; total %v", sum.Total)
	if got != want {
		t.Errorf("sum:\n got %q\nwant %q", got, want)
	}
	if sum.Year != 0 || sum.Month != 0 {
		t.Errorf("sum has year %d and month %d, want 0 and 0", sum.Year, int(sum.Month))
	}
}

func TestSumAddsCategoriesOfAllMonths(t *testing.T) {
	tests := []struct {
		name    string
		entries []spending.Entry
		want    string
	}{
		{"one month", []spending.Entry{
			entry(2026, time.May, 2, "Travel", -320),
			entry(2026, time.May, 3, "Groceries", -1000),
		}, "Groceries 1000, Travel 320; total 1320"},
		{"category in several months is added once", []spending.Entry{
			entry(2026, time.January, 15, "Groceries", -1875),
			entry(2026, time.January, 15, "Home", -1875),
			entry(2026, time.February, 2, "Home", -6000),
			entry(2026, time.February, 20, "Groceries", -4210),
			entry(2026, time.March, 4, "Home", 6000),
			entry(2026, time.March, 6, "Groceries", -999),
		}, "Groceries 7084, Home 1875; total 8959"},
		{"category at zero across months is kept", []spending.Entry{
			entry(2026, time.May, 2, "Travel", -200),
			entry(2026, time.June, 2, "Travel", 200),
			entry(2026, time.June, 3, "Home", -300),
		}, "Home 300, Travel 0; total 300"},
		{"sum beyond an int64", []spending.Entry{
			entry(2026, time.May, 1, "Home", -math.MaxInt64),
			entry(2026, time.June, 1, "Home", -math.MaxInt64),
			entry(2026, time.June, 2, "Groceries", -1),
		}, "Home 18446744073709551614, Groceries 1; total 18446744073709551615"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkSum(t, spending.ByMonth(tt.entries), tt.want)
		})
	}
}

func TestSumOrdersCategoriesLikeAMonth(t *testing.T) {
	tests := []struct {
		name    string
		entries []spending.Entry
		want    string
	}{
		{"largest sum first, not largest entry", []spending.Entry{
			entry(2026, time.May, 2, "Travel", -600),
			entry(2026, time.June, 3, "Home", -400),
			entry(2026, time.July, 4, "Home", -300),
		}, "Home 700, Travel 600; total 1300"},
		{"equal sums go by name", []spending.Entry{
			entry(2026, time.May, 2, "Travel", -500),
			entry(2026, time.May, 3, "Books", -500),
			entry(2026, time.June, 3, "Home", -250),
			entry(2026, time.June, 4, "Home", -250),
		}, "Books 500, Home 500, Travel 500; total 1500"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkSum(t, spending.ByMonth(tt.entries), tt.want)
		})
	}
}

// TestSumLeavesMonthsAlone checks that adding up does not change the months.
func TestSumLeavesMonthsAlone(t *testing.T) {
	months := spending.ByMonth([]spending.Entry{
		entry(2026, time.May, 2, "Travel", -320),
		entry(2026, time.June, 2, "Travel", -80),
		entry(2026, time.June, 3, "Home", -500),
	})
	want := []string{
		"2026-05: Travel 320; total 320",
		"2026-06: Home 500, Travel 80; total 580",
	}
	checkMonths(t, months, want)
	checkSum(t, months, "Home 500, Travel 400; total 900")
	checkMonths(t, months, want)
	checkSum(t, months, "Home 500, Travel 400; total 900")
}

func TestSumOfNoMonthsIsZero(t *testing.T) {
	checkSum(t, nil, "; total 0")
	checkSum(t, []spending.Month{}, "; total 0")
}

// TestSumTotalIsSumOfCategories gives months whose own totals are not the sums
// of their categories.
func TestSumTotalIsSumOfCategories(t *testing.T) {
	may := spending.Month{
		Year:  2026,
		Month: time.May,
		Categories: []spending.CategoryAmount{
			{Category: "Home", Amount: big.NewInt(500)},
			{Category: "Travel", Amount: big.NewInt(320)},
		},
		Total: big.NewInt(9999),
	}
	june := spending.Month{
		Year:  2026,
		Month: time.June,
		Categories: []spending.CategoryAmount{
			{Category: "Travel", Amount: big.NewInt(80)},
		},
		Total: big.NewInt(0),
	}
	tests := []struct {
		name   string
		months []spending.Month
		want   string
	}{
		{"one month", []spending.Month{may}, "Home 500, Travel 320; total 820"},
		{"two months", []spending.Month{may, june}, "Home 500, Travel 400; total 900"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkSum(t, tt.months, tt.want)
		})
	}
}
