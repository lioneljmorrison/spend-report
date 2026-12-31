package spending_test

import (
	"math/big"
	"slices"
	"testing"
	"time"

	"github.com/lioneljmorrison/spend-report/internal/spending"
)

type row struct {
	date     string
	category string
	cents    string
}

func transactions(t *testing.T, rows []row) []spending.Transaction {
	t.Helper()
	var txs []spending.Transaction
	for _, r := range rows {
		date, err := time.Parse(time.DateOnly, r.date)
		if err != nil {
			t.Fatal(err)
		}
		cents, ok := new(big.Int).SetString(r.cents, 10)
		if !ok {
			t.Fatalf("bad cents %q in test", r.cents)
		}
		txs = append(txs, spending.Transaction{Date: date, Category: r.category, AmountCents: cents})
	}
	return txs
}

// assertMonths compares months with want, which has a line for each month, then
// one for each of its categories, then one for its total, all in order.
func assertMonths(t *testing.T, months []spending.Month, want []string) {
	t.Helper()
	var got []string
	for _, m := range months {
		got = append(got, m.Month)
		for _, c := range m.Categories {
			got = append(got, c.Category+": "+c.AmountCents.String())
		}
		got = append(got, "= "+m.TotalCents.String())
	}
	if !slices.Equal(got, want) {
		t.Errorf("ByMonth returned\n%q, want\n%q", got, want)
	}
}

type byMonthTest struct {
	name string
	rows []row
	want []string
}

func runByMonth(t *testing.T, tests []byMonthTest) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertMonths(t, spending.ByMonth(transactions(t, tt.rows)), tt.want)
		})
	}
}

func TestByMonthAddsUpCategoriesAndTotal(t *testing.T) {
	runByMonth(t, []byMonthTest{
		{
			"one transaction",
			[]row{{"2026-05-04", "Travel", "-325"}},
			[]string{"2026-05", "Travel: 325", "= 325"},
		},
		{
			"one category with several transactions",
			[]row{
				{"2026-05-04", "Travel", "-325"},
				{"2026-05-04", "Travel", "-325"},
				{"2026-05-19", "Travel", "-50"},
			},
			[]string{"2026-05", "Travel: 700", "= 700"},
		},
		{
			"categories mixed together",
			[]row{
				{"2026-05-20", "Groceries", "-5420"},
				{"2026-05-02", "Travel", "-2000"},
				{"2026-05-11", "Groceries", "-3105"},
				{"2026-05-07", "Other", "-1550"},
				{"2026-05-30", "Travel", "-1"},
			},
			[]string{"2026-05", "Groceries: 8525", "Travel: 2001", "Other: 1550", "= 12076"},
		},
	})
}

func TestByMonthKeepsMonthsApart(t *testing.T) {
	runByMonth(t, []byMonthTest{
		{
			"last and first day",
			[]row{
				{"2028-02-01", "Travel", "-100"},
				{"2028-02-29", "Travel", "-20"},
				{"2028-03-01", "Travel", "-3"},
			},
			[]string{"2028-02", "Travel: 120", "= 120", "2028-03", "Travel: 3", "= 3"},
		},
		{
			"same month of two years",
			[]row{
				{"2026-01-15", "Home", "-100"},
				{"2027-01-15", "Home", "-20"},
				{"2026-01-16", "Home", "-3"},
			},
			[]string{"2026-01", "Home: 103", "= 103", "2027-01", "Home: 20", "= 20"},
		},
		{
			"category in only one of the months",
			[]row{
				{"2026-06-15", "Home", "-100"},
				{"2026-07-15", "Travel", "-20"},
			},
			[]string{"2026-06", "Home: 100", "= 100", "2026-07", "Travel: 20", "= 20"},
		},
	})
}

func TestByMonthOrdersMonthsOldestFirst(t *testing.T) {
	runByMonth(t, []byMonthTest{
		{
			"newest first in the input",
			[]row{
				{"2026-03-01", "Home", "-3"},
				{"2026-02-01", "Home", "-2"},
				{"2026-01-01", "Home", "-1"},
			},
			[]string{"2026-01", "Home: 1", "= 1", "2026-02", "Home: 2", "= 2", "2026-03", "Home: 3", "= 3"},
		},
		{
			"across years",
			[]row{
				{"2026-02-01", "Home", "-4"},
				{"2025-12-31", "Home", "-2"},
				{"2026-01-01", "Home", "-3"},
				{"2025-03-01", "Home", "-1"},
			},
			[]string{
				"2025-03", "Home: 1", "= 1",
				"2025-12", "Home: 2", "= 2",
				"2026-01", "Home: 3", "= 3",
				"2026-02", "Home: 4", "= 4",
			},
		},
	})
}

func TestByMonthLeavesOutMonthsWithNoSpending(t *testing.T) {
	runByMonth(t, []byMonthTest{
		{"no transactions", nil, nil},
		{
			"gap between months",
			[]row{
				{"2026-01-31", "Home", "-1"},
				{"2026-04-01", "Home", "-4"},
			},
			[]string{"2026-01", "Home: 1", "= 1", "2026-04", "Home: 4", "= 4"},
		},
		{
			"month with only zero amounts",
			[]row{
				{"2026-01-31", "Home", "-1"},
				{"2026-02-10", "Home", "0"},
				{"2026-02-11", "Travel", "0"},
				{"2026-03-01", "Home", "-3"},
			},
			[]string{"2026-01", "Home: 1", "= 1", "2026-03", "Home: 3", "= 3"},
		},
		{
			"nothing but a zero amount",
			[]row{{"2026-02-10", "Home", "0"}},
			nil,
		},
	})
}

func TestByMonthOrdersCategoriesLargestFirst(t *testing.T) {
	runByMonth(t, []byMonthTest{
		{
			"amounts with different numbers of digits",
			[]row{
				{"2026-05-01", "Books", "-999"},
				{"2026-05-02", "Travel", "-10000"},
				{"2026-05-03", "Home", "-2000"},
			},
			[]string{"2026-05", "Travel: 10000", "Home: 2000", "Books: 999", "= 12999"},
		},
		{
			"sum over largest single transaction",
			[]row{
				{"2026-05-01", "Books", "-500"},
				{"2026-05-02", "Travel", "-300"},
				{"2026-05-03", "Travel", "-201"},
			},
			[]string{"2026-05", "Travel: 501", "Books: 500", "= 1001"},
		},
		{
			"each month has its own order",
			[]row{
				{"2026-05-01", "Books", "-10"},
				{"2026-05-02", "Travel", "-20"},
				{"2026-06-01", "Books", "-200"},
				{"2026-06-02", "Travel", "-100"},
			},
			[]string{
				"2026-05", "Travel: 20", "Books: 10", "= 30",
				"2026-06", "Books: 200", "Travel: 100", "= 300",
			},
		},
	})
}

func TestByMonthOrdersEqualAmountsByName(t *testing.T) {
	runByMonth(t, []byMonthTest{
		{
			"many equal amounts",
			[]row{
				{"2026-05-01", "Travel", "-1875"},
				{"2026-05-02", "Home", "-1875"},
				{"2026-05-03", "Books", "-1875"},
				{"2026-05-04", "Other", "-1875"},
				{"2026-05-05", "Groceries", "-1875"},
				{"2026-05-06", "Eating out", "-1875"},
			},
			[]string{
				"2026-05",
				"Books: 1875", "Eating out: 1875", "Groceries: 1875",
				"Home: 1875", "Other: 1875", "Travel: 1875",
				"= 11250",
			},
		},
		{
			"equal only when added up, between other amounts",
			[]row{
				{"2026-05-01", "Books", "-1"},
				{"2026-05-02", "Home", "-300"},
				{"2026-05-03", "Groceries", "-100"},
				{"2026-05-04", "Travel", "-900"},
				{"2026-05-05", "Groceries", "-200"},
			},
			[]string{"2026-05", "Travel: 900", "Groceries: 300", "Home: 300", "Books: 1", "= 1501"},
		},
	})
}

func TestByMonthListsCategoriesAtZero(t *testing.T) {
	runByMonth(t, []byMonthTest{
		{
			"one category at zero",
			[]row{
				{"2026-05-01", "Books", "0"},
				{"2026-05-02", "Travel", "-250"},
			},
			[]string{"2026-05", "Travel: 250", "Books: 0", "= 250"},
		},
		{
			"two categories at zero go by name",
			[]row{
				{"2026-05-01", "Home", "0"},
				{"2026-05-02", "Travel", "-250"},
				{"2026-05-03", "Books", "0"},
				{"2026-05-04", "Home", "0"},
			},
			[]string{"2026-05", "Travel: 250", "Books: 0", "Home: 0", "= 250"},
		},
	})
}

func TestByMonthAmountsAreExact(t *testing.T) {
	runByMonth(t, []byMonthTest{
		{
			"more digits than a float64 holds",
			[]row{
				{"2026-05-01", "Home", "-9007199254740992"},
				{"2026-05-02", "Home", "-1"},
			},
			[]string{"2026-05", "Home: 9007199254740993", "= 9007199254740993"},
		},
		{
			"sum larger than an int64",
			[]row{
				{"2026-05-01", "Home", "-9223372036854775807"},
				{"2026-05-02", "Home", "-1"},
			},
			[]string{"2026-05", "Home: 9223372036854775808", "= 9223372036854775808"},
		},
		{
			"large amounts a cent apart",
			[]row{
				{"2026-05-01", "Home", "-9223372036854775808"},
				{"2026-05-02", "Travel", "-9223372036854775809"},
			},
			[]string{
				"2026-05",
				"Travel: 9223372036854775809", "Home: 9223372036854775808",
				"= 18446744073709551617",
			},
		},
	})
}
