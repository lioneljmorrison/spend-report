package spending_test

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lioneljmorrison/spend-report/internal/bankexport"
	"github.com/lioneljmorrison/spend-report/internal/categories"
	"github.com/lioneljmorrison/spend-report/internal/spending"
)

// categorised reads an export and category rules the way a program would.
func categorised(t *testing.T, export, rulesFile io.Reader) []spending.Transaction {
	t.Helper()
	rules, err := categories.Read(rulesFile)
	if err != nil {
		t.Fatal(err)
	}
	read, _, err := bankexport.Read(export)
	if err != nil {
		t.Fatal(err)
	}
	var txs []spending.Transaction
	for _, tx := range read {
		txs = append(txs, spending.Transaction{
			Date:        tx.Date,
			Category:    categories.Find(rules, tx.Description),
			AmountCents: tx.AmountCents,
		})
	}
	return txs
}

func TestByMonthOfExportAndRules(t *testing.T) {
	const rules = "Match,Category\n" +
		"\"Lamp & Co, Riverside\",Home\n" +
		"greenway,Groceries\n"
	const export = "Date,Description,Amount\n" +
		"2026-02-02,\"Lamp & Co, Riverside\",-60.00\n" +
		"2026-02-20,Greenway Grocers,-42.10\n" +
		"2026-01-15,Greenway Grocers,-18.75\n" +
		"2026-03-06,GREENWAY GROCERS 114,-9.99\n" +
		"2026-03-07,Harbour Books,-15.5\n" +
		"2026-01-30,\"Lamp & Co, Riverside\",-18.75\n"

	txs := categorised(t, strings.NewReader(export), strings.NewReader(rules))
	assertMonths(t, spending.ByMonth(txs), []string{
		"2026-01", "Groceries: 1875", "Home: 1875", "= 3750",
		"2026-02", "Home: 6000", "Groceries: 4210", "= 10210",
		"2026-03", "Other: 1550", "Groceries: 999", "= 2549",
	})
}

func TestByMonthOfBadRowsSample(t *testing.T) {
	dir := filepath.Join("..", "..", "samples", "bad-rows")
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

	assertMonths(t, spending.ByMonth(categorised(t, export, rules)), []string{
		"2026-04", "Groceries: 1200", "Eating out: 325", "= 1525",
	})
}
