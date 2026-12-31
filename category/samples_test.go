package category_test

import (
	"path/filepath"
	"testing"

	"github.com/lioneljmorrison/spend-report/bank"
	"github.com/lioneljmorrison/spend-report/category"
)

func TestCategoryOfSampleTransactions(t *testing.T) {
	tests := []struct {
		sample string
		count  int
		want   map[string]string
	}{
		{"one-month", 6, map[string]string{
			"Greenway Grocers":     "Groceries",
			"Corner Cafe":          "Eating out",
			"GREENWAY GROCERS 114": "Groceries",
			"City Buses":           "Travel",
			"Harbour Books":        "Other",
			"Acme Payroll":         "Income",
		}},
		{"refunds", 6, map[string]string{
			"Lamp & Co, Riverside": "Home",
			"Greenway Grocers":     "Groceries",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.sample, func(t *testing.T) {
			dir := filepath.Join("..", "samples", tt.sample)
			rules, err := category.ReadRules(filepath.Join(dir, "categories.csv"))
			if err != nil {
				t.Fatal(err)
			}
			transactions, skipped, err := bank.ReadExport(filepath.Join(dir, "export.csv"))
			if err != nil {
				t.Fatal(err)
			}
			if len(skipped) != 0 {
				t.Errorf("skipped %v, want no skipped rows", skipped)
			}
			if len(transactions) != tt.count {
				t.Fatalf("got %d transactions, want %d", len(transactions), tt.count)
			}
			for _, tx := range transactions {
				want, ok := tt.want[tx.Description]
				if !ok {
					t.Fatalf("unexpected transaction description %q", tx.Description)
				}
				if got := rules.Category(tx); got != want {
					t.Errorf("category of %q = %q, want %q", tx.Description, got, want)
				}
			}
		})
	}
}
