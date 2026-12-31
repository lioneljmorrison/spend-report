package report_test

import (
	"encoding/csv"
	"reflect"
	"strings"
	"testing"

	"github.com/lioneljmorrison/spend-report/internal/report"
	"github.com/lioneljmorrison/spend-report/internal/spending"
)

// plainAmounts are amounts in cents with their text in the CSV and JSON
// reports, where nothing is padded.
var plainAmounts = []struct {
	cents string
	want  string
}{
	{"0", "0.00"},
	{"5", "0.05"},
	{"-5", "-0.05"},
	{"-50", "-0.50"},
	{"100", "1.00"},
	{"-6001", "-60.01"},
	{"120450", "1204.50"},
	{"9007199254740993", "90071992547409.93"},
	{"9223372036854775808", "92233720368547758.08"},
	{"-18446744073709551617", "-184467440737095516.17"},
}

func TestCSVRows(t *testing.T) {
	april := month(t, "2026-04", "1525", amount{"Groceries", "1200"}, amount{"Eating out", "325"})
	june := month(t, "2026-06", "-4450", amount{"Other", "1550"}, amount{"Fun", "0"}, amount{"Home", "-6000"})
	const header = "month,category,amount\n"
	const aprilRows = "2026-04,Groceries,12.00\n2026-04,Eating out,3.25\n"
	const juneRows = "2026-06,Other,15.50\n2026-06,Fun,0.00\n2026-06,Home,-60.00\n"

	tests := []struct {
		name   string
		months []spending.Month
		want   string
	}{
		{"no months", nil, header},
		{"one month", []spending.Month{april}, header + aprilRows},
		{"two months", []spending.Month{april, june}, header + aprilRows + juneRows},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := report.CSV(tt.months)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("CSV returned\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

func TestCSVAmountsAreExactAndNotPadded(t *testing.T) {
	for _, tt := range plainAmounts {
		t.Run(tt.cents, func(t *testing.T) {
			m := month(t, "2026-05", tt.cents, amount{"Home", tt.cents})
			got, err := report.CSV([]spending.Month{m})
			if err != nil {
				t.Fatal(err)
			}
			if want := "month,category,amount\n2026-05,Home," + tt.want + "\n"; got != want {
				t.Errorf("CSV returned\n%s\nwant\n%s", got, want)
			}
		})
	}
}

func TestCSVKeepsCategoryNames(t *testing.T) {
	categories := []string{
		`Food, drink`,
		`The "big" shop`,
		`"Quoted", with a comma`,
		`Lamps & <shades>`,
		`Back\slash`,
		`100% cotton`,
		`Épicerie fine`,
		`Household, garden and everything else`,
	}
	for _, category := range categories {
		t.Run(category, func(t *testing.T) {
			m := month(t, "2026-05", "1525", amount{category, "1200"}, amount{"Travel", "325"})
			text, err := report.CSV([]spending.Month{m})
			if err != nil {
				t.Fatal(err)
			}
			got, err := csv.NewReader(strings.NewReader(text)).ReadAll()
			if err != nil {
				t.Fatalf("read the CSV report: %v\n%s", err, text)
			}
			want := [][]string{
				{"month", "category", "amount"},
				{"2026-05", category, "12.00"},
				{"2026-05", "Travel", "3.25"},
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("rows of the CSV report are %q, want %q", got, want)
			}
		})
	}
}
