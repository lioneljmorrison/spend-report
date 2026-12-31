package spending_test

import (
	"slices"
	"testing"
	"time"

	"github.com/lioneljmorrison/spend-report/category"
	"github.com/lioneljmorrison/spend-report/spending"
)

var incomeRules = append(slices.Clone(rules),
	category.Rule{Match: "payroll", Category: "Income"},
	category.Rule{Match: "interest", Category: "Income"},
)

func TestByMonthLeavesOutIncome(t *testing.T) {
	tests := []struct {
		name string
		rows []row
		want []string
	}{
		{
			"salary beside spending",
			[]row{
				{"2028-01-03", "Corner Cafe", "-450"},
				{"2028-01-28", "Acme Payroll", "210000"},
			},
			[]string{"2028-01 Eating out 450", "2028-01 total 450"},
		},
		{
			"two rules for income",
			[]row{
				{"2028-01-02", "Savings Interest", "312"},
				{"2028-01-12", "City Buses", "-2000"},
				{"2028-01-28", "Acme Payroll", "210000"},
			},
			[]string{"2028-01 Travel 2000", "2028-01 total 2000"},
		},
		{
			"negative amount in the income category",
			[]row{
				{"2028-01-03", "Corner Cafe", "-450"},
				{"2028-01-28", "Acme Payroll", "210000"},
				{"2028-01-29", "Acme Payroll", "-5000"},
			},
			[]string{"2028-01 Eating out 450", "2028-01 total 450"},
		},
		{
			"zero amount in the income category",
			[]row{
				{"2028-01-03", "Corner Cafe", "-450"},
				{"2028-01-28", "Acme Payroll", "0"},
			},
			[]string{"2028-01 Eating out 450", "2028-01 total 450"},
		},
		{
			"salary in every month",
			[]row{
				{"2028-01-01", "Acme Payroll", "210000"},
				{"2028-01-03", "Corner Cafe", "-450"},
				{"2028-02-01", "Acme Payroll", "210000"},
				{"2028-02-03", "City Buses", "-2000"},
			},
			[]string{
				"2028-01 Eating out 450", "2028-01 total 450",
				"2028-02 Travel 2000", "2028-02 total 2000",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkMonths(t, spending.ByMonth(transactions(t, tt.rows), incomeRules), tt.want)
		})
	}
}

func TestByMonthLeavesOutMonthsWithOnlyIncome(t *testing.T) {
	tests := []struct {
		name string
		rows []row
		want []string
	}{
		{
			"nothing but a salary",
			[]row{{"2028-01-28", "Acme Payroll", "210000"}},
			nil,
		},
		{
			"nothing but a negative amount in the income category",
			[]row{{"2028-01-28", "Acme Payroll", "-5000"}},
			nil,
		},
		{
			"between two months with spending",
			[]row{
				{"2028-01-03", "City Buses", "-100"},
				{"2028-02-28", "Acme Payroll", "210000"},
				{"2028-03-03", "City Buses", "-300"},
			},
			[]string{
				"2028-01 Travel 100", "2028-01 total 100",
				"2028-03 Travel 300", "2028-03 total 300",
			},
		},
		{
			"salary and a zero amount",
			[]row{
				{"2028-01-03", "City Buses", "-100"},
				{"2028-02-03", "Corner Cafe", "0"},
				{"2028-02-28", "Acme Payroll", "210000"},
			},
			[]string{"2028-01 Travel 100", "2028-01 total 100"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkMonths(t, spending.ByMonth(transactions(t, tt.rows), incomeRules), tt.want)
		})
	}
}

// Each case has a salary too, so that refunds and income are told apart.
func TestByMonthLowersCategoriesByRefundsButNotIncome(t *testing.T) {
	tests := []struct {
		name string
		rows []row
		want []string
	}{
		{
			"part of the spending comes back",
			[]row{
				{"2028-01-03", "Greenway Grocers", "-5420"},
				{"2028-01-09", "Greenway Grocers", "1420"},
				{"2028-01-28", "Acme Payroll", "210000"},
			},
			[]string{"2028-01 Groceries 4000", "2028-01 total 4000"},
		},
		{
			"a category at zero",
			[]row{
				{"2028-01-03", "Town Market", "-2500"},
				{"2028-01-04", "Corner Cafe", "-450"},
				{"2028-01-09", "Town Market", "2500"},
				{"2028-01-28", "Acme Payroll", "210000"},
			},
			[]string{"2028-01 Eating out 450", "2028-01 Groceries 0", "2028-01 total 450"},
		},
		{
			"a whole month at zero",
			[]row{
				{"2028-01-03", "Town Market", "-2500"},
				{"2028-01-09", "Town Market", "2500"},
				{"2028-01-28", "Acme Payroll", "210000"},
			},
			[]string{"2028-01 Groceries 0", "2028-01 total 0"},
		},
		{
			"in the month it arrives",
			[]row{
				{"2028-01-31", "Town Market", "-2500"},
				{"2028-02-01", "Town Market", "2500"},
				{"2028-02-04", "Corner Cafe", "-450"},
				{"2028-02-28", "Acme Payroll", "210000"},
			},
			[]string{
				"2028-01 Groceries 2500", "2028-01 total 2500",
				"2028-02 Eating out 450", "2028-02 Groceries -2500", "2028-02 total -2050",
			},
		},
		{
			"a month with a refund and no spending",
			[]row{
				{"2028-02-04", "Corner Cafe", "450"},
				{"2028-02-28", "Acme Payroll", "210000"},
			},
			[]string{"2028-02 Eating out -450", "2028-02 total -450"},
		},
		{
			"money coming in that no rule matches",
			[]row{
				{"2028-01-03", "Corner Cafe", "-300"},
				{"2028-01-09", "Harbour Books", "1550"},
				{"2028-01-28", "Acme Payroll", "210000"},
			},
			[]string{"2028-01 Eating out 300", "2028-01 Other -1550", "2028-01 total -1250"},
		},
		{
			"order below zero",
			[]row{
				{"2028-01-03", "City Buses", "300"},
				{"2028-01-04", "Greenway Grocers", "100"},
				{"2028-01-05", "Corner Cafe", "100"},
				{"2028-01-28", "Acme Payroll", "210000"},
			},
			[]string{"2028-01 Eating out -100", "2028-01 Groceries -100", "2028-01 Travel -300", "2028-01 total -500"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkMonths(t, spending.ByMonth(transactions(t, tt.rows), incomeRules), tt.want)
		})
	}
}

func TestByMonthLeavesOutIncomeWithoutChangingTransactions(t *testing.T) {
	rows := []row{
		{"2028-01-01", "Acme Payroll", "210000"},
		{"2028-01-03", "Corner Cafe", "-450"},
		{"2028-01-04", "Savings Interest", "312"},
		{"2028-01-05", "Corner Cafe", "50"},
	}
	txs := transactions(t, rows)
	checkMonths(t, spending.ByMonth(txs, incomeRules), []string{"2028-01 Eating out 400", "2028-01 total 400"})
	for i, tx := range txs {
		if tx.AmountCents == nil {
			t.Errorf("transaction %d has lost its amount", i)
			continue
		}
		got := row{tx.Date.Format(time.DateOnly), tx.Description, tx.AmountCents.String()}
		if got != rows[i] {
			t.Errorf("transaction %d is now %q, want %q", i, got, rows[i])
		}
	}
}
