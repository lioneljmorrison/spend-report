package main_test

import (
	"fmt"
	"testing"
)

func TestSpendAddsUpAllMonthsOfReport(t *testing.T) {
	spend := buildSpend(t)
	tests := []struct {
		name string
		rows string
		want string
	}{
		{
			"income left out and a refund in a later month",
			"2028-02-03,Corner Cafe,-4.50\n" +
				"2028-01-05,Harbour Books,-15.50\n" +
				"2028-01-28,Acme Payroll,2100.00\n" +
				"2028-03-09,Harbour Books,15.50\n" +
				"2028-03-28,Acme Payroll,2100.00\n",
			"\n2028-01\n" + textLine("Other", "15.50") + textLine("Total", "15.50") +
				"\n2028-02\n" + textLine("Eating out", "4.50") + textLine("Total", "4.50") +
				"\n2028-03\n" + textLine("Other", "-15.50") + textLine("Total", "-15.50") +
				"\nAll months\n" + textLine("Eating out", "4.50") + textLine("Other", "0.00") + textLine("Total", "4.50"),
		},
		{
			"a skipped row between two months",
			"2028-01-05,Corner Cafe,-4.50\n" +
				"2028-02-30,Corner Cafe,-1.00\n" +
				"2028-02-05,Corner Cafe,-3.00\n",
			"\n2028-01\n" + textLine("Eating out", "4.50") + textLine("Total", "4.50") +
				"\n2028-02\n" + textLine("Eating out", "3.00") + textLine("Total", "3.00") +
				"\nSkipped rows\n  line 3: bad date \"2028-02-30\"\n" +
				"\nAll months\n" + textLine("Eating out", "7.50") + textLine("Total", "7.50"),
		},
		{
			"a second month with only income",
			"2028-01-05,Corner Cafe,-4.50\n" +
				"2028-02-28,Acme Payroll,2100.00\n",
			"\n2028-01\n" + textLine("Eating out", "4.50") + textLine("Total", "4.50"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rules := writeFile(t, "categories.csv", goodRules)
			export := writeFile(t, "export.csv", "Date,Description,Amount\n"+tt.rows)
			checkReport(t, spend, "Spending report\n"+tt.want, "-categories", rules, export)
		})
	}
}

// textLine is a line of the report for a name of up to 20 characters.
func textLine(name, amount string) string {
	return fmt.Sprintf("  %-20s%12s\n", name, amount)
}
