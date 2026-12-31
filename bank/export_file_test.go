package bank_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/lioneljmorrison/spend-report/bank"
)

func TestReadExportLoadsFile(t *testing.T) {
	path := writeExportFile(t, "Date,Description,Amount\n2028-07-05, \"Market, North\" ,-7\n2028-07-01,Refund,7.25\n")
	got, skipped, err := bank.ReadExport(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(skipped) != 0 {
		t.Errorf("skipped %v, want no skipped rows", skipped)
	}
	want := map[string]struct {
		date  string
		cents string
	}{
		"Market, North": {"2028-07-05", "-700"},
		"Refund":        {"2028-07-01", "725"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d transactions, want %d", len(got), len(want))
	}
	for i, tx := range got {
		if tx.AmountCents == nil {
			t.Fatalf("transaction %d has no amount", i)
		}
		expected, ok := want[tx.Description]
		if !ok {
			t.Fatalf("unexpected transaction description %q", tx.Description)
		}
		if date, cents := tx.Date.Format(time.DateOnly), tx.AmountCents.String(); date != expected.date || cents != expected.cents {
			t.Errorf("transaction %q = (%s, %s cents), want (%s, %s cents)", tx.Description, date, cents, expected.date, expected.cents)
		}
		delete(want, tx.Description)
	}
}

func TestReadExportSkipsInvalidRowOfFile(t *testing.T) {
	path := writeExportFile(t, "Date,Description,Amount\n2028-07-01,Refund,7.255\n2028-07-05,Market,-7\n")
	got, skipped, err := bank.ReadExport(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Description != "Market" {
		t.Errorf("got transactions %v, want only Market", got)
	}
	want := []bank.SkippedRow{{Line: 2, Reason: `bad amount "7.255"`}}
	if !slices.Equal(skipped, want) {
		t.Errorf("skipped rows = %v, want %v", skipped, want)
	}
}

func TestReadExportReturnsInvalidFileError(t *testing.T) {
	path := writeExportFile(t, "Date,Memo,Amount\n2028-07-05,Market,-7\n")
	if _, _, err := bank.ReadExport(path); err == nil {
		t.Fatal("loaded a file with an invalid header")
	}
}

func TestReadExportReturnsMissingFileError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.csv")
	if _, _, err := bank.ReadExport(path); err == nil {
		t.Fatal("loaded a file that does not exist")
	}
}

func writeExportFile(t *testing.T, contents string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "export.csv")
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}
