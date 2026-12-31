package bank_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/lioneljmorrison/spend-report/bank"
)

func TestReadExportSkipsBadRowsOfSample(t *testing.T) {
	got, skipped, err := bank.ReadExport(filepath.Join("..", "samples", "bad-rows", "export.csv"))
	if err != nil {
		t.Fatal(err)
	}
	var descriptions []string
	for _, tx := range got {
		descriptions = append(descriptions, tx.Description)
	}
	slices.Sort(descriptions)
	if want := []string{"Corner Cafe", "Greenway Grocers"}; !slices.Equal(descriptions, want) {
		t.Errorf("descriptions = %q, want %q", descriptions, want)
	}
	want := []bank.SkippedRow{
		{Line: 3, Reason: `bad date "2026-04-31"`},
		{Line: 5, Reason: `bad amount "1,204.50"`},
		{Line: 6, Reason: "expected 3 columns, found 2"},
	}
	if !slices.Equal(skipped, want) {
		t.Errorf("skipped rows = %v, want %v", skipped, want)
	}
}
