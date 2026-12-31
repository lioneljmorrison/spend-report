package spending_test

import (
	"path/filepath"
	"testing"

	"github.com/lioneljmorrison/spend-report/bank"
	"github.com/lioneljmorrison/spend-report/category"
	"github.com/lioneljmorrison/spend-report/spending"
)

func TestByMonthAddsUpSamples(t *testing.T) {
	tests := []struct {
		sample string
		want   []string
	}{
		{"one-month", []string{
			"2026-01 Groceries 8525",
			"2026-01 Travel 2000",
			"2026-01 Other 1550",
			"2026-01 Eating out 450",
			"2026-01 total 12525",
		}},
		{"refunds", []string{
			"2026-01 Groceries 1875",
			"2026-01 Home 1875",
			"2026-01 total 3750",
			"2026-02 Home 6000",
			"2026-02 Groceries 4210",
			"2026-02 total 10210",
			"2026-03 Groceries 999",
			"2026-03 Home -6000",
			"2026-03 total -5001",
		}},
		{"bad-rows", []string{
			"2026-04 Groceries 1200",
			"2026-04 Eating out 325",
			"2026-04 total 1525",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.sample, func(t *testing.T) {
			txs, sampleRules := loadSample(t, tt.sample)
			checkMonths(t, spending.ByMonth(txs, sampleRules), tt.want)
		})
	}
}

// loadSample returns the rows of a sample that can be read, and its rules.
func loadSample(t *testing.T, sample string) ([]bank.Transaction, category.Rules) {
	t.Helper()
	dir := filepath.Join("..", "samples", sample)
	sampleRules, err := category.ReadRules(filepath.Join(dir, "categories.csv"))
	if err != nil {
		t.Fatal(err)
	}
	txs, _, err := bank.ReadExport(filepath.Join(dir, "export.csv"))
	if err != nil {
		t.Fatal(err)
	}
	return txs, sampleRules
}
