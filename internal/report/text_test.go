package report_test

import (
	"math/big"
	"slices"
	"strings"
	"testing"

	"github.com/lioneljmorrison/spend-report/internal/bankexport"
	"github.com/lioneljmorrison/spend-report/internal/report"
	"github.com/lioneljmorrison/spend-report/internal/spending"
)

type amount struct {
	category string
	cents    string
}

func bigCents(t *testing.T, s string) *big.Int {
	t.Helper()
	cents, ok := new(big.Int).SetString(s, 10)
	if !ok {
		t.Fatalf("bad cents %q in test", s)
	}
	return cents
}

func month(t *testing.T, name, total string, amounts ...amount) spending.Month {
	t.Helper()
	m := spending.Month{Month: name, TotalCents: bigCents(t, total)}
	for _, a := range amounts {
		m.Categories = append(m.Categories, spending.CategoryAmount{
			Category:    a.category,
			AmountCents: bigCents(t, a.cents),
		})
	}
	return m
}

// withoutAllMonths removes the section that adds up all months, which these
// tests say nothing about, wherever it is in the report.
func withoutAllMonths(text string) string {
	before, section, found := strings.Cut(text, "\nAll months\n")
	if !found {
		return text
	}
	_, after, found := strings.Cut(section, "\n\n")
	if !found {
		return before
	}
	return before + "\n" + after
}

func TestTextSections(t *testing.T) {
	april := month(t, "2026-04", "1525", amount{"Groceries", "1200"}, amount{"Eating out", "325"})
	june := month(t, "2026-06", "-4450", amount{"Other", "1550"}, amount{"Home", "-6000"})
	const aprilText = "2026-04\n" +
		"  Groceries                  12.00\n" +
		"  Eating out                  3.25\n" +
		"  Total                      15.25\n"
	const juneText = "2026-06\n" +
		"  Other                      15.50\n" +
		"  Home                      -60.00\n" +
		"  Total                     -44.50\n"
	skipped := []bankexport.Skipped{
		{Line: 3, Reason: `bad date "2026-04-31"`},
		{Line: 6, Reason: "expected 3 columns, found 2"},
	}
	const skippedText = "Skipped rows\n" +
		"  line 3: bad date \"2026-04-31\"\n" +
		"  line 6: expected 3 columns, found 2\n"

	tests := []struct {
		name    string
		months  []spending.Month
		skipped []bankexport.Skipped
		want    string
	}{
		{"one month", []spending.Month{april}, nil, "Spending report\n\n" + aprilText},
		{"two months", []spending.Month{april, june}, nil, "Spending report\n\n" + aprilText + "\n" + juneText},
		{"one month and skipped rows", []spending.Month{april}, skipped, "Spending report\n\n" + aprilText + "\n" + skippedText},
		{"two months and skipped rows", []spending.Month{april, june}, skipped, "Spending report\n\n" + aprilText + "\n" + juneText + "\n" + skippedText},
		{"only skipped rows", nil, skipped, "Spending report\n\n" + skippedText},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := withoutAllMonths(report.Text(tt.months, tt.skipped)); got != tt.want {
				t.Errorf("Text returned\n%s\nwant\n%s", got, tt.want)
			}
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
		{"-5", "       -0.05"},
		{"50", "        0.50"},
		{"-50", "       -0.50"},
		{"100", "        1.00"},
		{"-100", "       -1.00"},
		{"-6001", "      -60.01"},
		{"120450", "     1204.50"},
		{"12345678901", "123456789.01"},
		{"-1234567890", "-12345678.90"},
	}
	for _, tt := range tests {
		t.Run(tt.cents, func(t *testing.T) {
			m := month(t, "2026-05", tt.cents, amount{"Home", tt.cents})
			want := "Spending report\n\n2026-05\n" +
				"  Home" + strings.Repeat(" ", 16) + tt.want + "\n" +
				"  Total" + strings.Repeat(" ", 15) + tt.want + "\n"
			if got := report.Text([]spending.Month{m}, nil); got != want {
				t.Errorf("Text returned\n%s\nwant\n%s", got, want)
			}
		})
	}
}

func TestTextAmountsAreExact(t *testing.T) {
	tests := []struct {
		name  string
		cents string
		want  string
	}{
		{"more digits than a float64 holds", "9007199254740993", "90071992547409.93"},
		{"larger than an int64", "9223372036854775808", "92233720368547758.08"},
		{"far below zero", "-18446744073709551617", "-184467440737095516.17"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := month(t, "2026-05", tt.cents, amount{"Home", tt.cents})
			got := strings.Fields(report.Text([]spending.Month{m}, nil))
			want := []string{"Spending", "report", "2026-05", "Home", tt.want, "Total", tt.want}
			if !slices.Equal(got, want) {
				t.Errorf("words of the report are %q, want %q", got, want)
			}
		})
	}
}

func TestTextCategoryNamesFill20Characters(t *testing.T) {
	tests := []struct {
		category string
		spaces   int
	}{
		{"Fun", 17},
		{"Household and garden", 0},
		{"Cafés", 15},
		{"Épicerie fine", 7},
		{"100% cotton", 9},
	}
	for _, tt := range tests {
		t.Run(tt.category, func(t *testing.T) {
			m := month(t, "2026-05", "1200", amount{tt.category, "1200"})
			want := "Spending report\n\n2026-05\n" +
				"  " + tt.category + strings.Repeat(" ", tt.spaces) + "       12.00\n" +
				"  Total                      12.00\n"
			if got := report.Text([]spending.Month{m}, nil); got != want {
				t.Errorf("Text returned\n%s\nwant\n%s", got, want)
			}
		})
	}
}

func TestTextPrintsSkipReasonsUnchanged(t *testing.T) {
	reasons := []string{
		`bad amount "1,204.50"`,
		`bad amount "5" off"`,
		`bad amount "50%d"`,
		`bad date "2026\04\n1"`,
		`bad amount "£3.25"`,
	}
	for _, reason := range reasons {
		t.Run(reason, func(t *testing.T) {
			m := month(t, "2026-05", "1200", amount{"Home", "1200"})
			got := report.Text([]spending.Month{m}, []bankexport.Skipped{{Line: 14, Reason: reason}})
			want := "Spending report\n\n2026-05\n" +
				"  Home                       12.00\n" +
				"  Total                      12.00\n" +
				"\nSkipped rows\n  line 14: " + reason + "\n"
			if got != want {
				t.Errorf("Text returned\n%s\nwant\n%s", got, want)
			}
		})
	}
}
