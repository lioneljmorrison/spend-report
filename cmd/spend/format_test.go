package main_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// cafeReports is the report in each format for an export with one row, 3.25
// spent on Eating out in May 2026.
var cafeReports = map[string]string{
	"csv": "month,category,amount\n2026-05,Eating out,3.25\n",
	"json": `{
  "months": [
    {
      "month": "2026-05",
      "categories": [
        {
          "category": "Eating out",
          "amount": "3.25"
        }
      ],
      "total": "3.25"
    }
  ],
  "skipped": []
}
`,
}

func TestSpendFormatSamples(t *testing.T) {
	spend := buildSpend(t)
	for _, sample := range []string{"one-month", "refunds", "bad-rows"} {
		for _, format := range []string{"csv", "json"} {
			t.Run(sample+" "+format, func(t *testing.T) {
				dir := filepath.Join("..", "..", "samples", sample)
				want, err := os.ReadFile(filepath.Join(dir, "report."+format))
				if err != nil {
					t.Fatal(err)
				}
				checkPrints(t, spend, string(want),
					"-categories", filepath.Join(dir, "categories.csv"),
					"-format", format,
					filepath.Join(dir, "export.csv"))
			})
		}
	}
}

func TestSpendFormatPrintsReport(t *testing.T) {
	spend := buildSpend(t)
	tests := []struct {
		name     string
		rows     string
		wantCSV  string
		wantJSON string
	}{
		{
			name: "category refunded to zero beside Income",
			rows: "2026-05-02,Corner Cafe,-3.25\n" +
				"2026-05-03,Greenway Grocers,-12.00\n" +
				"2026-05-09,Greenway Grocers,12.00\n" +
				"2026-05-28,Acme Payroll,2100.00\n",
			wantCSV: "month,category,amount\n2026-05,Eating out,3.25\n2026-05,Groceries,0.00\n",
			wantJSON: `{
  "months": [
    {
      "month": "2026-05",
      "categories": [
        {
          "category": "Eating out",
          "amount": "3.25"
        },
        {
          "category": "Groceries",
          "amount": "0.00"
        }
      ],
      "total": "3.25"
    }
  ],
  "skipped": []
}
`,
		},
		{
			name:    "every row skipped",
			rows:    "2026-02-30,Corner Cafe,-3.00\n2026-03-01,Corner Cafe\n",
			wantCSV: "month,category,amount\n",
			wantJSON: `{
  "months": [],
  "skipped": [
    {
      "line": 2,
      "reason": "bad date \"2026-02-30\""
    },
    {
      "line": 3,
      "reason": "expected 3 columns, found 2"
    }
  ]
}
`,
		},
		{
			name:    "only Income",
			rows:    "2026-05-28,Acme Payroll,2100.00\n",
			wantCSV: "month,category,amount\n",
			wantJSON: `{
  "months": [],
  "skipped": []
}
`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			categories := writeFile(t, dir, "categories.csv",
				"Match,Category\ncafe,Eating out\ngreenway,Groceries\npayroll,Income\n")
			exportFile := writeFile(t, dir, "export.csv", "Date,Description,Amount\n"+tt.rows)
			t.Run("csv", func(t *testing.T) {
				checkPrints(t, spend, tt.wantCSV, "-categories", categories, "-format", "csv", exportFile)
			})
			t.Run("json", func(t *testing.T) {
				checkPrints(t, spend, tt.wantJSON, "-categories", categories, "-format", "json", exportFile)
			})
		})
	}
}

// TestSpendFormatRefuses checks that nothing of a report, such as the CSV
// header, is printed when an input is refused.
func TestSpendFormatRefuses(t *testing.T) {
	spend := buildSpend(t)
	dir := t.TempDir()
	categories := writeFile(t, dir, "categories.csv", "Match,Category\ncafe,Eating out\n")
	exportFile := writeFile(t, dir, "export.csv", "Date,Description,Amount\n2026-05-02,Corner Cafe,-3.25\n")
	badCategories := writeFile(t, dir, "bad-categories.csv", "Match,Category\ncafe,Eating out\nbuses\n")
	badExport := writeFile(t, dir, "bad-export.csv", "Date,Description\n2026-05-02,Corner Cafe\n")

	for format, want := range cafeReports {
		t.Run(format, func(t *testing.T) {
			// The same files are fine when nothing is wrong, so each refusal
			// below is for the one thing that its case changes.
			checkPrints(t, spend, want, "-categories", categories, "-format", format, exportFile)

			tests := []struct {
				name string
				args []string
			}{
				{"no export", []string{"-categories", categories, "-format", format}},
				{"categories cannot be read", []string{"-categories", badCategories, "-format", format, exportFile}},
				{"export cannot be read", []string{"-categories", categories, "-format", format, badExport}},
			}
			for _, tt := range tests {
				t.Run(tt.name, func(t *testing.T) {
					var stdout bytes.Buffer
					stderr, status := runSpend(t, spend, &stdout, tt.args...)
					checkFails(t, stderr, status)
					if stdout.Len() != 0 {
						t.Errorf("standard output:\n%s\nwant nothing", stdout.String())
					}
				})
			}
		})
	}
}

// TestSpendFormatFailsWhenReportIsNotWritten gives the command a standard
// output that is open only for reading.
func TestSpendFormatFailsWhenReportIsNotWritten(t *testing.T) {
	spend := buildSpend(t)
	dir := t.TempDir()
	categories := writeFile(t, dir, "categories.csv", "Match,Category\ncafe,Eating out\n")
	exportFile := writeFile(t, dir, "export.csv", "Date,Description,Amount\n2026-05-02,Corner Cafe,-3.25\n")
	output := writeFile(t, dir, "output.txt", "")

	for format, want := range cafeReports {
		t.Run(format, func(t *testing.T) {
			checkPrints(t, spend, want, "-categories", categories, "-format", format, exportFile)

			readOnly, err := os.Open(output)
			if err != nil {
				t.Fatal(err)
			}
			defer readOnly.Close()
			stderr, status := runSpend(t, spend, readOnly, "-categories", categories, "-format", format, exportFile)
			checkFails(t, stderr, status)
		})
	}
}

func TestSpendUsageNamesFormats(t *testing.T) {
	spend := buildSpend(t)
	var stdout bytes.Buffer
	stderr, _ := runSpend(t, spend, &stdout, "-h")
	for _, want := range []string{
		"Usage: spend -categories categories.csv [-format text|csv|json] export.csv\n",
		"report format (text, csv or json)",
	} {
		if !strings.Contains(stderr, want) {
			t.Errorf("usage:\n%s\nwant it to have:\n%s", stderr, want)
		}
	}
}

// TestSpendChecksFormatBeforeFiles names files that are not there. Only a
// format that the command knows gets as far as opening them.
func TestSpendChecksFormatBeforeFiles(t *testing.T) {
	spend := buildSpend(t)
	dir := t.TempDir()
	categories := writeFile(t, dir, "categories.csv", "Match,Category\ncafe,Eating out\n")
	exportFile := writeFile(t, dir, "export.csv", "Date,Description,Amount\n2026-05-02,Corner Cafe,-3.25\n")
	missing := filepath.Join(dir, "missing.csv")

	files := []struct {
		name       string
		categories string
		exportFile string
	}{
		{"categories file is not there", missing, exportFile},
		{"export is not there", categories, missing},
	}
	formats := []struct {
		format  string
		want    string
		wantNot string
	}{
		{"csv", "missing.csv", "unsupported format"},
		{"json", "missing.csv", "unsupported format"},
		{"poem", "unsupported format \"poem\"", "missing.csv"},
	}
	for _, f := range files {
		for _, tt := range formats {
			t.Run(f.name+" "+tt.format, func(t *testing.T) {
				var stdout bytes.Buffer
				stderr, status := runSpend(t, spend, &stdout,
					"-categories", f.categories, "-format", tt.format, f.exportFile)
				checkFails(t, stderr, status)
				if !strings.Contains(stderr, tt.want) {
					t.Errorf("standard error:\n%s\nwant it to have %q", stderr, tt.want)
				}
				if strings.Contains(stderr, tt.wantNot) {
					t.Errorf("standard error:\n%s\nwant it without %q", stderr, tt.wantNot)
				}
				if stdout.Len() != 0 {
					t.Errorf("standard output:\n%s\nwant nothing", stdout.String())
				}
			})
		}
	}
}
