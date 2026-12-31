package spending_test

import "testing"

func TestByMonthLeavesOutIncome(t *testing.T) {
	runByMonth(t, []byMonthTest{
		{
			"salary beside spending",
			[]row{
				{"2026-05-01", "Groceries", "-5420"},
				{"2026-05-28", "Income", "210000"},
			},
			[]string{"2026-05", "Groceries: 5420", "= 5420"},
		},
		{
			"several between other transactions",
			[]row{
				{"2026-05-01", "Income", "210000"},
				{"2026-05-02", "Travel", "-2000"},
				{"2026-05-03", "Income", "1550"},
				{"2026-05-04", "Home", "-300"},
			},
			[]string{"2026-05", "Travel: 2000", "Home: 300", "= 2300"},
		},
		{
			"in every month",
			[]row{
				{"2026-05-28", "Income", "210000"},
				{"2026-05-29", "Home", "-300"},
				{"2026-06-28", "Income", "210000"},
				{"2026-06-29", "Home", "-400"},
			},
			[]string{"2026-05", "Home: 300", "= 300", "2026-06", "Home: 400", "= 400"},
		},
		{
			"negative amount",
			[]row{
				{"2026-05-01", "Home", "-300"},
				{"2026-05-28", "Income", "-4000"},
			},
			[]string{"2026-05", "Home: 300", "= 300"},
		},
		{
			"adding up to zero",
			[]row{
				{"2026-05-01", "Home", "-300"},
				{"2026-05-27", "Income", "4000"},
				{"2026-05-28", "Income", "-4000"},
			},
			[]string{"2026-05", "Home: 300", "= 300"},
		},
		{
			"another category with the word in its name",
			[]row{
				{"2026-05-01", "Income tax", "-9000"},
				{"2026-05-28", "Income", "210000"},
			},
			[]string{"2026-05", "Income tax: 9000", "= 9000"},
		},
	})
}

func TestByMonthLeavesOutMonthsWithOnlyIncome(t *testing.T) {
	runByMonth(t, []byMonthTest{
		{
			"nothing but income",
			[]row{{"2026-05-28", "Income", "210000"}},
			nil,
		},
		{
			"between months with spending",
			[]row{
				{"2026-05-01", "Home", "-300"},
				{"2026-06-28", "Income", "210000"},
				{"2026-07-01", "Home", "-400"},
			},
			[]string{"2026-05", "Home: 300", "= 300", "2026-07", "Home: 400", "= 400"},
		},
		{
			"negative income",
			[]row{
				{"2026-05-01", "Home", "-300"},
				{"2026-06-28", "Income", "-4000"},
			},
			[]string{"2026-05", "Home: 300", "= 300"},
		},
		{
			"beside a zero amount",
			[]row{
				{"2026-05-01", "Home", "-300"},
				{"2026-06-01", "Home", "0"},
				{"2026-06-28", "Income", "210000"},
			},
			[]string{"2026-05", "Home: 300", "= 300"},
		},
	})
}

func TestByMonthRefundsLowerTheirCategory(t *testing.T) {
	runByMonth(t, []byMonthTest{
		{
			"part of the price, beside a salary",
			[]row{
				{"2026-05-01", "Home", "-6000"},
				{"2026-05-09", "Home", "1500"},
				{"2026-05-28", "Income", "210000"},
			},
			[]string{"2026-05", "Home: 4500", "= 4500"},
		},
		{
			"in the month it arrives",
			[]row{
				{"2026-05-31", "Home", "-6000"},
				{"2026-06-01", "Home", "6000"},
				{"2026-06-02", "Groceries", "-999"},
			},
			[]string{
				"2026-05", "Home: 6000", "= 6000",
				"2026-06", "Groceries: 999", "Home: -6000", "= -5001",
			},
		},
		{
			"down to zero keeps the month and category",
			[]row{
				{"2026-05-01", "Home", "-6000"},
				{"2026-05-09", "Home", "6000"},
			},
			[]string{"2026-05", "Home: 0", "= 0"},
		},
		{
			"month with only a refund and a salary",
			[]row{
				{"2026-05-09", "Home", "6000"},
				{"2026-05-28", "Income", "210000"},
			},
			[]string{"2026-05", "Home: -6000", "= -6000"},
		},
		{
			"largest amount first below zero",
			[]row{
				{"2026-05-01", "Books", "500"},
				{"2026-05-02", "Home", "200"},
				{"2026-05-03", "Other", "1000"},
			},
			[]string{"2026-05", "Home: -200", "Books: -500", "Other: -1000", "= -1700"},
		},
	})
}
