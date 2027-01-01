package report_test

import (
	"bytes"
	"encoding/json"
	"strconv"
	"testing"
	"time"

	"github.com/lioneljmorrison/spend-report/export"
	"github.com/lioneljmorrison/spend-report/report"
	"github.com/lioneljmorrison/spend-report/spending"
)

// TestJSONRefusesInvalidCategoryNames checks that the error names the invalid
// category, wherever it is, and that nothing is written. In the last case the
// valid names beside it are not ASCII, and one is a replacement character, so a
// check that refuses them names the wrong category.
func TestJSONRefusesInvalidCategoryNames(t *testing.T) {
	tests := []struct {
		name     string
		category string
		months   []spending.Month
	}{
		{
			"only category",
			"Caf\xe9",
			[]spending.Month{
				month(2026, time.May, 325, spent("Caf\xe9", 325)),
			},
		},
		{
			"only the byte, after a valid name",
			"\xff",
			[]spending.Month{
				month(2026, time.May, 1525, spent("Groceries", 1200), spent("\xff", 325)),
			},
		},
		{
			"cut off character in a later month",
			"Travel \xe2\x82",
			[]spending.Month{
				month(2026, time.May, 1200, spent("Groceries", 1200)),
				month(2026, time.June, 325, spent("Travel \xe2\x82", 325)),
			},
		},
		{
			"encoded surrogate in a category at zero",
			"Home \xed\xa0\x80",
			[]spending.Month{
				month(2026, time.May, 1200, spent("Groceries", 1200), spent("Home \xed\xa0\x80", 0)),
			},
		},
		{
			"beside a real replacement character",
			"Caf\uFFFD \xe9",
			[]spending.Month{
				month(2026, time.May, 325, spent("Caf\uFFFD \xe9", 325)),
			},
		},
		{
			"beside valid names that are not ASCII",
			"\xe9",
			[]spending.Month{
				month(2026, time.May, 2000, spent("Café", 1000), spent("Caf\uFFFD", 500), spent("Fun \U0001F600", 300), spent("\xe9", 200)),
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got bytes.Buffer
			err := report.JSON(&got, tt.months, nil)
			want := "report: category " + strconv.Quote(tt.category) + " is not valid UTF-8"
			if err == nil {
				t.Errorf("JSON accepted the category %q", tt.category)
			} else if err.Error() != want {
				t.Errorf("JSON error = %q, want %q", err, want)
			}
			if got.Len() != 0 {
				t.Errorf("JSON wrote:\n%s\nwant nothing", got.String())
			}
		})
	}
}

// TestJSONKeepsValidCategoryNames checks that names which are valid UTF-8 are
// written as they are, including a real replacement character and characters
// outside ASCII.
func TestJSONKeepsValidCategoryNames(t *testing.T) {
	names := []string{"Caf\uFFFD", "Café", "Fun \U0001F600", "\uFFFD"}
	months := []spending.Month{month(2026, time.May, 1000,
		spent(names[0], 100), spent(names[1], 200), spent(names[2], 300), spent(names[3], 400))}

	var got jsonReport
	if err := json.Unmarshal([]byte(writeJSON(t, months, nil)), &got); err != nil {
		t.Fatalf("read the JSON report: %v", err)
	}
	if len(got.Months) != 1 || len(got.Months[0].Categories) != len(names) {
		t.Fatalf("JSON report: got %+v, want one month with %d categories", got, len(names))
	}
	for i, c := range got.Months[0].Categories {
		if c.Category != names[i] {
			t.Errorf("JSON category %d: got %q, want %q", i, c.Category, names[i])
		}
	}
}

// TestJSONChecksOnlyCategoryNames gives a skipped row whose reason is not valid
// UTF-8. Only category names are checked, so the report is still written.
func TestJSONChecksOnlyCategoryNames(t *testing.T) {
	months := []spending.Month{month(2026, time.May, 325, spent("Eating out", 325))}
	skipped := []export.Skipped{{Line: 4, Reason: "bad text \xe9"}}

	var got jsonReport
	if err := json.Unmarshal([]byte(writeJSON(t, months, skipped)), &got); err != nil {
		t.Fatalf("read the JSON report: %v", err)
	}
	if len(got.Months) != 1 || len(got.Months[0].Categories) != 1 || len(got.Skipped) != 1 {
		t.Fatalf("JSON report: got %+v, want one month with one category and one skipped row", got)
	}
	if c := got.Months[0].Categories[0].Category; c != "Eating out" {
		t.Errorf("JSON category: got %q, want %q", c, "Eating out")
	}
}
