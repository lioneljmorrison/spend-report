package report

import (
	"math"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/lioneljmorrison/spend-report/category"
	"github.com/lioneljmorrison/spend-report/export"
)

func day(year int, month time.Month, d int) time.Time {
	return time.Date(year, month, d, 0, 0, 0, 0, time.UTC)
}

func checkMonths(t *testing.T, got, want []Month) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d months %+v, want %d months %+v", len(got), got, len(want), want)
	}
	for i := range want {
		if got[i].Month != want[i].Month || got[i].Total != want[i].Total || !slices.Equal(got[i].Categories, want[i].Categories) {
			t.Errorf("month %d: got %+v, want %+v", i, got[i], want[i])
		}
	}
}

func byMonth(t *testing.T, spends []Spend) []Month {
	t.Helper()
	months, err := ByMonth(spends)
	if err != nil {
		t.Fatal(err)
	}
	return months
}

func TestByMonthSumsSpendingPerCategory(t *testing.T) {
	spends := []Spend{
		{Date: day(2026, time.January, 3), Category: "Groceries", Amount: -5420},
		{Date: day(2026, time.January, 9), Category: "Groceries", Amount: -3105},
		{Date: day(2026, time.January, 12), Category: "Travel", Amount: -2000},
	}
	checkMonths(t, byMonth(t, spends), []Month{
		{
			Month:      "2026-01",
			Categories: []Entry{{Category: "Groceries", Amount: 8525}, {Category: "Travel", Amount: 2000}},
			Total:      10525,
		},
	})
}

func TestByMonthOrdersMonthsOldestFirst(t *testing.T) {
	spends := []Spend{
		{Date: day(2027, time.January, 2), Category: "Groceries", Amount: -100},
		{Date: day(2026, time.November, 20), Category: "Groceries", Amount: -200},
		{Date: day(2026, time.December, 30), Category: "Groceries", Amount: -300},
		{Date: day(2026, time.November, 5), Category: "Travel", Amount: -400},
	}
	checkMonths(t, byMonth(t, spends), []Month{
		{
			Month:      "2026-11",
			Categories: []Entry{{Category: "Travel", Amount: 400}, {Category: "Groceries", Amount: 200}},
			Total:      600,
		},
		{
			Month:      "2026-12",
			Categories: []Entry{{Category: "Groceries", Amount: 300}},
			Total:      300,
		},
		{
			Month:      "2027-01",
			Categories: []Entry{{Category: "Groceries", Amount: 100}},
			Total:      100,
		},
	})
}

func TestByMonthLeavesOutMonthsWithoutTransactions(t *testing.T) {
	spends := []Spend{
		{Date: day(2026, time.January, 4), Category: "Travel", Amount: -100},
		{Date: day(2026, time.March, 4), Category: "Travel", Amount: -200},
	}
	checkMonths(t, byMonth(t, spends), []Month{
		{Month: "2026-01", Categories: []Entry{{Category: "Travel", Amount: 100}}, Total: 100},
		{Month: "2026-03", Categories: []Entry{{Category: "Travel", Amount: 200}}, Total: 200},
	})
	checkMonths(t, byMonth(t, nil), nil)
}

func TestByMonthOrdersCategoriesByAmount(t *testing.T) {
	cases := []struct {
		name   string
		spends []Spend
		want   []Entry
		total  int64
	}{
		{
			"largest first",
			[]Spend{
				{Date: day(2026, time.January, 5), Category: "Eating out", Amount: -450},
				{Date: day(2026, time.January, 12), Category: "Travel", Amount: -2000},
				{Date: day(2026, time.January, 25), Category: "Other", Amount: -1550},
				{Date: day(2026, time.January, 3), Category: "Groceries", Amount: -8525},
			},
			[]Entry{{Category: "Groceries", Amount: 8525}, {Category: "Travel", Amount: 2000}, {Category: "Other", Amount: 1550}, {Category: "Eating out", Amount: 450}},
			12525,
		},
		{
			"amounts compare as numbers",
			[]Spend{
				{Date: day(2026, time.January, 2), Category: "Home", Amount: -999},
				{Date: day(2026, time.January, 3), Category: "Groceries", Amount: -1000},
			},
			[]Entry{{Category: "Groceries", Amount: 1000}, {Category: "Home", Amount: 999}},
			1999,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			checkMonths(t, byMonth(t, c.spends), []Month{{Month: "2026-01", Categories: c.want, Total: c.total}})
		})
	}
}

func TestByMonthBreaksTiesByCategoryName(t *testing.T) {
	spends := []Spend{
		{Date: day(2026, time.February, 2), Category: "Home", Amount: -1875},
		{Date: day(2026, time.February, 2), Category: "Eating out", Amount: -1875},
		{Date: day(2026, time.February, 2), Category: "Groceries", Amount: -1875},
	}
	checkMonths(t, byMonth(t, spends), []Month{
		{
			Month:      "2026-02",
			Categories: []Entry{{Category: "Eating out", Amount: 1875}, {Category: "Groceries", Amount: 1875}, {Category: "Home", Amount: 1875}},
			Total:      5625,
		},
	})
}

func TestByMonthListsCategoryAtZero(t *testing.T) {
	spends := []Spend{
		{Date: day(2026, time.April, 1), Category: "Gifts", Amount: 0},
		{Date: day(2026, time.April, 2), Category: "Groceries", Amount: -500},
		{Date: day(2026, time.April, 3), Category: "Arts", Amount: 0},
	}
	checkMonths(t, byMonth(t, spends), []Month{
		{
			Month:      "2026-04",
			Categories: []Entry{{Category: "Groceries", Amount: 500}, {Category: "Arts", Amount: 0}, {Category: "Gifts", Amount: 0}},
			Total:      500,
		},
	})
}

func TestByMonthNegatesSignedSums(t *testing.T) {
	cases := []struct {
		name   string
		spends []Spend
		want   []Entry
		total  int64
	}{
		{
			"refund lowers spending",
			[]Spend{
				{Date: day(2026, time.May, 1), Category: "Groceries", Amount: -100},
				{Date: day(2026, time.May, 2), Category: "Groceries", Amount: 150},
			},
			[]Entry{{Category: "Groceries", Amount: -50}},
			-50,
		},
		{
			"refund makes a category negative and sorts it last",
			[]Spend{
				{Date: day(2026, time.May, 1), Category: "Groceries", Amount: -100},
				{Date: day(2026, time.May, 2), Category: "Travel", Amount: 150},
				{Date: day(2026, time.May, 3), Category: "Home", Amount: -50},
			},
			[]Entry{{Category: "Groceries", Amount: 100}, {Category: "Home", Amount: 50}, {Category: "Travel", Amount: -150}},
			0,
		},
		{
			"offsetting transactions reach zero and stay listed",
			[]Spend{
				{Date: day(2026, time.May, 1), Category: "Travel", Amount: -2000},
				{Date: day(2026, time.May, 2), Category: "Travel", Amount: 2000},
				{Date: day(2026, time.May, 3), Category: "Groceries", Amount: -300},
			},
			[]Entry{{Category: "Groceries", Amount: 300}, {Category: "Travel", Amount: 0}},
			300,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			checkMonths(t, byMonth(t, c.spends), []Month{{Month: "2026-05", Categories: c.want, Total: c.total}})
		})
	}
}

func TestByMonthRefusesAmountsThatOverflow(t *testing.T) {
	cases := []struct {
		name   string
		spends []Spend
	}{
		{
			"cents at MinInt64 cannot be negated",
			[]Spend{{Date: day(2026, time.June, 1), Category: "Travel", Amount: math.MinInt64}},
		},
		{
			"category sum reaches MinInt64",
			[]Spend{
				{Date: day(2026, time.June, 1), Category: "Travel", Amount: -math.MaxInt64},
				{Date: day(2026, time.June, 2), Category: "Travel", Amount: -1},
			},
		},
		{
			"category sum passes MinInt64",
			[]Spend{
				{Date: day(2026, time.June, 1), Category: "Travel", Amount: -math.MaxInt64},
				{Date: day(2026, time.June, 2), Category: "Travel", Amount: -2},
			},
		},
		{
			"category sum passes MaxInt64",
			[]Spend{
				{Date: day(2026, time.June, 1), Category: "Travel", Amount: math.MaxInt64},
				{Date: day(2026, time.June, 2), Category: "Travel", Amount: math.MaxInt64},
			},
		},
		{
			"month total passes MaxInt64",
			[]Spend{
				{Date: day(2026, time.June, 1), Category: "Groceries", Amount: -math.MaxInt64},
				{Date: day(2026, time.June, 2), Category: "Travel", Amount: -1},
			},
		},
		{
			"month total passes MinInt64",
			[]Spend{
				{Date: day(2026, time.June, 1), Category: "Groceries", Amount: math.MaxInt64},
				{Date: day(2026, time.June, 2), Category: "Travel", Amount: 1},
				{Date: day(2026, time.June, 3), Category: "Home", Amount: 1},
			},
		},
		{
			"one category overflows while the month total fits",
			[]Spend{
				{Date: day(2026, time.June, 1), Category: "Travel", Amount: -math.MaxInt64},
				{Date: day(2026, time.June, 2), Category: "Travel", Amount: -1},
				{Date: day(2026, time.June, 3), Category: "Home", Amount: 1},
			},
		},
		{
			"overflow in a later month",
			[]Spend{
				{Date: day(2026, time.January, 4), Category: "Travel", Amount: -100},
				{Date: day(2026, time.February, 1), Category: "Groceries", Amount: -math.MaxInt64},
				{Date: day(2026, time.February, 2), Category: "Travel", Amount: -1},
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if months, err := ByMonth(c.spends); err == nil {
				t.Errorf("got %+v with no error, want an error", months)
			}
		})
	}
}

func TestByMonthKeepsExactSumsAtTheLimits(t *testing.T) {
	cases := []struct {
		name   string
		spends []Spend
		want   []Entry
		total  int64
	}{
		{
			"largest amount negates exactly",
			[]Spend{{Date: day(2026, time.June, 1), Category: "Travel", Amount: -math.MaxInt64}},
			[]Entry{{Category: "Travel", Amount: math.MaxInt64}},
			math.MaxInt64,
		},
		{
			"category sum passes MaxInt64 and comes back",
			[]Spend{
				{Date: day(2026, time.June, 1), Category: "Travel", Amount: math.MaxInt64},
				{Date: day(2026, time.June, 2), Category: "Travel", Amount: 1},
				{Date: day(2026, time.June, 3), Category: "Travel", Amount: -2},
			},
			[]Entry{{Category: "Travel", Amount: -(math.MaxInt64 - 1)}},
			-(math.MaxInt64 - 1),
		},
		{
			"category amount of MinInt64 is exact",
			[]Spend{
				{Date: day(2026, time.June, 1), Category: "Travel", Amount: math.MaxInt64},
				{Date: day(2026, time.June, 2), Category: "Travel", Amount: 1},
			},
			[]Entry{{Category: "Travel", Amount: math.MinInt64}},
			math.MinInt64,
		},
		{
			"month total passes MaxInt64 and comes back",
			[]Spend{
				{Date: day(2026, time.June, 1), Category: "Groceries", Amount: -math.MaxInt64},
				{Date: day(2026, time.June, 2), Category: "Travel", Amount: -math.MaxInt64},
				{Date: day(2026, time.June, 3), Category: "Home", Amount: math.MaxInt64},
			},
			[]Entry{{Category: "Groceries", Amount: math.MaxInt64}, {Category: "Travel", Amount: math.MaxInt64}, {Category: "Home", Amount: -math.MaxInt64}},
			math.MaxInt64,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			checkMonths(t, byMonth(t, c.spends), []Month{{Month: "2026-06", Categories: c.want, Total: c.total}})
		})
	}
}

func TestByMonthLeavesOutIncome(t *testing.T) {
	cases := []struct {
		name   string
		spends []Spend
		want   []Month
	}{
		{
			"salary is not listed or counted",
			[]Spend{
				{Date: day(2026, time.January, 28), Category: "Income", Amount: 210000},
				{Date: day(2026, time.January, 3), Category: "Groceries", Amount: -5420},
				{Date: day(2026, time.January, 12), Category: "Travel", Amount: -2000},
			},
			[]Month{{Month: "2026-01", Categories: []Entry{{Category: "Groceries", Amount: 5420}, {Category: "Travel", Amount: 2000}}, Total: 7420}},
		},
		{
			"refund still lowers its category beside income",
			[]Spend{
				{Date: day(2026, time.January, 28), Category: "Income", Amount: 210000},
				{Date: day(2026, time.January, 3), Category: "Groceries", Amount: -5420},
				{Date: day(2026, time.January, 20), Category: "Groceries", Amount: 420},
				{Date: day(2026, time.January, 12), Category: "Travel", Amount: -2000},
			},
			[]Month{{Month: "2026-01", Categories: []Entry{{Category: "Groceries", Amount: 5000}, {Category: "Travel", Amount: 2000}}, Total: 7000}},
		},
		{
			"income of any amount is left out",
			[]Spend{
				{Date: day(2026, time.February, 1), Category: "Income", Amount: -1000},
				{Date: day(2026, time.February, 2), Category: "Income", Amount: 0},
				{Date: day(2026, time.February, 3), Category: "Groceries", Amount: -500},
			},
			[]Month{{Month: "2026-02", Categories: []Entry{{Category: "Groceries", Amount: 500}}, Total: 500}},
		},
		{
			"zero income does not list a category",
			[]Spend{
				{Date: day(2026, time.April, 1), Category: "Income", Amount: 0},
				{Date: day(2026, time.April, 2), Category: "Groceries", Amount: -300},
			},
			[]Month{{Month: "2026-04", Categories: []Entry{{Category: "Groceries", Amount: 300}}, Total: 300}},
		},
		{
			"month with only income is left out",
			[]Spend{
				{Date: day(2026, time.January, 4), Category: "Travel", Amount: -100},
				{Date: day(2026, time.March, 1), Category: "Income", Amount: 300000},
				{Date: day(2026, time.March, 2), Category: "Income", Amount: 5},
			},
			[]Month{{Month: "2026-01", Categories: []Entry{{Category: "Travel", Amount: 100}}, Total: 100}},
		},
		{
			"huge income cannot overflow the month",
			[]Spend{
				{Date: day(2026, time.May, 1), Category: "Income", Amount: math.MaxInt64},
				{Date: day(2026, time.May, 2), Category: "Income", Amount: math.MaxInt64},
				{Date: day(2026, time.May, 3), Category: "Groceries", Amount: -1},
			},
			[]Month{{Month: "2026-05", Categories: []Entry{{Category: "Groceries", Amount: 1}}, Total: 1}},
		},
		{
			"lowercase income is ordinary spending",
			[]Spend{
				{Date: day(2026, time.July, 1), Category: "income", Amount: -1000},
				{Date: day(2026, time.July, 2), Category: "Groceries", Amount: -500},
			},
			[]Month{{Month: "2026-07", Categories: []Entry{{Category: "income", Amount: 1000}, {Category: "Groceries", Amount: 500}}, Total: 1500}},
		},
		{
			"uppercase INCOME is a refund category",
			[]Spend{
				{Date: day(2026, time.July, 3), Category: "INCOME", Amount: 700},
				{Date: day(2026, time.July, 4), Category: "Travel", Amount: -200},
			},
			[]Month{{Month: "2026-07", Categories: []Entry{{Category: "Travel", Amount: 200}, {Category: "INCOME", Amount: -700}}, Total: -500}},
		},
		{
			"lowercase income alone keeps its month",
			[]Spend{{Date: day(2026, time.August, 1), Category: "income", Amount: -300}},
			[]Month{{Month: "2026-08", Categories: []Entry{{Category: "income", Amount: 300}}, Total: 300}},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			checkMonths(t, byMonth(t, c.spends), c.want)
		})
	}
}

func TestByMonthOneMonthSampleLeavesOutIncome(t *testing.T) {
	rulesFile, err := os.Open("../samples/one-month/categories.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer rulesFile.Close()
	rules, err := category.ReadRules(rulesFile)
	if err != nil {
		t.Fatal(err)
	}

	exportFile, err := os.Open("../samples/one-month/export.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer exportFile.Close()
	transactions, _, err := export.Read(exportFile)
	if err != nil {
		t.Fatal(err)
	}

	var spends []Spend
	for _, tx := range transactions {
		spends = append(spends, Spend{Date: tx.Date, Category: category.Find(rules, tx.Description), Amount: tx.Amount})
	}
	checkMonths(t, byMonth(t, spends), []Month{
		{
			Month:      "2026-01",
			Categories: []Entry{{Category: "Groceries", Amount: 8525}, {Category: "Travel", Amount: 2000}, {Category: "Other", Amount: 1550}, {Category: "Eating out", Amount: 450}},
			Total:      12525,
		},
	})
}

func TestByMonthBadRowsSample(t *testing.T) {
	rulesFile, err := os.Open("../samples/bad-rows/categories.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer rulesFile.Close()
	rules, err := category.ReadRules(rulesFile)
	if err != nil {
		t.Fatal(err)
	}

	exportFile, err := os.Open("../samples/bad-rows/export.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer exportFile.Close()
	transactions, _, err := export.Read(exportFile)
	if err != nil {
		t.Fatal(err)
	}

	var spends []Spend
	for _, tx := range transactions {
		spends = append(spends, Spend{Date: tx.Date, Category: category.Find(rules, tx.Description), Amount: tx.Amount})
	}
	checkMonths(t, byMonth(t, spends), []Month{
		{
			Month:      "2026-04",
			Categories: []Entry{{Category: "Groceries", Amount: 1200}, {Category: "Eating out", Amount: 325}},
			Total:      1525,
		},
	})
}
