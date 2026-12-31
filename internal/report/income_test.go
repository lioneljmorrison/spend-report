package report_test

import (
	"strings"
	"testing"

	"github.com/lioneljmorrison/spend-report/internal/categories"
	"github.com/lioneljmorrison/spend-report/internal/export"
	"github.com/lioneljmorrison/spend-report/internal/report"
)

func TestByMonthOmitsIncomeOnlyMonths(t *testing.T) {
	tests := []struct {
		name   string
		amount int64
	}{
		{"payment", 84000},
		{"reversal", -84000},
		{"zero", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx := []export.Transaction{
				{Date: date(2026, 2, 3), Amount: tt.amount, Category: "Income"},
			}
			checkMonths(t, report.ByMonth(tx), nil)
		})
	}
}

func TestByMonthKeepsRefundBalances(t *testing.T) {
	tests := []struct {
		name   string
		refund int64
		want   int64
	}{
		{"partial refund", 750, 450},
		{"full refund", 1200, 0},
		{"refund exceeds spending", 1500, -300},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx := []export.Transaction{
				{Date: date(2026, 1, 4), Amount: 2500, Category: "Income"},
				{Date: date(2026, 1, 7), Amount: -1200, Category: "Books"},
				{Date: date(2026, 1, 9), Amount: tt.refund, Category: "Books"},
			}
			want := []report.MonthSpend{
				{
					Month:      "2026-01",
					Categories: []report.CategorySpend{{Category: "Books", Amount: tt.want}},
					Total:      tt.want,
				},
			}
			checkMonths(t, report.ByMonth(tx), want)
		})
	}
}

func TestByMonthWithExportAndRules(t *testing.T) {
	const rulesCSV = `Match,Category
Aster Books,Books
Orchid Payroll,Income
Birch Studio,income
`
	const exportCSV = `Date,Description,Amount
2026-03-01,Aster Books return,25.00
2026-02-01,Orchid Payroll,1500.00
2026-01-31,Aster Books,-20.00
2026-01-08,Birch Studio,-6.25
2026-01-14,Birch Studio return,1.25
2026-01-31,Orchid Payroll correction,-10.00
2026-03-02,Orchid Payroll adjustment,0.00
2026-03-02,Unmatched refund,1.00
`
	rules, err := categories.ReadRules(strings.NewReader(rulesCSV))
	if err != nil {
		t.Fatalf("ReadRules: %v", err)
	}
	tx, _, err := export.Read(strings.NewReader(exportCSV))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	categories.Assign(rules, tx)

	want := []report.MonthSpend{
		{
			Month: "2026-01",
			Categories: []report.CategorySpend{
				{Category: "Books", Amount: 2000},
				{Category: "income", Amount: 500},
			},
			Total: 2500,
		},
		{
			Month: "2026-03",
			Categories: []report.CategorySpend{
				{Category: "Other", Amount: -100},
				{Category: "Books", Amount: -2500},
			},
			Total: -2600,
		},
	}
	checkMonths(t, report.ByMonth(tx), want)
}
