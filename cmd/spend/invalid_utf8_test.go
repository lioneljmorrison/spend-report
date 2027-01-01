package main_test

import (
	"bytes"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// spendOutput runs the command, which must succeed, and returns its standard output.
func spendOutput(t *testing.T, spend string, args ...string) string {
	t.Helper()
	var stdout bytes.Buffer
	stderr, status := runSpend(t, spend, &stdout, args...)
	if status != 0 {
		t.Fatalf("spend %q: exit status %d, want 0; standard error:\n%s", args, status, stderr)
	}
	return stdout.String()
}

// hasRow reports whether out has a line for the category name whose only other
// text is the amount, whatever the spaces between them.
func hasRow(out, name, amount string) bool {
	for _, line := range strings.Split(out, "\n") {
		if rest, ok := strings.CutPrefix(line, "  "+name); ok && strings.TrimSpace(rest) == amount {
			return true
		}
	}
	return false
}

// TestSpendInvalidCategoryNames gives exports whose categories are not valid
// UTF-8. Text and CSV reports write the names as they are. JSON refuses a
// report that has an invalid name in it, names that category and prints
// nothing; otherwise it prints the same report as cafeReports.
func TestSpendInvalidCategoryNames(t *testing.T) {
	spend := buildSpend(t)
	tests := []struct {
		name    string
		rules   string
		rows    string
		text    [][2]string // the category and amount of each row of the text report
		csv     string
		invalid []string // the JSON error names one of these; nil when JSON prints cafeReports
	}{
		{
			name:    "two names that differ in one invalid byte",
			rules:   "cafe,Caf\xe9\nbooks,Caf\xe8\n",
			rows:    "2026-05-02,Corner Cafe,-3.25\n2026-05-03,Harbour Books,-1.00\n",
			text:    [][2]string{{"Caf\xe9", "3.25"}, {"Caf\xe8", "1.00"}, {"Total", "4.25"}},
			csv:     "month,category,amount\n2026-05,Caf\xe9,3.25\n2026-05,Caf\xe8,1.00\n",
			invalid: []string{"Caf\xe9", "Caf\xe8"},
		},
		{
			name:    "refunded to zero beside a valid name",
			rules:   "cafe,Eating out\ngreenway,M\xfcller\n",
			rows:    "2026-05-02,Corner Cafe,-3.25\n2026-05-03,Greenway Grocers,-12.00\n2026-05-09,Greenway Grocers,12.00\n",
			text:    [][2]string{{"Eating out", "3.25"}, {"M\xfcller", "0.00"}, {"Total", "3.25"}},
			csv:     "month,category,amount\n2026-05,Eating out,3.25\n2026-05,M\xfcller,0.00\n",
			invalid: []string{"M\xfcller"},
		},
		{
			name:    "name in a later month",
			rules:   "cafe,Eating out\nbooks,Caf\xe9\n",
			rows:    "2026-05-02,Corner Cafe,-3.25\n2026-06-03,Harbour Books,-1.00\n",
			text:    [][2]string{{"Eating out", "3.25"}, {"Caf\xe9", "1.00"}},
			csv:     "month,category,amount\n2026-05,Eating out,3.25\n2026-06,Caf\xe9,1.00\n",
			invalid: []string{"Caf\xe9"},
		},
		{
			name:  "invalid rule that no transaction uses",
			rules: "cafe,Eating out\nbuses,Trav\xe9l\n",
			rows:  "2026-05-02,Corner Cafe,-3.25\n",
			text:  [][2]string{{"Eating out", "3.25"}, {"Total", "3.25"}},
			csv:   "month,category,amount\n2026-05,Eating out,3.25\n",
		},
		{
			name:  "earlier rule matches first",
			rules: "cafe,Eating out\ncorner,Caf\xe9\n",
			rows:  "2026-05-02,Corner Cafe,-3.25\n",
			text:  [][2]string{{"Eating out", "3.25"}, {"Total", "3.25"}},
			csv:   "month,category,amount\n2026-05,Eating out,3.25\n",
		},
		{
			name:  "only in a month that is left out",
			rules: "cafe,Eating out\nbooks,Caf\xe9\n",
			rows:  "2026-05-02,Corner Cafe,-3.25\n2026-06-03,Harbour Books,0.00\n",
			text:  [][2]string{{"Eating out", "3.25"}, {"Total", "3.25"}},
			csv:   "month,category,amount\n2026-05,Eating out,3.25\n",
		},
		{
			name:  "only in the match",
			rules: "caf\xe9,Eating out\n",
			rows:  "2026-05-02,Corner Caf\xe9,-3.25\n",
			text:  [][2]string{{"Eating out", "3.25"}, {"Total", "3.25"}},
			csv:   "month,category,amount\n2026-05,Eating out,3.25\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			categories := writeFile(t, dir, "categories.csv", "Match,Category\n"+tt.rules)
			exportFile := writeFile(t, dir, "export.csv", "Date,Description,Amount\n"+tt.rows)

			text := spendOutput(t, spend, "-categories", categories, exportFile)
			for _, row := range tt.text {
				if !hasRow(text, row[0], row[1]) {
					t.Errorf("text report:\n%s\nwant a row for %q with amount %s", text, row[0], row[1])
				}
			}
			checkPrints(t, spend, tt.csv, "-categories", categories, "-format", "csv", exportFile)

			if tt.invalid == nil {
				checkPrints(t, spend, cafeReports["json"], "-categories", categories, "-format", "json", exportFile)
				return
			}
			var stdout bytes.Buffer
			stderr, status := runSpend(t, spend, &stdout, "-categories", categories, "-format", "json", exportFile)
			if status != 1 {
				t.Errorf("exit status %d, want 1", status)
			}
			named := slices.ContainsFunc(tt.invalid, func(name string) bool {
				return stderr == "spend: report: category "+strconv.Quote(name)+" is not valid UTF-8\n"
			})
			if !named {
				t.Errorf("standard error:\n%s\nwant it to name one of %q", stderr, tt.invalid)
			}
			if stdout.Len() != 0 {
				t.Errorf("standard output:\n%s\nwant nothing", stdout.String())
			}
		})
	}
}
