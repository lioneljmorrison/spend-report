package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// otherFormats are the formats beside text, each with its report for
// goodCategories and goodExport.
var otherFormats = []struct {
	format string
	report string
}{
	{"csv", "month,category,amount\n2026-06,Home,7.05\n"},
	{"json", `{
  "months": [
    {
      "month": "2026-06",
      "categories": [
        {
          "category": "Home",
          "amount": "7.05"
        }
      ],
      "total": "7.05"
    }
  ],
  "skipped": []
}
`},
}

func TestSpendPrintsSampleCSVAndJSON(t *testing.T) {
	for _, sample := range []string{"one-month", "bad-rows", "refunds"} {
		for _, format := range []string{"csv", "json"} {
			t.Run(sample+" "+format, func(t *testing.T) {
				dir := filepath.Join("..", "..", "samples", sample)
				want, err := os.ReadFile(filepath.Join(dir, "report."+format))
				if err != nil {
					t.Fatal(err)
				}
				checkReport(t, string(want),
					"-categories", filepath.Join(dir, "categories.csv"), "-format", format, filepath.Join(dir, "export.csv"))
			})
		}
	}
}

func TestSpendCSVAndJSONWithoutSpending(t *testing.T) {
	categories := writeInput(t, "rules.csv", goodCategories)
	const income = "Date,Description,Amount\n2026-06-01,Acme Payroll,900\n"
	onlyIncome := writeInput(t, "bank.csv", income)
	withBadRow := writeInput(t, "bank.csv", income+"2026-06-02,Tile Shop,seven\n")

	cases := []struct {
		name       string
		format     string
		exportFile string
		want       string
	}{
		{"only income as csv", "csv", onlyIncome, "month,category,amount\n"},
		{"income and a bad row as csv", "csv", withBadRow, "month,category,amount\n"},
		{"only income as json", "json", onlyIncome, `{
  "months": [],
  "skipped": []
}
`},
		{"income and a bad row as json", "json", withBadRow, `{
  "months": [],
  "skipped": [
    {
      "line": 3,
      "reason": "bad amount \"seven\""
    }
  ]
}
`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			checkReport(t, c.want, "-categories", categories, "-format", c.format, c.exportFile)
		})
	}
}

func TestSpendRefusesUnknownFormat(t *testing.T) {
	categories := writeInput(t, "rules.csv", goodCategories)
	exportFile := writeInput(t, "bank.csv", goodExport)

	// The same command works with a known format, so the failure below comes
	// from the format.
	for _, f := range otherFormats {
		checkReport(t, f.report, "-categories", categories, "-format", f.format, exportFile)
	}

	for _, format := range []string{"xml", "yaml", ""} {
		want := "spend: unsupported format \"" + format + "\"\n"
		stdout, stderr, status := runSpend(t, "-categories", categories, "-format", format, exportFile)
		if status != 1 {
			t.Errorf("format %q: exited with status %d, want 1; stderr: %s", format, status, stderr)
		}
		if stdout != "" {
			t.Errorf("format %q: printed on standard output:\n%s\nwant nothing", format, stdout)
		}
		if stderr != want {
			t.Errorf("format %q: standard error is %q, want %q", format, stderr, want)
		}
	}
}

func TestSpendFailsWhenCSVOrJSONCannotBeWritten(t *testing.T) {
	categories := writeInput(t, "rules.csv", goodCategories)
	exportFile := writeInput(t, "bank.csv", goodExport)

	outputs := []struct {
		name string
		open func(t *testing.T) *os.File
	}{
		{"full device", func(t *testing.T) *os.File {
			full, err := os.OpenFile("/dev/full", os.O_WRONLY, 0)
			if err != nil {
				t.Skipf("no device that refuses writes: %v", err)
			}
			return full
		}},
		{"closed pipe", func(t *testing.T) *os.File {
			r, w, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := r.Close(); err != nil {
				t.Fatal(err)
			}
			return w
		}},
	}
	for _, f := range otherFormats {
		for _, output := range outputs {
			t.Run(f.format+" to a "+output.name, func(t *testing.T) {
				args := []string{"-categories", categories, "-format", f.format, exportFile}
				checkReport(t, f.report, args...)

				stdout := output.open(t)
				defer stdout.Close()
				stderr, status := startSpend(t, stdout, args...)
				if status != 1 {
					t.Errorf("exited with status %d, want 1; stderr: %s", status, stderr)
				}
				if !strings.HasPrefix(stderr, "spend: ") {
					t.Errorf("standard error is %q, want a message starting with %q", stderr, "spend: ")
				}
			})
		}
	}
}

func TestSpendHelpNamesEveryFormat(t *testing.T) {
	const want = "report format (text, csv or json)"
	for _, arg := range []string{"-h", "-help"} {
		_, stderr, _ := runSpend(t, arg)
		if !strings.Contains(stderr, want) {
			t.Errorf("spend %s printed on standard error:\n%s\nwant it to contain %q", arg, stderr, want)
		}
	}
}
