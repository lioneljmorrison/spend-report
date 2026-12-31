package bank_test

import (
	"testing"
	"time"

	"github.com/lioneljmorrison/spend-report/bank"
)

func TestReadExportLoadsCRLFFile(t *testing.T) {
	path := writeExportFile(t, "Date,Description,Amount\r\n \"2028-01-04\",Fee,-2.05\r\n")
	got, skipped, err := bank.ReadExport(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(skipped) != 0 {
		t.Errorf("skipped %v, want no skipped rows", skipped)
	}
	if len(got) != 1 {
		t.Fatalf("got %d transactions, want 1", len(got))
	}
	tx := got[0]
	if tx.AmountCents == nil {
		t.Fatal("transaction has no amount")
	}
	if date, cents := tx.Date.Format(time.DateOnly), tx.AmountCents.String(); date != "2028-01-04" || tx.Description != "Fee" || cents != "-205" {
		t.Errorf("got (%s, %q, %s cents), want (2028-01-04, %q, -205 cents)", date, tx.Description, cents, "Fee")
	}
}
