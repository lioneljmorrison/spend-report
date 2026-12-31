package main_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lioneljmorrison/spend-report/bank"
	"github.com/lioneljmorrison/spend-report/category"
)

// The reports of goodExport with goodRules.
const (
	goodCSV  = "month,category,amount\n2028-01,Eating out,4.50\n"
	goodJSON = `{
  "months": [
    {
      "month": "2028-01",
      "categories": [
        {
          "category": "Eating out",
          "amount": "4.50"
        }
      ],
      "total": "4.50"
    }
  ],
  "skipped": []
}
`
)

func TestSpendPrintsCSVAndJSONOfSamples(t *testing.T) {
	spend := buildSpend(t)
	for _, sample := range []string{"one-month", "refunds", "bad-rows"} {
		for _, format := range []string{"csv", "json"} {
			t.Run(sample+" "+format, func(t *testing.T) {
				dir := filepath.Join("..", "..", "samples", sample)
				want, err := os.ReadFile(filepath.Join(dir, "report."+format))
				if err != nil {
					t.Fatal(err)
				}
				rules, export := filepath.Join(dir, "categories.csv"), filepath.Join(dir, "export.csv")
				checkReport(t, spend, string(want), "-categories", rules, "-format", format, export)
				checkReport(t, spend, string(want), "-format="+format, "-categories="+rules, export)
			})
		}
	}
}

func TestSpendPrintsCSVAndJSONWithoutMonths(t *testing.T) {
	spend := buildSpend(t)
	const emptyJSON = `{
  "months": [],
  "skipped": []
}
`
	tests := []struct {
		name string
		rows string
		json string
	}{
		{"no rows", "", emptyJSON},
		{"only income", "2028-01-28,Acme Payroll,2100.00\n", emptyJSON},
		{
			"no row can be read",
			"2028-02-30,Corner Cafe,-4.50\n\n2028-02-03,Corner Cafe,5%\n",
			`{
  "months": [],
  "skipped": [
    {
      "line": 2,
      "reason": "bad date \"2028-02-30\""
    },
    {
      "line": 4,
      "reason": "bad amount \"5%\""
    }
  ]
}
`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rules := writeFile(t, "categories.csv", goodRules)
			export := writeFile(t, "export.csv", "Date,Description,Amount\n"+tt.rows)
			checkReport(t, spend, "month,category,amount\n", "-categories", rules, "-format", "csv", export)
			checkReport(t, spend, tt.json, "-categories", rules, "-format", "json", export)
		})
	}
}

func TestSpendHelpNamesAllFormats(t *testing.T) {
	spend := buildSpend(t)
	const want = "report format (text, csv or json)"
	for _, arg := range []string{"-h", "-help"} {
		t.Run(arg, func(t *testing.T) {
			stdout, stderr, _ := runSpend(t, spend, arg)
			if help := stdout + stderr; !strings.Contains(help, want) {
				t.Errorf("help is\n%s\nwant it to contain %q", help, want)
			}
		})
	}
}

func TestSpendKeepsItsChecksBesideCSVAndJSON(t *testing.T) {
	spend := buildSpend(t)
	rules := writeFile(t, "categories.csv", goodRules)
	export := writeFile(t, "export.csv", goodExport)
	// The same files are accepted when the arguments are right.
	checkReport(t, spend, goodCSV, "-categories", rules, "-format", "csv", export)
	checkReport(t, spend, goodJSON, "-categories", rules, "-format", "json", export)

	tests := []struct {
		name string
		args []string
		want string
	}{
		{"unknown format", []string{"-categories", rules, "-format", "xml", export}, "spend: unsupported format \"xml\"\n"},
		{"empty format", []string{"-categories", rules, "-format", "", export}, "spend: unsupported format \"\"\n"},
		{"two formats", []string{"-categories", rules, "-format", "csv,json", export}, "spend: unsupported format \"csv,json\"\n"},
		{"csv without categories", []string{"-format", "csv", export}, "spend: missing -categories\n"},
		{"json without categories", []string{"-format", "json", export}, "spend: missing -categories\n"},
		{"csv without export", []string{"-categories", rules, "-format", "csv"}, "spend: expected one export file\n"},
		{"json with two exports", []string{"-categories", rules, "-format", "json", export, export}, "spend: expected one export file\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if stderr := checkFails(t, spend, tt.args...); stderr != tt.want {
				t.Errorf("standard error is %q, want %q", stderr, tt.want)
			}
		})
	}
}

func TestSpendReportsUnreadableFilesForCSVAndJSON(t *testing.T) {
	spend := buildSpend(t)
	rules := writeFile(t, "categories.csv", goodRules)
	export := writeFile(t, "export.csv", goodExport)
	badRules := writeFile(t, "categories.csv", "cafe,Eating out\n")
	badExport := writeFile(t, "export.csv", "2028-01-05,Corner Cafe,-4.50\n")

	_, rulesErr := category.ReadRules(badRules)
	if rulesErr == nil {
		t.Fatal("the categories file can be read")
	}
	_, _, exportErr := bank.ReadExport(badExport)
	if exportErr == nil {
		t.Fatal("the export can be read")
	}

	for _, format := range []string{"csv", "json"} {
		t.Run(format, func(t *testing.T) {
			stderr := checkFails(t, spend, "-categories", badRules, "-format", format, export)
			if !strings.Contains(stderr, rulesErr.Error()) {
				t.Errorf("standard error is %q, want it to contain %q", stderr, rulesErr)
			}
			stderr = checkFails(t, spend, "-categories", rules, "-format", format, badExport)
			if !strings.Contains(stderr, exportErr.Error()) {
				t.Errorf("standard error is %q, want it to contain %q", stderr, exportErr)
			}
		})
	}
}

func TestSpendReportsFailedWrite(t *testing.T) {
	spend := buildSpend(t)
	rules := writeFile(t, "categories.csv", goodRules)
	export := writeFile(t, "export.csv", goodExport)

	for format, want := range map[string]string{"text": goodReport, "csv": goodCSV, "json": goodJSON} {
		t.Run(format, func(t *testing.T) {
			args := []string{"-categories", rules, "-format", format, export}
			// The same arguments work when the report can be written.
			checkReport(t, spend, want, args...)

			// A file opened only for reading refuses every write.
			readOnly, err := os.Open(writeFile(t, "out", ""))
			if err != nil {
				t.Fatal(err)
			}
			defer readOnly.Close()
			var errText strings.Builder
			cmd := exec.Command(spend, args...)
			cmd.Stdout = readOnly
			cmd.Stderr = &errText
			if err := cmd.Run(); err == nil {
				t.Fatal("spend succeeded without writing its report")
			}
			if code := cmd.ProcessState.ExitCode(); code != 1 {
				t.Errorf("spend exited with status %d, want 1", code)
			}
			if stderr := errText.String(); !strings.HasPrefix(stderr, "spend: ") {
				t.Errorf("standard error is %q, want a message that starts with %q", stderr, "spend: ")
			}
		})
	}
}

// checkFails runs the command, wants it to exit with status 1, a message and no
// report, and returns what it wrote to standard error.
func checkFails(t *testing.T, spend string, args ...string) string {
	t.Helper()
	stdout, stderr, code := runSpend(t, spend, args...)
	if code != 1 {
		t.Errorf("spend %q exited with status %d, want 1", args, code)
	}
	if stdout != "" {
		t.Errorf("spend %q printed %q on standard output, want nothing", args, stdout)
	}
	if !strings.HasPrefix(stderr, "spend: ") {
		t.Errorf("spend %q wrote %q on standard error, want a message that starts with %q", args, stderr, "spend: ")
	}
	return stderr
}
