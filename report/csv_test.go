package report_test

import (
	"encoding/csv"
	"slices"
	"strings"
	"testing"

	"github.com/lioneljmorrison/spend-report/report"
	"github.com/lioneljmorrison/spend-report/spending"
)

// plainAmounts are amounts in cents and how the CSV and JSON reports write them.
var plainAmounts = []struct {
	cents, want string
}{
	{"0", "0.00"},
	{"5", "0.05"},
	{"50", "0.50"},
	{"100", "1.00"},
	{"-5", "-0.05"},
	{"-60", "-0.60"},
	{"-6000", "-60.00"},
	{"123456789", "1234567.89"},
	{"-1234567890", "-12345678.90"},
	{"9007199254740993", "90071992547409.93"},
	{"9223372036854775809", "92233720368547758.09"},
	{"-9223372036854775809", "-92233720368547758.09"},
}

func TestCSVPrintsRows(t *testing.T) {
	january := month(t, "2028-01", "8975", line{"Groceries", "8525"}, line{"Eating out", "450"}, line{"Travel", "0"})
	march := month(t, "2028-03", "-5001", line{"Travel", "999"}, line{"Home", "-6000"})
	januaryRows := "2028-01,Groceries,85.25\n2028-01,Eating out,4.50\n2028-01,Travel,0.00\n"
	marchRows := "2028-03,Travel,9.99\n2028-03,Home,-60.00\n"

	tests := []struct {
		name   string
		months []spending.Month
		want   string
	}{
		{"nil months", nil, ""},
		{"empty months", []spending.Month{}, ""},
		{"one month", []spending.Month{january}, januaryRows},
		{"several months", []spending.Month{january, march}, januaryRows + marchRows},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := csvReport(t, tt.months)
			if want := "month,category,amount\n" + tt.want; got != want {
				t.Errorf("report is\n%q\nwant\n%q", got, want)
			}
		})
	}
}

// The months and categories here are in no sorted order, neither by name nor by
// amount, so a report that sorts them itself is found out.
func TestCSVKeepsGivenOrder(t *testing.T) {
	got := csvReport(t, []spending.Month{
		month(t, "2028-03", "8975", line{"Travel", "450"}, line{"Eating out", "8525"}, line{"Groceries", "0"}),
		month(t, "2028-01", "300", line{"Home", "100"}, line{"Books", "100"}, line{"Pets", "100"}),
		month(t, "2028-02", "700", line{"Groceries", "700"}),
	})
	want := "month,category,amount\n" +
		"2028-03,Travel,4.50\n" +
		"2028-03,Eating out,85.25\n" +
		"2028-03,Groceries,0.00\n" +
		"2028-01,Home,1.00\n" +
		"2028-01,Books,1.00\n" +
		"2028-01,Pets,1.00\n" +
		"2028-02,Groceries,7.00\n"
	if got != want {
		t.Errorf("report is\n%s\nwant\n%s", got, want)
	}
}

func TestCSVWritesExactAmounts(t *testing.T) {
	for _, tt := range plainAmounts {
		t.Run(tt.cents, func(t *testing.T) {
			got := csvReport(t, []spending.Month{month(t, "2028-01", tt.cents, line{"Travel", tt.cents})})
			if want := "month,category,amount\n2028-01,Travel," + tt.want + "\n"; got != want {
				t.Errorf("report is\n%q\nwant\n%q", got, want)
			}
		})
	}
}

func TestCSVKeepsCategoryNamesInOneColumn(t *testing.T) {
	for _, name := range []string{
		"Food, drink",
		`The "good" stuff`,
		`Home, garden and "DIY"`,
		"Books & magazines",
		"Cafés",
	} {
		t.Run(name, func(t *testing.T) {
			got := csvReport(t, []spending.Month{month(t, "2028-01", "450", line{name, "450"})})
			records, err := csv.NewReader(strings.NewReader(got)).ReadAll()
			if err != nil {
				t.Fatalf("the report is not sound CSV: %v\n%s", err, got)
			}
			if len(records) != 2 {
				t.Fatalf("report has %d rows, want the header and one more:\n%s", len(records), got)
			}
			if want := []string{"2028-01", name, "4.50"}; !slices.Equal(records[1], want) {
				t.Errorf("row is %q, want %q", records[1], want)
			}
		})
	}
}

func csvReport(t *testing.T, months []spending.Month) string {
	t.Helper()
	got, err := report.CSV(months)
	if err != nil {
		t.Fatal(err)
	}
	return got
}
