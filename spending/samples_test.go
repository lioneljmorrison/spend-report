package spending_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/lioneljmorrison/spend-report/bank"
	"github.com/lioneljmorrison/spend-report/category"
	"github.com/lioneljmorrison/spend-report/spending"
)

func TestByMonthAddsUpOneMonthSample(t *testing.T) {
	txs, sampleRules := loadSample(t, "one-month")
	// Only the money spent matters here, so leave out the salary.
	txs = slices.DeleteFunc(txs, func(tx bank.Transaction) bool {
		return tx.AmountCents.Sign() > 0
	})
	checkMonths(t, spending.ByMonth(txs, sampleRules), []string{
		"2026-01 Groceries 8525",
		"2026-01 Travel 2000",
		"2026-01 Other 1550",
		"2026-01 Eating out 450",
		"2026-01 total 12525",
	})
}

func TestByMonthAddsUpSampleMonthsBeforeRefund(t *testing.T) {
	txs, sampleRules := loadSample(t, "refunds")
	months := spending.ByMonth(txs, sampleRules)
	if len(months) < 2 {
		t.Fatalf("got %d months, want at least 2", len(months))
	}
	// The refund arrives in the third month.
	checkMonths(t, months[:2], []string{
		"2026-01 Groceries 1875",
		"2026-01 Home 1875",
		"2026-01 total 3750",
		"2026-02 Home 6000",
		"2026-02 Groceries 4210",
		"2026-02 total 10210",
	})
}

func loadSample(t *testing.T, sample string) ([]bank.Transaction, category.Rules) {
	t.Helper()
	dir := filepath.Join("..", "samples", sample)
	sampleRules, err := category.ReadRules(filepath.Join(dir, "categories.csv"))
	if err != nil {
		t.Fatal(err)
	}
	txs, err := bank.ReadExport(filepath.Join(dir, "export.csv"))
	if err != nil {
		t.Fatal(err)
	}
	return txs, sampleRules
}
