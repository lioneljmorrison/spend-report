package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

const allMonthsRulesForTest = "Match,Category\n" +
	"greenway,Groceries\n" +
	"lamp,Home\n" +
	"payroll,Income\n"

// amountLineForTest is a line of the report with a name and an amount.
func amountLineForTest(name, amount string) string {
	return fmt.Sprintf("  %-20s%12s\n", name, amount)
}

func TestSpendPrintsWholeSampleReports(t *testing.T) {
	for _, sample := range []string{"one-month", "bad-rows", "refunds"} {
		t.Run(sample, func(t *testing.T) {
			dir := filepath.Join("..", "..", "samples", sample)
			want, err := os.ReadFile(filepath.Join(dir, "report.txt"))
			if err != nil {
				t.Fatal(err)
			}
			stdout, stderr, status := runSpendForTest(
				"-categories", filepath.Join(dir, "categories.csv"), filepath.Join(dir, "export.csv"))
			if status != 0 {
				t.Fatalf("spend gave status %d: %s", status, stderr)
			}
			if stdout != string(want) {
				t.Errorf("spend printed\n%s\nwant\n%s", stdout, want)
			}
		})
	}
}

func TestSpendEndsWithAllMonthsAfterSkippedRows(t *testing.T) {
	rules := writeTestFile(t, "categories.csv", allMonthsRulesForTest)
	export := writeTestFile(t, "export.csv", "Date,Description,Amount\n"+
		"2026-06-07,Lamp Shop,20.00\n"+
		"2026-05-03,Lamp Shop,-30.00\n"+
		"2026-05-31,Greenway Grocers,-12.5\n"+
		"2026-06-31,Greenway Grocers,-7.00\n"+
		"2026-05-28,Acme Payroll,2100.00\n"+
		"2026-07-01,Greenway Grocers,-0.75\n")
	want := "Spending report\n" +
		"\n2026-05\n" +
		amountLineForTest("Home", "30.00") +
		amountLineForTest("Groceries", "12.50") +
		amountLineForTest("Total", "42.50") +
		"\n2026-06\n" +
		amountLineForTest("Home", "-20.00") +
		amountLineForTest("Total", "-20.00") +
		"\n2026-07\n" +
		amountLineForTest("Groceries", "0.75") +
		amountLineForTest("Total", "0.75") +
		"\nSkipped rows\n" +
		"  line 5: bad date \"2026-06-31\"\n" +
		"\nAll months\n" +
		amountLineForTest("Groceries", "13.25") +
		amountLineForTest("Home", "10.00") +
		amountLineForTest("Total", "23.25")

	stdout, stderr, status := runSpendForTest("-categories", rules, export)
	if status != 0 {
		t.Fatalf("spend gave status %d: %s", status, stderr)
	}
	if stdout != want {
		t.Errorf("spend printed\n%s\nwant\n%s", stdout, want)
	}
}

// TestSpendCountsOnlyReportedMonths has exports with dates in two months, of
// which the report leaves one out.
func TestSpendCountsOnlyReportedMonths(t *testing.T) {
	tests := []struct {
		name string
		row  string
	}{
		{"other month with only income", "2026-06-28,Acme Payroll,2100.00\n"},
		{"other month with only a zero amount", "2026-06-28,Greenway Grocers,0.00\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rules := writeTestFile(t, "categories.csv", allMonthsRulesForTest)
			export := writeTestFile(t, "export.csv", "Date,Description,Amount\n"+
				"2026-05-02,Greenway Grocers,-12.00\n"+tt.row)
			want := "Spending report\n" +
				"\n2026-05\n" +
				amountLineForTest("Groceries", "12.00") +
				amountLineForTest("Total", "12.00")

			stdout, stderr, status := runSpendForTest("-categories", rules, export)
			if status != 0 {
				t.Fatalf("spend gave status %d: %s", status, stderr)
			}
			if stdout != want {
				t.Errorf("spend printed\n%s\nwant\n%s", stdout, want)
			}
		})
	}
}
