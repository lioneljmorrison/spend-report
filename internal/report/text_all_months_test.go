package report_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/lioneljmorrison/spend-report/internal/bankexport"
	"github.com/lioneljmorrison/spend-report/internal/report"
	"github.com/lioneljmorrison/spend-report/internal/spending"
)

// amountLine is a line of the report with a name and an amount.
func amountLine(name, amount string) string {
	return fmt.Sprintf("  %-20s%12s\n", name, amount)
}

// afterAllMonths returns everything that follows the heading of the section that
// adds up all months.
func afterAllMonths(t *testing.T, text string) string {
	t.Helper()
	_, section, found := strings.Cut(text, "\nAll months\n")
	if !found {
		t.Fatalf("Text returned no section for all months:\n%s", text)
	}
	return section
}

func TestTextAddsUpAllMonths(t *testing.T) {
	tests := []struct {
		name   string
		months []spending.Month
		want   string
	}{
		{
			"largest sum first",
			[]spending.Month{
				month(t, "2026-05", "3000", amount{"Books", "2000"}, amount{"Travel", "1000"}),
				month(t, "2026-06", "30000", amount{"Travel", "20000"}, amount{"Books", "10000"}),
			},
			amountLine("Travel", "210.00") + amountLine("Books", "120.00") + amountLine("Total", "330.00"),
		},
		{
			"equal sums by name",
			[]spending.Month{
				month(t, "2026-05", "400", amount{"Travel", "300"}, amount{"Home", "100"}),
				month(t, "2026-06", "500", amount{"Books", "300"}, amount{"Home", "200"}),
			},
			amountLine("Books", "3.00") + amountLine("Home", "3.00") + amountLine("Travel", "3.00") + amountLine("Total", "9.00"),
		},
		{
			"three months with categories that are not in all of them",
			[]spending.Month{
				month(t, "2026-01", "10000", amount{"Home", "10000"}),
				month(t, "2026-02", "2000", amount{"Travel", "2000"}),
				month(t, "2027-01", "6", amount{"Cafés", "5"}, amount{"Home", "1"}),
			},
			amountLine("Home", "100.01") + amountLine("Travel", "20.00") + amountLine("Cafés", "0.05") + amountLine("Total", "120.06"),
		},
		{
			"refunds down to zero and below",
			[]spending.Month{
				month(t, "2026-05", "6500", amount{"Home", "6000"}, amount{"Groceries", "500"}),
				month(t, "2026-06", "-6750", amount{"Groceries", "-750"}, amount{"Home", "-6000"}),
			},
			amountLine("Home", "0.00") + amountLine("Groceries", "-2.50") + amountLine("Total", "-2.50"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := afterAllMonths(t, report.Text(tt.months, nil)); got != tt.want {
				t.Errorf("section for all months is\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

func TestTextAllMonthsAmountsAreExact(t *testing.T) {
	tests := []struct {
		name   string
		months []spending.Month
		want   []string
	}{
		{
			"sum larger than an int64",
			[]spending.Month{
				month(t, "2026-05", "9223372036854775807", amount{"Home", "9223372036854775807"}),
				month(t, "2026-06", "1", amount{"Home", "1"}),
			},
			[]string{"Home", "92233720368547758.08", "Total", "92233720368547758.08"},
		},
		{
			"large amounts a cent apart",
			[]spending.Month{
				month(t, "2026-05", "9007199254740992", amount{"Books", "9007199254740992"}),
				month(t, "2026-06", "9007199254740993", amount{"Travel", "9007199254740993"}),
			},
			[]string{"Travel", "90071992547409.93", "Books", "90071992547409.92", "Total", "180143985094819.85"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := strings.Fields(afterAllMonths(t, report.Text(tt.months, nil)))
			if !slices.Equal(got, tt.want) {
				t.Errorf("words of the section are %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTextEndsWithAllMonths(t *testing.T) {
	months := []spending.Month{
		month(t, "2026-04", "1525", amount{"Groceries", "1200"}, amount{"Eating out", "325"}),
		month(t, "2026-06", "-4450", amount{"Other", "1550"}, amount{"Home", "-6000"}),
	}
	monthsText := "Spending report\n" +
		"\n2026-04\n" +
		amountLine("Groceries", "12.00") +
		amountLine("Eating out", "3.25") +
		amountLine("Total", "15.25") +
		"\n2026-06\n" +
		amountLine("Other", "15.50") +
		amountLine("Home", "-60.00") +
		amountLine("Total", "-44.50")
	allMonthsText := "\nAll months\n" +
		amountLine("Other", "15.50") +
		amountLine("Groceries", "12.00") +
		amountLine("Eating out", "3.25") +
		amountLine("Home", "-60.00") +
		amountLine("Total", "-29.25")

	tests := []struct {
		name    string
		skipped []bankexport.Skipped
		want    string
	}{
		{"after the last month", nil, monthsText + allMonthsText},
		{
			"after the skipped rows",
			[]bankexport.Skipped{
				{Line: 3, Reason: `bad date "2026-04-31"`},
				{Line: 6, Reason: "expected 3 columns, found 2"},
			},
			monthsText +
				"\nSkipped rows\n" +
				"  line 3: bad date \"2026-04-31\"\n" +
				"  line 6: expected 3 columns, found 2\n" +
				allMonthsText,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := report.Text(months, tt.skipped); got != tt.want {
				t.Errorf("Text returned\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

func TestTextWithoutMonthsHasNoAllMonths(t *testing.T) {
	tests := []struct {
		name    string
		skipped []bankexport.Skipped
		want    string
	}{
		{"nothing at all", nil, "Spending report\n"},
		{
			"only skipped rows",
			[]bankexport.Skipped{{Line: 2, Reason: "expected 3 columns, found 2"}},
			"Spending report\n\nSkipped rows\n  line 2: expected 3 columns, found 2\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := report.Text(nil, tt.skipped); got != tt.want {
				t.Errorf("Text returned\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

func TestTextLeavesItsMonthsUnchanged(t *testing.T) {
	months := []spending.Month{
		month(t, "2026-05", "1500", amount{"Home", "1200"}, amount{"Travel", "300"}),
		month(t, "2026-06", "900", amount{"Travel", "800"}, amount{"Home", "100"}),
	}
	report.Text(months, nil)

	var got []string
	for _, m := range months {
		got = append(got, m.Month)
		for _, c := range m.Categories {
			got = append(got, c.Category+": "+c.AmountCents.String())
		}
		got = append(got, "= "+m.TotalCents.String())
	}
	want := []string{
		"2026-05", "Home: 1200", "Travel: 300", "= 1500",
		"2026-06", "Travel: 800", "Home: 100", "= 900",
	}
	if !slices.Equal(got, want) {
		t.Errorf("after Text the months are\n%q, want\n%q", got, want)
	}
}
