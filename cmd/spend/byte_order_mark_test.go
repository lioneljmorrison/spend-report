package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestSpendPrintsSampleReportsOfExportsWithByteOrderMark puts a UTF-8
// byte-order mark in front of each sample export, as spreadsheet tools do. The
// reports must be those of the exports without it.
func TestSpendPrintsSampleReportsOfExportsWithByteOrderMark(t *testing.T) {
	formats := []struct {
		name   string
		report string
	}{
		{"text", "report.txt"},
		{"csv", "report.csv"},
		{"json", "report.json"},
	}
	for _, sample := range []string{"one-month", "bad-rows", "refunds"} {
		for _, format := range formats {
			t.Run(sample+" "+format.name, func(t *testing.T) {
				dir := filepath.Join("..", "..", "samples", sample)
				content, err := os.ReadFile(filepath.Join(dir, "export.csv"))
				if err != nil {
					t.Fatal(err)
				}
				want, err := os.ReadFile(filepath.Join(dir, format.report))
				if err != nil {
					t.Fatal(err)
				}
				export := writeTestFile(t, "export.csv", "\ufeff"+string(content))

				stdout, stderr, status := runSpendForTest(
					"-categories", filepath.Join(dir, "categories.csv"),
					"-format", format.name,
					export)
				if status != 0 {
					t.Fatalf("spend gave status %d: %s", status, stderr)
				}
				if stdout != string(want) {
					t.Errorf("spend printed\n%s\nwant\n%s", stdout, want)
				}
			})
		}
	}
}
