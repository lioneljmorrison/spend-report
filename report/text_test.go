package report_test

import (
	"math/big"
	"strings"
	"testing"

	"github.com/lioneljmorrison/spend-report/bank"
	"github.com/lioneljmorrison/spend-report/report"
	"github.com/lioneljmorrison/spend-report/spending"
)

// line is a category with its amount in cents.
type line struct {
	name, cents string
}

func TestTextPrintsMonths(t *testing.T) {
	january := month(t, "2028-01", "8975", line{"Groceries", "8525"}, line{"Eating out", "450"})
	march := month(t, "2028-03", "-6000", line{"Home", "-6000"})
	januaryText := "\n2028-01\n" +
		"  Groceries                  85.25\n" +
		"  Eating out                  4.50\n" +
		"  Total                      89.75\n"
	marchText := "\n2028-03\n" +
		"  Home                      -60.00\n" +
		"  Total                     -60.00\n"
	allMonthsText := "\nAll months\n" +
		"  Groceries                  85.25\n" +
		"  Eating out                  4.50\n" +
		"  Home                      -60.00\n" +
		"  Total                      29.75\n"

	tests := []struct {
		name   string
		months []spending.Month
		want   string
	}{
		{"no months", nil, "Spending report\n"},
		{"one month", []spending.Month{january}, "Spending report\n" + januaryText},
		{"several months", []spending.Month{january, march}, "Spending report\n" + januaryText + marchText + allMonthsText},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkText(t, tt.months, nil, tt.want)
		})
	}
}

func TestTextAlignsAmounts(t *testing.T) {
	tests := []struct {
		cents string
		want  string
	}{
		{"0", "        0.00"},
		{"5", "        0.05"},
		{"50", "        0.50"},
		{"100", "        1.00"},
		{"-5", "       -0.05"},
		{"-60", "       -0.60"},
		{"-6000", "      -60.00"},
		{"-6001", "      -60.01"},
		{"123456789", "  1234567.89"},
		{"99999999999", "999999999.99"},
		{"-1234567890", "-12345678.90"},
	}
	for _, tt := range tests {
		t.Run(tt.cents, func(t *testing.T) {
			months := []spending.Month{month(t, "2028-01", tt.cents, line{"Travel", tt.cents})}
			checkText(t, months, nil, "Spending report\n\n2028-01\n"+
				"  Travel"+strings.Repeat(" ", 14)+tt.want+"\n"+
				"  Total"+strings.Repeat(" ", 15)+tt.want+"\n")
		})
	}
}

func TestTextKeepsLargeAmountsExact(t *testing.T) {
	tests := []struct {
		name  string
		cents string
		want  string
	}{
		{"more digits than a float64 holds", "9007199254740993", "90071992547409.93"},
		{"larger than an int64", "9223372036854775809", "92233720368547758.09"},
		{"refund larger than an int64", "-9223372036854775809", "-92233720368547758.09"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			months := []spending.Month{month(t, "2028-01", tt.cents, line{"Travel", tt.cents})}
			got := report.Text(months, nil)
			if n := strings.Count(got, tt.want+"\n"); n != 2 {
				t.Errorf("report has %s at the end of %d lines, want the category and the total:\n%s", tt.want, n, got)
			}
		})
	}
}

func TestTextFillsNamesToTwentyCharacters(t *testing.T) {
	tests := []struct {
		name   string
		spaces int // after the name, up to 20 characters
	}{
		{"Pub", 17},
		{"Food & drink", 8},
		{"Books and magazines", 1},
		{"Presents and parties", 0},
		{"Cafés", 15},
		{"Öl und Wärme", 8},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			months := []spending.Month{month(t, "2028-01", "1234567", line{tt.name, "1234567"})}
			checkText(t, months, nil, "Spending report\n\n2028-01\n"+
				"  "+tt.name+strings.Repeat(" ", tt.spaces)+"    12345.67\n"+
				"  Total"+strings.Repeat(" ", 15)+"    12345.67\n")
		})
	}
}

func TestTextPrintsSkippedRows(t *testing.T) {
	january := month(t, "2028-01", "450", line{"Eating out", "450"})
	januaryText := "\n2028-01\n" +
		"  Eating out                  4.50\n" +
		"  Total                       4.50\n"
	tests := []struct {
		name    string
		months  []spending.Month
		skipped []bank.SkippedRow
		want    string
	}{
		{
			"one row after a month",
			[]spending.Month{january},
			[]bank.SkippedRow{{Line: 3, Reason: `bad date "2028-04-31"`}},
			januaryText + "\nSkipped rows\n  line 3: bad date \"2028-04-31\"\n",
		},
		{
			"several rows after a month",
			[]spending.Month{january},
			[]bank.SkippedRow{
				{Line: 2, Reason: `bad amount "1,204.50"`},
				{Line: 10, Reason: "expected 3 columns, found 2"},
				{Line: 12345, Reason: `bad amount ""`},
			},
			januaryText + "\nSkipped rows\n" +
				"  line 2: bad amount \"1,204.50\"\n" +
				"  line 10: expected 3 columns, found 2\n" +
				"  line 12345: bad amount \"\"\n",
		},
		{
			"no months",
			nil,
			[]bank.SkippedRow{{Line: 2, Reason: "expected 3 columns, found 4"}},
			"\nSkipped rows\n  line 2: expected 3 columns, found 4\n",
		},
		{
			"values with special characters",
			nil,
			[]bank.SkippedRow{
				{Line: 2, Reason: `bad amount "5%d"`},
				{Line: 3, Reason: `bad date "2028\04\01"`},
				{Line: 4, Reason: `bad amount "£5"`},
			},
			"\nSkipped rows\n" +
				"  line 2: bad amount \"5%d\"\n" +
				"  line 3: bad date \"2028\\04\\01\"\n" +
				"  line 4: bad amount \"£5\"\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkText(t, tt.months, tt.skipped, "Spending report\n"+tt.want)
		})
	}
}

func month(t *testing.T, name, total string, lines ...line) spending.Month {
	t.Helper()
	m := spending.Month{Month: name, TotalCents: amount(t, total)}
	for _, l := range lines {
		m.Categories = append(m.Categories, spending.Category{Name: l.name, AmountCents: amount(t, l.cents)})
	}
	return m
}

func amount(t *testing.T, cents string) *big.Int {
	t.Helper()
	n, ok := new(big.Int).SetString(cents, 10)
	if !ok {
		t.Fatalf("bad cents %q", cents)
	}
	return n
}

func checkText(t *testing.T, months []spending.Month, skipped []bank.SkippedRow, want string) {
	t.Helper()
	if got := report.Text(months, skipped); got != want {
		t.Errorf("report is\n%q\nwant\n%q", got, want)
	}
}
