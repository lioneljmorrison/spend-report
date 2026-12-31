package report_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/lioneljmorrison/spend-report/internal/report"
)

const header = "Date,Description,Amount\n"

const csvHeader = "month,category,amount\n"

const rules = "Match,Category\ngreenway,Groceries\ncafe,Eating out\nbuses,Travel\npayroll,Income\n"

func build(t *testing.T, exportCSV, categoriesCSV string) *report.Report {
	t.Helper()
	rep, err := report.Build(strings.NewReader(exportCSV), strings.NewReader(categoriesCSV))
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	return rep
}

func sample(t *testing.T, parts ...string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(append([]string{"..", "..", "samples"}, parts...)...))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func buildSample(t *testing.T, name string) *report.Report {
	t.Helper()
	return build(t, sample(t, name, "export.csv"), sample(t, name, "categories.csv"))
}

// render returns what one of the Write methods writes.
func render(t *testing.T, write func(io.Writer) error) string {
	t.Helper()
	var b bytes.Buffer
	if err := write(&b); err != nil {
		t.Fatalf("writing the report: %v", err)
	}
	return b.String()
}

func checkOutput(t *testing.T, what string, write func(io.Writer) error, want string) {
	t.Helper()
	if got := render(t, write); got != want {
		t.Errorf("%s:\n got %q\nwant %q", what, got, want)
	}
}

// amountLine is a category or total line of the text report.
func amountLine(name, amount string) string {
	return fmt.Sprintf("  %-20s%12s\n", name, amount)
}

type jsonReport struct {
	Months []struct {
		Month string `json:"month"`
		Total string `json:"total"`
	} `json:"months"`
	Skipped []struct {
		Line   int    `json:"line"`
		Reason string `json:"reason"`
	} `json:"skipped"`
}

func decode(t *testing.T, rep *report.Report) jsonReport {
	t.Helper()
	var got jsonReport
	if err := json.Unmarshal([]byte(render(t, rep.WriteJSON)), &got); err != nil {
		t.Fatalf("the JSON report does not parse: %v", err)
	}
	return got
}

func TestReportSamples(t *testing.T) {
	for _, name := range []string{"one-month", "refunds", "bad-rows"} {
		t.Run(name, func(t *testing.T) {
			rep := buildSample(t, name)
			checkOutput(t, "text", rep.WriteText, sample(t, name, "report.txt"))
			checkOutput(t, "csv", rep.WriteCSV, sample(t, name, "report.csv"))
			checkOutput(t, "json", rep.WriteJSON, sample(t, name, "report.json"))
		})
	}
}

func TestReportListsSkippedRows(t *testing.T) {
	manyWant := "Skipped rows\n"
	for i := range 300 {
		manyWant += fmt.Sprintf("  line %d: bad date \"soon\"\n", i+2)
	}
	tests := []struct {
		name, rows, skipped, csv string
	}{
		{
			"none",
			"2026-05-01,Corner Cafe,-4.50\n\n2026-05-02,Corner Cafe,-1.00\n",
			"",
			"2026-05,Eating out,5.50\n",
		},
		{
			"every kind among good rows",
			"2026-05-01,Corner Cafe,-4.50\n" + // line 2
				"2026-05-32,Corner Cafe,-1.00\n" +
				"2026-05-02,\"Corner Cafe\nHigh Street\",-2.25\n" + // lines 4 and 5
				"2026-05-03,Corner Cafe,ten\n" +
				"2026-05-04,Corner Cafe\n" +
				"2026-05-05,\"Corner Cafe,-1.00\n" +
				"2026-05-06,Corner Cafe,-1.25\n" + // line 9
				"\r\r\n" + // a row with a stray return, not a blank line
				"\n" +
				"2026-05-07,Corner Cafe,-1.00,9.00\n",
			"Skipped rows\n" +
				"  line 3: bad date \"2026-05-32\"\n" +
				"  line 6: bad amount \"ten\"\n" +
				"  line 7: expected 3 columns, found 2\n" +
				"  line 8: bad quoting\n" +
				"  line 10: expected 3 columns, found 1\n" +
				"  line 12: expected 3 columns, found 4\n",
			"2026-05,Eating out,8.00\n",
		},
		{
			"a bad row that would be income",
			"2026-05-01,Acme Payroll,lots\n2026-05-02,Corner Cafe,-1.00\n",
			"Skipped rows\n  line 2: bad amount \"lots\"\n",
			"2026-05,Eating out,1.00\n",
		},
		{
			"the same bad row many times",
			strings.Repeat("soon,Corner Cafe,-1.00\n", 300) + "2026-05-02,Corner Cafe,-1.00\n",
			manyWant,
			"2026-05,Eating out,1.00\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rep := build(t, header+tt.rows, rules)
			checkOutput(t, "skipped", rep.WriteSkipped, tt.skipped)
			checkOutput(t, "csv", rep.WriteCSV, csvHeader+tt.csv)

			text := render(t, rep.WriteText)
			if tt.skipped == "" {
				if strings.Contains(text, "Skipped") {
					t.Errorf("text has a skipped section with nothing skipped: %q", text)
				}
			} else if !strings.HasSuffix(text, "\n\n"+tt.skipped) {
				t.Errorf("text:\n got %q\nwant it to end with a blank line and %q", text, tt.skipped)
			}

			fromJSON := ""
			for i, s := range decode(t, rep).Skipped {
				if i == 0 {
					fromJSON = "Skipped rows\n"
				}
				fromJSON += fmt.Sprintf("  line %d: %s\n", s.Line, s.Reason)
			}
			if fromJSON != tt.skipped {
				t.Errorf("skipped in json:\n got %q\nwant %q", fromJSON, tt.skipped)
			}
		})
	}
}

func TestReportWithoutMonths(t *testing.T) {
	const emptyJSON = "{\n  \"months\": [],\n  \"skipped\": []\n}\n"
	const skippedJSON = `{
  "months": [],
  "skipped": [
    {
      "line": 2,
      "reason": "bad date \"soon\""
    }
  ]
}
`
	const skippedText = "Spending report\n\nSkipped rows\n  line 2: bad date \"soon\"\n"
	tests := []struct {
		name, rows, text, json string
	}{
		{"no rows", "", "Spending report\n", emptyJSON},
		{"only income", "2026-05-01,Acme Payroll,2100.00\n", "Spending report\n", emptyJSON},
		{"only a bad row", "soon,Corner Cafe,-1.00\n", skippedText, skippedJSON},
		{"a bad row and income", "soon,Corner Cafe,-1.00\n2026-05-01,Acme Payroll,2100.00\n", skippedText, skippedJSON},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rep := build(t, header+tt.rows, rules)
			checkOutput(t, "text", rep.WriteText, tt.text)
			checkOutput(t, "json", rep.WriteJSON, tt.json)
			checkOutput(t, "csv", rep.WriteCSV, csvHeader)
		})
	}
}

func TestReportCategories(t *testing.T) {
	tests := []struct {
		name, rules, rows, want string
	}{
		{"first of two matching rules", "corner,Groceries\ncafe,Eating out\n", "2026-01-02,Corner Cafe,-4.50\n", "2026-01,Groceries,4.50\n"},
		{"the same rules the other way round", "cafe,Eating out\ncorner,Groceries\n", "2026-01-02,Corner Cafe,-4.50\n", "2026-01,Eating out,4.50\n"},
		{"income first", "payroll,Income\nacme,Work\n", "2026-01-02,Acme Payroll,-4.50\n2026-01-03,Acme Tools,-2.00\n", "2026-01,Work,2.00\n"},
		{"income second", "acme,Work\npayroll,Income\n", "2026-01-02,Acme Payroll,-4.50\n", "2026-01,Work,4.50\n"},
		{"capitals in the rule", "CAFE,Eating out\n", "2026-01-02,corner cafe,-4.50\n", "2026-01,Eating out,4.50\n"},
		{"capitals beyond ASCII", "CAF\u00c9,Eating out\n", "2026-01-02,Petit caf\u00e9,-4.50\n", "2026-01,Eating out,4.50\n"},
		{"inside a word", "eenwa,Groceries\n", "2026-01-02,Greenway Grocers,-4.50\n", "2026-01,Groceries,4.50\n"},
		{"no rules", "", "2026-01-02,Corner Cafe,-4.50\n2026-01-03,City Buses,-2.00\n", "2026-01,Other,6.50\n"},
		{"two rules for one category", "cafe,Eating out\nbakery,Eating out\n", "2026-01-02,Corner Cafe,-4.50\n2026-01-03,Hill Bakery,-2.00\n", "2026-01,Eating out,6.50\n"},
		{"a rule that names Other", "books,Other\n", "2026-01-02,Harbour Books,-4.50\n2026-01-03,City Buses,-2.00\n", "2026-01,Other,6.50\n"},
		{"comma in the name", "cafe,\"Food, drink\"\n", "2026-01-02,Corner Cafe,-4.50\n", "2026-01,\"Food, drink\",4.50\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rep := build(t, header+tt.rows, "Match,Category\n"+tt.rules)
			checkOutput(t, "csv", rep.WriteCSV, csvHeader+tt.want)
		})
	}
}

func TestReportAmounts(t *testing.T) {
	tests := []struct {
		name, rows, want, total string
	}{
		{
			"refund to zero stays listed",
			"2026-01-02,Corner Cafe,-4.50\n2026-01-03,Corner Cafe,4.50\n2026-01-04,City Buses,1.00\n",
			"2026-01,Eating out,0.00\n2026-01,Travel,-1.00\n",
			"-1.00",
		},
		{
			"refund lowers its own category",
			"2026-01-02,Corner Cafe,-4.50\n2026-01-03,Corner Cafe,1.25\n2026-01-04,City Buses,-1.00\n",
			"2026-01,Eating out,3.25\n2026-01,Travel,1.00\n",
			"4.25",
		},
		{
			"less than one below zero",
			"2026-01-02,Corner Cafe,0.50\n",
			"2026-01,Eating out,-0.50\n",
			"-0.50",
		},
		{
			"money taken back from income",
			"2026-01-02,Acme Payroll,-20.00\n2026-01-03,Corner Cafe,-0.05\n",
			"2026-01,Eating out,0.05\n",
			"0.05",
		},
		{
			"lowest amount an export can hold",
			"2026-01-02,Corner Cafe,-92233720368547758.08\n2026-01-03,City Buses,-0.01\n",
			"2026-01,Eating out,92233720368547758.08\n2026-01,Travel,0.01\n",
			"92233720368547758.09",
		},
		{
			"category past int64",
			"2026-01-02,Corner Cafe,-92233720368547758.07\n2026-01-03,Corner Cafe,-92233720368547758.07\n",
			"2026-01,Eating out,184467440737095516.14\n",
			"184467440737095516.14",
		},
		{
			"refunds past int64",
			"2026-01-02,Corner Cafe,92233720368547758.07\n2026-01-03,Corner Cafe,92233720368547758.07\n",
			"2026-01,Eating out,-184467440737095516.14\n",
			"-184467440737095516.14",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rep := build(t, header+tt.rows, rules)
			checkOutput(t, "csv", rep.WriteCSV, csvHeader+tt.want)
			months := decode(t, rep).Months
			if len(months) != 1 || months[0].Total != tt.total {
				t.Errorf("months in json: got %+v, want one with total %s", months, tt.total)
			}
		})
	}
}

func TestReportOrdersCategories(t *testing.T) {
	rep := build(t, header+
		"2026-01-02,City Buses,-20.00\n"+
		"2026-01-03,Harbour Books,-9.00\n"+
		"2026-01-04,Greenway Grocers,-100.00\n"+
		"2026-01-05,Corner Cafe,-20.00\n"+
		"2026-02-02,City Buses,5.00\n"+
		"2026-02-03,Harbour Books,1.00\n"+
		"2026-02-04,Greenway Grocers,1.00\n", rules)
	checkOutput(t, "csv", rep.WriteCSV, csvHeader+
		"2026-01,Groceries,100.00\n"+
		"2026-01,Eating out,20.00\n"+
		"2026-01,Travel,20.00\n"+
		"2026-01,Other,9.00\n"+
		"2026-02,Groceries,-1.00\n"+
		"2026-02,Other,-1.00\n"+
		"2026-02,Travel,-5.00\n")
}

func TestWriteTextMonths(t *testing.T) {
	tests := []struct {
		name, rows, want string
	}{
		{
			// All months has an order of its own, and ties there go by name.
			"across a new year",
			"2026-01-05,City Buses,-5.00\n" +
				"2026-01-06,Harbour Books,-3.00\n" +
				"2026-01-07,Corner Cafe,-3.00\n" +
				"2025-12-30,City Buses,-8.00\n" +
				"2025-12-31,Greenway Grocers,-10.00\n",
			"Spending report\n" +
				"\n2025-12\n" + amountLine("Groceries", "10.00") + amountLine("Travel", "8.00") + amountLine("Total", "18.00") +
				"\n2026-01\n" + amountLine("Travel", "5.00") + amountLine("Eating out", "3.00") + amountLine("Other", "3.00") + amountLine("Total", "11.00") +
				"\nAll months\n" + amountLine("Travel", "13.00") + amountLine("Groceries", "10.00") + amountLine("Eating out", "3.00") + amountLine("Other", "3.00") + amountLine("Total", "29.00"),
		},
		{
			"a month of income does not count",
			"2026-01-28,Acme Payroll,2100.00\n2026-02-02,Corner Cafe,-4.50\n",
			"Spending report\n" +
				"\n2026-02\n" + amountLine("Eating out", "4.50") + amountLine("Total", "4.50"),
		},
		{
			"a month of bad rows does not count",
			"2026-01-28,Corner Cafe,ten\n2026-02-02,Corner Cafe,-4.50\n",
			"Spending report\n" +
				"\n2026-02\n" + amountLine("Eating out", "4.50") + amountLine("Total", "4.50") +
				"\nSkipped rows\n  line 2: bad amount \"ten\"\n",
		},
		{
			"skipped rows before all months",
			"2026-02-03,Corner Cafe,-4.00\n" +
				"soon,City Buses,-2.00\n" +
				"2026-01-09,City Buses,-2.50\n" +
				"2026-01-10,City Buses,two\n",
			"Spending report\n" +
				"\n2026-01\n" + amountLine("Travel", "2.50") + amountLine("Total", "2.50") +
				"\n2026-02\n" + amountLine("Eating out", "4.00") + amountLine("Total", "4.00") +
				"\nSkipped rows\n  line 3: bad date \"soon\"\n  line 5: bad amount \"two\"\n" +
				"\nAll months\n" + amountLine("Eating out", "4.00") + amountLine("Travel", "2.50") + amountLine("Total", "6.50"),
		},
		{
			"all months past int64",
			"2026-01-02,Corner Cafe,-92233720368547758.08\n2026-02-02,Corner Cafe,-92233720368547758.08\n",
			"Spending report\n" +
				"\n2026-01\n" + amountLine("Eating out", "92233720368547758.08") + amountLine("Total", "92233720368547758.08") +
				"\n2026-02\n" + amountLine("Eating out", "92233720368547758.08") + amountLine("Total", "92233720368547758.08") +
				"\nAll months\n" + amountLine("Eating out", "184467440737095516.16") + amountLine("Total", "184467440737095516.16"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkOutput(t, "text", build(t, header+tt.rows, rules).WriteText, tt.want)
		})
	}
}

func TestWriteTextNameWidth(t *testing.T) {
	rep := build(t,
		header+"2026-01-02,Corner Cafe,-4.50\n2026-01-03,Greenway Grocers,-5.00\n",
		"Match,Category\ncafe,Caf\u00e9 d\u00e9jeuner\ngreenway,Groceries and household things\n")
	checkOutput(t, "text", rep.WriteText, "Spending report\n\n2026-01\n"+
		"  Groceries and household things"+strings.Repeat(" ", 8)+"5.00\n"+
		"  Caf\u00e9 d\u00e9jeuner"+strings.Repeat(" ", 15)+"4.50\n"+
		amountLine("Total", "9.50"))
}

func TestBuildRefusesFileThatIsNotAnExport(t *testing.T) {
	tests := []struct {
		name, input string
	}{
		{"empty", ""},
		{"no header", "2026-05-01,Corner Cafe,-4.50\n"},
		{"column missing", "Date,Description\n2026-05-01,Corner Cafe\n"},
		{"the categories file", rules},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rep, err := report.Build(strings.NewReader(tt.input), strings.NewReader(rules))
			if err == nil {
				t.Fatal("no error")
			}
			if rep != nil {
				t.Errorf("with an error, got %+v, want nil", rep)
			}
		})
	}
}

func TestBuildRefusesBadCategories(t *testing.T) {
	tests := []struct {
		name, input string
	}{
		{"empty", ""},
		{"no header", "cafe,Eating out\n"},
		{"header the other way round", "Category,Match\nEating out,cafe\n"},
		{"extra column", "Match,Category,Note\ncafe,Eating out,lunch\n"},
		{"the export", header + "2026-05-01,Corner Cafe,-4.50\n"},
		{"one column in a rule", "Match,Category\ngreenway,Groceries\ncafe\n"},
		{"three columns in a rule", "Match,Category\ngreenway,Groceries\ncafe,Eating out,lunch\n"},
		{"quote never closed", "Match,Category\ngreenway,Groceries\n\"cafe,Eating out\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rep, err := report.Build(strings.NewReader(header+"2026-05-01,Corner Cafe,-4.50\n"), strings.NewReader(tt.input))
			if err == nil {
				t.Fatal("no error")
			}
			if !strings.HasPrefix(err.Error(), "categories: ") {
				t.Errorf("error is %q, want it to start with %q", err, "categories: ")
			}
			if rep != nil {
				t.Errorf("with an error, got %+v, want nil", rep)
			}
		})
	}
}

// Half a file must not become a report that looks whole.
func TestBuildReportsFailedRead(t *testing.T) {
	broken := errors.New("disk unplugged")
	cut := func(before string) io.Reader {
		return io.MultiReader(strings.NewReader(before), iotest.ErrReader(broken))
	}
	rows := header + "2026-05-01,Corner Cafe,-4.50\n"
	tests := []struct {
		name               string
		export, categories io.Reader
	}{
		{"export at the start", cut(""), strings.NewReader(rules)},
		{"export after a row", cut(rows), strings.NewReader(rules)},
		{"categories at the start", strings.NewReader(rows), cut("")},
		{"categories after the header", strings.NewReader(rows), cut("Match,Category\n")},
		{"categories after a rule", strings.NewReader(rows), cut(rules)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rep, err := report.Build(tt.export, tt.categories)
			if !errors.Is(err, broken) {
				t.Fatalf("error is %v, want one that wraps %q", err, broken)
			}
			if rep != nil {
				t.Errorf("with an error, got %+v, want nil", rep)
			}
		})
	}
}

var errFull = errors.New("disk full")

// fullWriter takes left bytes and then fails.
type fullWriter struct {
	left int
}

func (w *fullWriter) Write(p []byte) (int, error) {
	if len(p) <= w.left {
		w.left -= len(p)
		return len(p), nil
	}
	n := w.left
	w.left = 0
	return n, errFull
}

func TestWritesReportFailure(t *testing.T) {
	rep := buildSample(t, "bad-rows")
	tests := []struct {
		name  string
		write func(io.Writer) error
	}{
		{"text", rep.WriteText},
		{"skipped", rep.WriteSkipped},
		{"csv", rep.WriteCSV},
		{"json", rep.WriteJSON},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			size := len(render(t, tt.write))
			for room := range size {
				if err := tt.write(&fullWriter{left: room}); !errors.Is(err, errFull) {
					t.Fatalf("with room for %d of %d bytes, error is %v, want one that wraps %q", room, size, err, errFull)
				}
			}
		})
	}
}
