package main

import (
	"fmt"
	"testing"
)

func TestSpendLeavesOutMonthsWithOnlyZeroAmounts(t *testing.T) {
	categories := writeInput(t, "rules.csv", "Match,Category\ngreenway,Groceries\n")
	row := func(name, amount string) string {
		return fmt.Sprintf("  %-20s%12s\n", name, amount)
	}
	const (
		header = "Date,Description,Amount\n"
		jan    = "2026-01-03,Greenway Grocers,-5.00\n"
		feb    = "2026-02-03,Greenway Grocers,0.00\n"
		mar    = "2026-03-04,Greenway Grocers,-2.00\n"
		zero   = "2026-02-04,Greenway Grocers,0\n"
	)
	cases := []struct {
		name   string
		format string
		export string
		want   string
	}{
		{"csv with one month left", "csv", header + jan + feb, "month,category,amount\n2026-01,Groceries,5.00\n"},
		{"text with one month left", "text", header + jan + feb, "Spending report\n\n2026-01\n" + row("Groceries", "5.00") + row("Total", "5.00")},
		{"json with one month left", "json", header + jan + feb, "{\n  \"months\": [\n    {\n      \"month\": \"2026-01\",\n      \"categories\": [\n        {\n          \"category\": \"Groceries\",\n          \"amount\": \"5.00\"\n        }\n      ],\n      \"total\": \"5.00\"\n    }\n  ],\n  \"skipped\": []\n}\n"},
		{"csv with months around it", "csv", header + jan + feb + mar, "month,category,amount\n2026-01,Groceries,5.00\n2026-03,Groceries,2.00\n"},
		{"text with months around it", "text", header + jan + feb + mar, "Spending report\n\n2026-01\n" + row("Groceries", "5.00") + row("Total", "5.00") + "\n2026-03\n" + row("Groceries", "2.00") + row("Total", "2.00") + "\nAll months\n" + row("Groceries", "7.00") + row("Total", "7.00")},
		{"csv with only zero amounts", "csv", header + feb + zero, "month,category,amount\n"},
		{"text with only zero amounts", "text", header + feb + zero, "Spending report\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			exportFile := writeInput(t, "bank.csv", c.export)
			checkReport(t, c.want, "-categories", categories, "-format", c.format, exportFile)
		})
	}
}
