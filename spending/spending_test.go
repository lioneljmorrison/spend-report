package spending_test

import (
	"math/big"
	"slices"
	"testing"
	"time"

	"github.com/lioneljmorrison/spend-report/bank"
	"github.com/lioneljmorrison/spend-report/category"
	"github.com/lioneljmorrison/spend-report/spending"
)

var rules = category.Rules{
	{Match: "greenway", Category: "Groceries"},
	{Match: "market", Category: "Groceries"},
	{Match: "cafe", Category: "Eating out"},
	{Match: "buses", Category: "Travel"},
}

// row is a transaction with its amount in cents, negative for money spent.
type row struct {
	date, description, cents string
}

func TestByMonthAddsUpCategoriesAndTotal(t *testing.T) {
	tests := []struct {
		name string
		rows []row
		want []string
	}{
		{
			"one transaction",
			[]row{{"2028-01-03", "Corner Cafe", "-450"}},
			[]string{"2028-01 Eating out 450", "2028-01 total 450"},
		},
		{
			"several transactions in several categories",
			[]row{
				{"2028-01-03", "Greenway Grocers", "-5420"},
				{"2028-01-05", "Corner Cafe", "-450"},
				{"2028-01-09", "GREENWAY GROCERS 114", "-3105"},
				{"2028-01-12", "City Buses", "-2000"},
				{"2028-01-13", "Corner Cafe", "-5"},
			},
			[]string{"2028-01 Groceries 8525", "2028-01 Travel 2000", "2028-01 Eating out 455", "2028-01 total 10980"},
		},
		{
			"two rules for one category",
			[]row{
				{"2028-01-03", "Greenway Grocers", "-100"},
				{"2028-01-04", "Town Market", "-25"},
			},
			[]string{"2028-01 Groceries 125", "2028-01 total 125"},
		},
		{
			"transactions no rule matches",
			[]row{
				{"2028-01-03", "Harbour Books", "-1550"},
				{"2028-01-04", "Corner Cafe", "-300"},
				{"2028-01-05", "Hill Cinema", "-900"},
			},
			[]string{"2028-01 Other 2450", "2028-01 Eating out 300", "2028-01 total 2750"},
		},
		{
			"the same transaction twice",
			[]row{
				{"2028-01-03", "City Buses", "-200"},
				{"2028-01-03", "City Buses", "-200"},
			},
			[]string{"2028-01 Travel 400", "2028-01 total 400"},
		},
		{
			"first and last days of months",
			[]row{
				{"2028-01-31", "Corner Cafe", "-1"},
				{"2028-02-01", "Corner Cafe", "-20"},
				{"2028-02-29", "Corner Cafe", "-300"},
				{"2028-03-01", "Corner Cafe", "-4000"},
			},
			[]string{
				"2028-01 Eating out 1", "2028-01 total 1",
				"2028-02 Eating out 320", "2028-02 total 320",
				"2028-03 Eating out 4000", "2028-03 total 4000",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkMonths(t, spending.ByMonth(transactions(t, tt.rows), rules), tt.want)
		})
	}
}

func TestByMonthOrdersMonthsFromOldest(t *testing.T) {
	tests := []struct {
		name string
		rows []row
		want []string
	}{
		{
			"newest first in the export",
			[]row{
				{"2028-10-01", "City Buses", "-10"},
				{"2028-09-01", "City Buses", "-9"},
				{"2028-02-01", "City Buses", "-2"},
			},
			[]string{
				"2028-02 Travel 2", "2028-02 total 2",
				"2028-09 Travel 9", "2028-09 total 9",
				"2028-10 Travel 10", "2028-10 total 10",
			},
		},
		{
			"months mixed in the export",
			[]row{
				{"2028-02-02", "City Buses", "-100"},
				{"2028-01-15", "City Buses", "-20"},
				{"2028-02-01", "City Buses", "-300"},
				{"2028-01-30", "City Buses", "-4"},
			},
			[]string{
				"2028-01 Travel 24", "2028-01 total 24",
				"2028-02 Travel 400", "2028-02 total 400",
			},
		},
		{
			"the same month in two years",
			[]row{
				{"2028-01-15", "City Buses", "-100"},
				{"2027-12-15", "City Buses", "-20"},
				{"2027-01-15", "City Buses", "-3"},
			},
			[]string{
				"2027-01 Travel 3", "2027-01 total 3",
				"2027-12 Travel 20", "2027-12 total 20",
				"2028-01 Travel 100", "2028-01 total 100",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkMonths(t, spending.ByMonth(transactions(t, tt.rows), rules), tt.want)
		})
	}
}

func TestByMonthOrdersCategoriesByAmountThenName(t *testing.T) {
	tests := []struct {
		name string
		rows []row
		want []string
	}{
		{
			"amounts with different numbers of digits",
			[]row{
				{"2028-01-03", "Corner Cafe", "-900"},
				{"2028-01-04", "City Buses", "-10000"},
				{"2028-01-05", "Greenway Grocers", "-2000"},
			},
			[]string{"2028-01 Travel 10000", "2028-01 Groceries 2000", "2028-01 Eating out 900", "2028-01 total 12900"},
		},
		{
			"largest sum is not the largest transaction",
			[]row{
				{"2028-01-03", "City Buses", "-500"},
				{"2028-01-04", "Corner Cafe", "-300"},
				{"2028-01-05", "Corner Cafe", "-300"},
			},
			[]string{"2028-01 Eating out 600", "2028-01 Travel 500", "2028-01 total 1100"},
		},
		{
			"all amounts equal",
			[]row{
				{"2028-01-03", "City Buses", "-500"},
				{"2028-01-04", "Harbour Books", "-500"},
				{"2028-01-05", "Greenway Grocers", "-500"},
				{"2028-01-06", "Corner Cafe", "-500"},
			},
			[]string{"2028-01 Eating out 500", "2028-01 Groceries 500", "2028-01 Other 500", "2028-01 Travel 500", "2028-01 total 2000"},
		},
		{
			"equal sums below a larger one",
			[]row{
				{"2028-01-03", "Greenway Grocers", "-250"},
				{"2028-01-04", "City Buses", "-501"},
				{"2028-01-05", "Greenway Grocers", "-250"},
				{"2028-01-06", "Corner Cafe", "-500"},
			},
			[]string{"2028-01 Travel 501", "2028-01 Eating out 500", "2028-01 Groceries 500", "2028-01 total 1501"},
		},
		{
			"each month has its own order",
			[]row{
				{"2028-01-03", "Corner Cafe", "-100"},
				{"2028-01-04", "City Buses", "-200"},
				{"2028-02-03", "Corner Cafe", "-900"},
				{"2028-02-04", "City Buses", "-300"},
			},
			[]string{
				"2028-01 Travel 200", "2028-01 Eating out 100", "2028-01 total 300",
				"2028-02 Eating out 900", "2028-02 Travel 300", "2028-02 total 1200",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkMonths(t, spending.ByMonth(transactions(t, tt.rows), rules), tt.want)
		})
	}
}

func TestByMonthListsCategoriesAtZero(t *testing.T) {
	tests := []struct {
		name string
		rows []row
		want []string
	}{
		{
			"one category at zero",
			[]row{
				{"2028-01-03", "Corner Cafe", "0"},
				{"2028-01-04", "City Buses", "-200"},
			},
			[]string{"2028-01 Travel 200", "2028-01 Eating out 0", "2028-01 total 200"},
		},
		{
			"two categories at zero",
			[]row{
				{"2028-01-03", "Greenway Grocers", "0"},
				{"2028-01-04", "Corner Cafe", "0"},
				{"2028-01-05", "City Buses", "-1"},
			},
			[]string{"2028-01 Travel 1", "2028-01 Eating out 0", "2028-01 Groceries 0", "2028-01 total 1"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkMonths(t, spending.ByMonth(transactions(t, tt.rows), rules), tt.want)
		})
	}
}

func TestByMonthLeavesOutMonthsWithoutSpending(t *testing.T) {
	tests := []struct {
		name string
		rows []row
		want []string
	}{
		{"no transactions", nil, nil},
		{
			"months between two others",
			[]row{
				{"2027-11-03", "City Buses", "-100"},
				{"2028-02-03", "City Buses", "-200"},
			},
			[]string{
				"2027-11 Travel 100", "2027-11 total 100",
				"2028-02 Travel 200", "2028-02 total 200",
			},
		},
		{
			"month with only zero amounts",
			[]row{
				{"2028-01-03", "City Buses", "-100"},
				{"2028-02-03", "City Buses", "0"},
				{"2028-02-04", "Corner Cafe", "0"},
				{"2028-03-03", "City Buses", "-300"},
			},
			[]string{
				"2028-01 Travel 100", "2028-01 total 100",
				"2028-03 Travel 300", "2028-03 total 300",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkMonths(t, spending.ByMonth(transactions(t, tt.rows), rules), tt.want)
		})
	}
}

func TestByMonthKeepsLargeAmountsExact(t *testing.T) {
	tests := []struct {
		name string
		rows []row
		want []string
	}{
		{
			"more digits than a float64 holds",
			[]row{
				{"2028-01-03", "City Buses", "-9007199254740992"},
				{"2028-01-04", "City Buses", "-1"},
			},
			[]string{"2028-01 Travel 9007199254740993", "2028-01 total 9007199254740993"},
		},
		{
			"category larger than an int64",
			[]row{
				{"2028-01-03", "City Buses", "-9223372036854775807"},
				{"2028-01-04", "City Buses", "-2"},
			},
			[]string{"2028-01 Travel 9223372036854775809", "2028-01 total 9223372036854775809"},
		},
		{
			"large amounts one cent apart",
			[]row{
				{"2028-01-03", "Corner Cafe", "-100000000000000000000"},
				{"2028-01-04", "City Buses", "-100000000000000000001"},
			},
			[]string{
				"2028-01 Travel 100000000000000000001",
				"2028-01 Eating out 100000000000000000000",
				"2028-01 total 200000000000000000001",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkMonths(t, spending.ByMonth(transactions(t, tt.rows), rules), tt.want)
		})
	}
}

func TestByMonthLeavesTransactionsUnchanged(t *testing.T) {
	rows := []row{
		{"2028-02-03", "Corner Cafe", "-100"},
		{"2028-01-04", "City Buses", "-200"},
		{"2028-02-05", "Corner Cafe", "-30"},
		{"2028-01-06", "Greenway Grocers", "-4000"},
	}
	txs := transactions(t, rows)
	spending.ByMonth(txs, rules)
	for i, tx := range txs {
		got := row{tx.Date.Format(time.DateOnly), tx.Description, tx.AmountCents.String()}
		if got != rows[i] {
			t.Errorf("transaction %d is now %q, want %q", i, got, rows[i])
		}
	}
}

func transactions(t *testing.T, rows []row) []bank.Transaction {
	t.Helper()
	var txs []bank.Transaction
	for _, r := range rows {
		date, err := time.Parse(time.DateOnly, r.date)
		if err != nil {
			t.Fatal(err)
		}
		cents, ok := new(big.Int).SetString(r.cents, 10)
		if !ok {
			t.Fatalf("bad cents %q", r.cents)
		}
		txs = append(txs, bank.Transaction{Date: date, Description: r.description, AmountCents: cents})
	}
	return txs
}

// checkMonths compares months, in order, with one line for each category and
// then one for the total of each month.
func checkMonths(t *testing.T, months []spending.Month, want []string) {
	t.Helper()
	var got []string
	for _, m := range months {
		for _, c := range m.Categories {
			got = append(got, m.Month+" "+c.Name+" "+c.AmountCents.String())
		}
		got = append(got, m.Month+" total "+m.TotalCents.String())
	}
	if !slices.Equal(got, want) {
		t.Errorf("months = %q, want %q", got, want)
	}
}
