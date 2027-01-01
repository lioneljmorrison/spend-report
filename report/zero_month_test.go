package report

import (
	"testing"
	"time"
)

func TestByMonthLeavesOutMonthsWithOnlyZeroAmounts(t *testing.T) {
	cases := []struct {
		name   string
		spends []Spend
		want   []Month
	}{
		{
			"only zero amounts",
			[]Spend{
				{Date: day(2026, time.February, 3), Category: "Groceries", Amount: 0},
				{Date: day(2026, time.February, 4), Category: "Gifts", Amount: 0},
			},
			nil,
		},
		{
			"zero amounts beside another month's spending",
			[]Spend{
				{Date: day(2026, time.January, 4), Category: "Travel", Amount: -100},
				{Date: day(2026, time.February, 3), Category: "Gifts", Amount: 0},
				{Date: day(2026, time.March, 5), Category: "Gifts", Amount: 0},
				{Date: day(2026, time.April, 6), Category: "Travel", Amount: -200},
			},
			[]Month{
				{Month: "2026-01", Categories: []Entry{{Category: "Travel", Amount: 100}}, Total: 100},
				{Month: "2026-04", Categories: []Entry{{Category: "Travel", Amount: 200}}, Total: 200},
			},
		},
		{
			"zero income and zero spending",
			[]Spend{
				{Date: day(2026, time.February, 1), Category: "Income", Amount: 0},
				{Date: day(2026, time.February, 2), Category: "Groceries", Amount: 0},
			},
			nil,
		},
		{
			"zero category is listed beside spending in its month",
			[]Spend{
				{Date: day(2026, time.March, 1), Category: "Gifts", Amount: 0},
				{Date: day(2026, time.April, 1), Category: "Gifts", Amount: 0},
				{Date: day(2026, time.April, 2), Category: "Groceries", Amount: -500},
				{Date: day(2026, time.April, 3), Category: "Arts", Amount: 0},
			},
			[]Month{
				{Month: "2026-04", Categories: []Entry{{Category: "Groceries", Amount: 500}, {Category: "Arts", Amount: 0}, {Category: "Gifts", Amount: 0}}, Total: 500},
			},
		},
		{
			"offsetting spending and refund is kept beside a zero-only month",
			[]Spend{
				{Date: day(2026, time.May, 1), Category: "Travel", Amount: -2000},
				{Date: day(2026, time.May, 2), Category: "Travel", Amount: 2000},
				{Date: day(2026, time.June, 3), Category: "Gifts", Amount: 0},
			},
			[]Month{
				{Month: "2026-05", Categories: []Entry{{Category: "Travel", Amount: 0}}, Total: 0},
			},
		},
		{
			"one cent is spending",
			[]Spend{
				{Date: day(2026, time.July, 1), Category: "Gifts", Amount: 0},
				{Date: day(2026, time.July, 2), Category: "Travel", Amount: -1},
			},
			[]Month{
				{Month: "2026-07", Categories: []Entry{{Category: "Travel", Amount: 1}, {Category: "Gifts", Amount: 0}}, Total: 1},
			},
		},
		{
			"one cent is a refund",
			[]Spend{{Date: day(2026, time.August, 1), Category: "Travel", Amount: 1}},
			[]Month{
				{Month: "2026-08", Categories: []Entry{{Category: "Travel", Amount: -1}}, Total: -1},
			},
		},
		{
			"positive income beside a zero amount",
			[]Spend{
				{Date: day(2026, time.September, 1), Category: "Income", Amount: 1000},
				{Date: day(2026, time.September, 2), Category: "Groceries", Amount: 0},
			},
			nil,
		},
		{
			"positive and negative income beside zero amounts and a retained month",
			[]Spend{
				{Date: day(2026, time.January, 4), Category: "Travel", Amount: -100},
				{Date: day(2026, time.February, 1), Category: "Income", Amount: 500},
				{Date: day(2026, time.February, 2), Category: "Groceries", Amount: 0},
				{Date: day(2026, time.March, 5), Category: "Gifts", Amount: 0},
				{Date: day(2026, time.March, 6), Category: "Income", Amount: -50},
			},
			[]Month{
				{Month: "2026-01", Categories: []Entry{{Category: "Travel", Amount: 100}}, Total: 100},
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			checkMonths(t, byMonth(t, c.spends), c.want)
		})
	}
}
