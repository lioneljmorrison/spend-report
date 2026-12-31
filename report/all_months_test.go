package report_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/lioneljmorrison/spend-report/bank"
	"github.com/lioneljmorrison/spend-report/report"
	"github.com/lioneljmorrison/spend-report/spending"
)

func TestTextAddsUpAllMonths(t *testing.T) {
	tests := []struct {
		name   string
		months []spending.Month
		want   string
	}{
		{
			"a category in every month",
			[]spending.Month{
				month(t, "2028-01", "100", line{"Travel", "100"}),
				month(t, "2028-02", "250", line{"Travel", "250"}),
				month(t, "2028-03", "5", line{"Travel", "5"}),
			},
			textLine("Travel", "3.55") + textLine("Total", "3.55"),
		},
		{
			"categories missing from some months",
			[]spending.Month{
				month(t, "2028-01", "2300", line{"Home", "2000"}, line{"Travel", "300"}),
				month(t, "2028-02", "450", line{"Eating out", "450"}),
				month(t, "2028-03", "100", line{"Travel", "100"}),
			},
			textLine("Home", "20.00") + textLine("Eating out", "4.50") + textLine("Travel", "4.00") + textLine("Total", "28.50"),
		},
		{
			"the same month in two years",
			[]spending.Month{
				month(t, "2027-01", "300", line{"Travel", "300"}),
				month(t, "2028-01", "400", line{"Travel", "400"}),
			},
			textLine("Travel", "7.00") + textLine("Total", "7.00"),
		},
		{
			"a refund in a later month takes a category to zero",
			[]spending.Month{
				month(t, "2028-01", "2600", line{"Home", "2500"}, line{"Travel", "100"}),
				month(t, "2028-02", "-2500", line{"Home", "-2500"}),
			},
			textLine("Travel", "1.00") + textLine("Home", "0.00") + textLine("Total", "1.00"),
		},
		{
			"everything comes back",
			[]spending.Month{
				month(t, "2028-01", "2500", line{"Home", "2500"}),
				month(t, "2028-02", "-2500", line{"Home", "-2500"}),
			},
			textLine("Home", "0.00") + textLine("Total", "0.00"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkAllMonths(t, tt.months, tt.want)
		})
	}
}

func TestTextOrdersAllMonthsByAmountThenName(t *testing.T) {
	tests := []struct {
		name   string
		months []spending.Month
		want   string
	}{
		{
			"largest sum is not the largest of any month",
			[]spending.Month{
				month(t, "2028-01", "800", line{"Travel", "500"}, line{"Eating out", "300"}),
				month(t, "2028-02", "700", line{"Groceries", "400"}, line{"Eating out", "300"}),
			},
			textLine("Eating out", "6.00") + textLine("Travel", "5.00") + textLine("Groceries", "4.00") + textLine("Total", "15.00"),
		},
		{
			"amounts with different numbers of digits",
			[]spending.Month{
				month(t, "2028-01", "900", line{"Eating out", "900"}),
				month(t, "2028-02", "12000", line{"Travel", "10000"}, line{"Groceries", "2000"}),
			},
			textLine("Travel", "100.00") + textLine("Groceries", "20.00") + textLine("Eating out", "9.00") + textLine("Total", "129.00"),
		},
		{
			"equal sums",
			[]spending.Month{
				month(t, "2028-01", "700", line{"Travel", "500"}, line{"Groceries", "200"}),
				month(t, "2028-02", "800", line{"Eating out", "500"}, line{"Groceries", "300"}),
			},
			textLine("Eating out", "5.00") + textLine("Groceries", "5.00") + textLine("Travel", "5.00") + textLine("Total", "15.00"),
		},
		{
			"below zero",
			[]spending.Month{
				month(t, "2028-01", "-200", line{"Eating out", "100"}, line{"Travel", "-300"}),
				month(t, "2028-02", "-350", line{"Groceries", "-50"}, line{"Home", "-300"}),
			},
			textLine("Eating out", "1.00") + textLine("Groceries", "-0.50") + textLine("Home", "-3.00") + textLine("Travel", "-3.00") + textLine("Total", "-5.50"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkAllMonths(t, tt.months, tt.want)
		})
	}
}

func TestTextKeepsAllMonthsExact(t *testing.T) {
	tests := []struct {
		name   string
		months []spending.Month
		want   string
	}{
		{
			"more digits than a float64 holds",
			[]spending.Month{
				month(t, "2028-01", "9007199254740992", line{"Travel", "9007199254740992"}),
				month(t, "2028-02", "1", line{"Travel", "1"}),
			},
			textLine("Travel", "90071992547409.93") + textLine("Total", "90071992547409.93"),
		},
		{
			"sum larger than an int64",
			[]spending.Month{
				month(t, "2028-01", "9223372036854775807", line{"Travel", "9223372036854775807"}),
				month(t, "2028-02", "2", line{"Travel", "2"}),
			},
			textLine("Travel", "92233720368547758.09") + textLine("Total", "92233720368547758.09"),
		},
		{
			"large amounts one cent apart",
			[]spending.Month{
				month(t, "2028-01", "100000000000000000000", line{"Eating out", "100000000000000000000"}),
				month(t, "2028-02", "100000000000000000001", line{"Travel", "100000000000000000001"}),
			},
			textLine("Travel", "1000000000000000000.01") + textLine("Eating out", "1000000000000000000.00") + textLine("Total", "2000000000000000000.01"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkAllMonths(t, tt.months, tt.want)
		})
	}
}

func TestTextEndsWithAllMonthsAfterSkippedRows(t *testing.T) {
	months := []spending.Month{
		month(t, "2028-01", "450", line{"Eating out", "450"}),
		month(t, "2028-02", "300", line{"Eating out", "300"}),
	}
	monthsText := "\n2028-01\n" + textLine("Eating out", "4.50") + textLine("Total", "4.50") +
		"\n2028-02\n" + textLine("Eating out", "3.00") + textLine("Total", "3.00")
	allMonths := "\nAll months\n" + textLine("Eating out", "7.50") + textLine("Total", "7.50")

	tests := []struct {
		name    string
		skipped []bank.SkippedRow
		want    string
	}{
		{
			"one skipped row",
			[]bank.SkippedRow{{Line: 3, Reason: `bad date "2028-02-30"`}},
			"\nSkipped rows\n  line 3: bad date \"2028-02-30\"\n",
		},
		{
			"several skipped rows",
			[]bank.SkippedRow{
				{Line: 2, Reason: `bad amount "four"`},
				{Line: 7, Reason: "expected 3 columns, found 2"},
			},
			"\nSkipped rows\n  line 2: bad amount \"four\"\n  line 7: expected 3 columns, found 2\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkText(t, months, tt.skipped, "Spending report\n"+monthsText+tt.want+allMonths)
		})
	}
}

// The report is made twice from the same months, so that a change to them shows.
func TestTextLeavesMonthsUnchangedWhenAddingThemUp(t *testing.T) {
	months := []spending.Month{
		month(t, "2028-01", "800", line{"Travel", "500"}, line{"Eating out", "300"}),
		month(t, "2028-02", "700", line{"Groceries", "400"}, line{"Eating out", "300"}),
	}
	want := "Spending report\n" +
		"\n2028-01\n" + textLine("Travel", "5.00") + textLine("Eating out", "3.00") + textLine("Total", "8.00") +
		"\n2028-02\n" + textLine("Groceries", "4.00") + textLine("Eating out", "3.00") + textLine("Total", "7.00") +
		"\nAll months\n" + textLine("Eating out", "6.00") + textLine("Travel", "5.00") + textLine("Groceries", "4.00") + textLine("Total", "15.00")
	checkText(t, months, nil, want)
	checkText(t, months, nil, want)
}

// textLine is a line of the report for a name of up to 20 characters.
func textLine(name, amount string) string {
	return fmt.Sprintf("  %-20s%12s\n", name, amount)
}

// checkAllMonths compares what follows the heading of the last section.
func checkAllMonths(t *testing.T, months []spending.Month, want string) {
	t.Helper()
	text := report.Text(months, nil)
	_, got, found := strings.Cut(text, "\nAll months\n")
	if !found {
		t.Fatalf("report has no section for all months:\n%s", text)
	}
	if got != want {
		t.Errorf("all months are\n%s\nwant\n%s", got, want)
	}
}
