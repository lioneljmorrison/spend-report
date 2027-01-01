package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/lioneljmorrison/spend-report/export"
)

// Every month fits in each of these; only the sum of the months does not.
func TestRunRefusesOutOfRangeSumOfAllMonths(t *testing.T) {
	tests := []struct {
		name string
		rows string
	}{
		{"category", "2026-01-01,shop,-92233720368547758.07\n2026-02-01,shop,-0.01\n"},
		{"only the total", "2026-01-01,shop,-92233720368547758.07\n2026-02-01,bus,-0.01\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			categories := filepath.Join(dir, "categories.csv")
			exportFile := filepath.Join(dir, "export.csv")
			if err := os.WriteFile(categories, []byte("Match,Category\nshop,Home\nbus,Travel\n"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(exportFile, []byte(exportHeader+tt.rows), 0600); err != nil {
				t.Fatal(err)
			}
			var got bytes.Buffer
			err := run([]string{"-categories", categories, exportFile}, &got)
			if !errors.Is(err, export.ErrOverflow) {
				t.Errorf("run returned %v, want ErrOverflow", err)
			}
			if got.Len() != 0 {
				t.Errorf("run wrote a report it refused:\n%s", &got)
			}
		})
	}
}
