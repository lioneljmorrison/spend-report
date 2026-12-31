package spending_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lioneljmorrison/spend-report/internal/spending"
)

func TestByMonthOfExportWithSalaryAndRefunds(t *testing.T) {
	const rules = "Match,Category\n" +
		"payroll,Income\n" +
		"lamp,Home\n"
	const export = "Date,Description,Amount\n" +
		"2026-06-03,Lamp Shop,-60.00\n" +
		"2026-06-28,Acme Payroll,2100.00\n" +
		"2026-07-02,Lamp Shop,15.5\n" +
		"2026-07-05,Harbour Books,-8.25\n" +
		"2026-07-09,Harbour Books,8.25\n" +
		"2026-07-28,ACME PAYROLL 07,2100.00\n" +
		"2026-08-28,Acme Payroll,2100\n"

	txs := categorised(t, strings.NewReader(export), strings.NewReader(rules))
	assertMonths(t, spending.ByMonth(txs), []string{
		"2026-06", "Home: 6000", "= 6000",
		"2026-07", "Other: 0", "Home: -1550", "= -1550",
	})
}

func TestByMonthOfSalaryAndRefundSamples(t *testing.T) {
	tests := []struct {
		sample string
		want   []string
	}{
		{"one-month", []string{
			"2026-01", "Groceries: 8525", "Travel: 2000", "Other: 1550", "Eating out: 450", "= 12525",
		}},
		{"refunds", []string{
			"2026-01", "Groceries: 1875", "Home: 1875", "= 3750",
			"2026-02", "Home: 6000", "Groceries: 4210", "= 10210",
			"2026-03", "Groceries: 999", "Home: -6000", "= -5001",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.sample, func(t *testing.T) {
			dir := filepath.Join("..", "..", "samples", tt.sample)
			export, err := os.Open(filepath.Join(dir, "export.csv"))
			if err != nil {
				t.Fatal(err)
			}
			defer export.Close()
			rules, err := os.Open(filepath.Join(dir, "categories.csv"))
			if err != nil {
				t.Fatal(err)
			}
			defer rules.Close()

			assertMonths(t, spending.ByMonth(categorised(t, export, rules)), tt.want)
		})
	}
}
