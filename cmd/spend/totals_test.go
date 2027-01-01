package main_test

import (
	"strings"
	"testing"
)

// TestSpendAddsUpMonths checks the section that adds up all months. It comes
// last in the report, and only when there is more than one month.
func TestSpendAddsUpMonths(t *testing.T) {
	spend := buildSpend(t)
	tests := []struct {
		name  string
		rules string
		rows  string
		want  string
	}{
		{
			name:  "two months with skipped rows and Income",
			rules: "payroll,Income\ncafe,Eating out\nbus,Travel\n",
			rows: "2026-05-02,Corner Cafe,-12.00\n" +
				"2026-05-03,City Bus,-3.25\n" +
				"2026-05-28,Acme Payroll,2100.00\n" +
				"2026-06-04,Corner Cafe,-20.00\n" +
				"2026-06-05,City Bus,3.25\n" +
				"2026-02-30,Corner Cafe,-3.00\n",
			want: "Spending report\n" +
				"\n2026-05\n" +
				"  Eating out" + strings.Repeat(" ", 17) + "12.00\n" +
				"  Travel" + strings.Repeat(" ", 22) + "3.25\n" +
				"  Total" + strings.Repeat(" ", 22) + "15.25\n" +
				"\n2026-06\n" +
				"  Eating out" + strings.Repeat(" ", 17) + "20.00\n" +
				"  Travel" + strings.Repeat(" ", 21) + "-3.25\n" +
				"  Total" + strings.Repeat(" ", 22) + "16.75\n" +
				"\nSkipped rows\n" +
				"  line 7: bad date \"2026-02-30\"\n" +
				"\nAll months\n" +
				"  Eating out" + strings.Repeat(" ", 17) + "32.00\n" +
				"  Travel" + strings.Repeat(" ", 22) + "0.00\n" +
				"  Total" + strings.Repeat(" ", 22) + "32.00\n",
		},
		{
			name:  "one month with skipped rows",
			rules: "cafe,Eating out\n",
			rows:  "2026-05-02,Corner Cafe,-3.25\n2026-05-03,Corner Cafe\n",
			want: "Spending report\n\n2026-05\n" +
				"  Eating out" + strings.Repeat(" ", 18) + "3.25\n" +
				"  Total" + strings.Repeat(" ", 23) + "3.25\n" +
				"\nSkipped rows\n" +
				"  line 3: expected 3 columns, found 2\n",
		},
		{
			name:  "total beyond an int64",
			rules: "cafe,Eating out\n",
			rows:  "2026-05-02,Corner Cafe,-92233720368547758.07\n2026-06-02,Corner Cafe,-92233720368547758.07\n",
			want: "Spending report\n\n2026-05\n" +
				"  Eating out" + strings.Repeat(" ", 10) + "92233720368547758.07\n" +
				"  Total" + strings.Repeat(" ", 15) + "92233720368547758.07\n" +
				"\n2026-06\n" +
				"  Eating out" + strings.Repeat(" ", 10) + "92233720368547758.07\n" +
				"  Total" + strings.Repeat(" ", 15) + "92233720368547758.07\n" +
				"\nAll months\n" +
				"  Eating out" + strings.Repeat(" ", 10) + "184467440737095516.14\n" +
				"  Total" + strings.Repeat(" ", 15) + "184467440737095516.14\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			categories := writeFile(t, dir, "categories.csv", "Match,Category\n"+tt.rules)
			exportFile := writeFile(t, dir, "export.csv", "Date,Description,Amount\n"+tt.rows)
			checkPrints(t, spend, tt.want, "-categories", categories, exportFile)
		})
	}
}
