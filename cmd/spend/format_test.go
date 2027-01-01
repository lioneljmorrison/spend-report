package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// decodedReport is the JSON report as a program that uses it would read it.
type decodedReport struct {
	Months  []decodedMonth   `json:"months"`
	Skipped []decodedSkipped `json:"skipped"`
}

type decodedMonth struct {
	Month      string            `json:"month"`
	Categories []decodedCategory `json:"categories"`
	Total      string            `json:"total"`
}

type decodedCategory struct {
	Category string `json:"category"`
	Amount   string `json:"amount"`
}

type decodedSkipped struct {
	Line   int    `json:"line"`
	Reason string `json:"reason"`
}

// writeInputs writes a categories file and an export file into a temporary
// directory and returns their paths.
func writeInputs(t *testing.T, categories, export string) (categoriesPath, exportPath string) {
	t.Helper()
	dir := t.TempDir()
	categoriesPath = filepath.Join(dir, "categories.csv")
	exportPath = filepath.Join(dir, "export.csv")
	if err := os.WriteFile(categoriesPath, []byte(categories), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exportPath, []byte(export), 0600); err != nil {
		t.Fatal(err)
	}
	return categoriesPath, exportPath
}

// runFormat returns the report in the format for the given file contents.
func runFormat(t *testing.T, format, categories, export string) string {
	t.Helper()
	categoriesPath, exportPath := writeInputs(t, categories, export)
	var got bytes.Buffer
	if err := run([]string{"-categories", categoriesPath, "-format", format, exportPath}, &got); err != nil {
		t.Fatal(err)
	}
	return got.String()
}

func TestCommandPrintsSampleCSVAndJSON(t *testing.T) {
	spend := buildSpend(t)
	for _, sample := range []string{"one-month", "refunds", "bad-rows"} {
		for _, format := range []string{"csv", "json"} {
			t.Run(sample+"/"+format, func(t *testing.T) {
				want, err := os.ReadFile(samplePath(sample, "report."+format))
				if err != nil {
					t.Fatal(err)
				}
				cmd := exec.Command(spend,
					"-categories", samplePath(sample, "categories.csv"),
					"-format", format,
					samplePath(sample, "export.csv"))
				var stderr bytes.Buffer
				cmd.Stderr = &stderr
				got, err := cmd.Output()
				if err != nil {
					t.Fatalf("command: %v; stderr:\n%s", err, &stderr)
				}
				if !bytes.Equal(got, want) {
					t.Errorf("got:\n%s\nwant:\n%s", got, want)
				}
			})
		}
	}
}

func TestRunPrintsCSVReport(t *testing.T) {
	tests := []struct {
		name       string
		categories string
		export     string
		want       [][]string // without the header
	}{
		{
			"category names with a comma and with quotes",
			"Match,Category\nshop,\"Home, garden\"\ncafe,\"The \"\"Lamp\"\"\"\n",
			"2026-01-01,shop,-2.00\n2026-01-02,cafe,-1.5\n",
			[][]string{
				{"2026-01", "Home, garden", "2.00"},
				{"2026-01", `The "Lamp"`, "1.50"},
			},
		},
		{
			"large amounts stay exact",
			"Match,Category\nshop,Home\ncafe,Eating out\n",
			"2026-01-01,shop,-90071992547409.93\n" +
				"2026-01-02,bus,-0.01\n" +
				"2026-02-01,cafe,92233720368547758.07\n" +
				"2026-02-02,cafe,0.01\n",
			[][]string{
				{"2026-01", "Home", "90071992547409.93"},
				{"2026-01", "Other", "0.01"},
				{"2026-02", "Eating out", "-92233720368547758.08"},
			},
		},
		{
			"refunds, a category at zero and income",
			"Match,Category\nshop,Home\ncafe,Eating out\npay,Income\n",
			"2026-02-01,shop,-2.00\n" +
				"2026-02-02,shop,2.50\n" +
				"2026-02-03,cafe,-3.00\n" +
				"2026-02-04,cafe,3.00\n" +
				"2026-02-05,pay,100.00\n" +
				"2026-03-01,pay,100.00\n",
			[][]string{
				{"2026-02", "Eating out", "0.00"},
				{"2026-02", "Home", "-0.50"},
			},
		},
		{
			"only income",
			"Match,Category\npay,Income\n",
			"2026-03-01,pay,100.00\n",
			nil,
		},
		{
			"only skipped rows",
			"Match,Category\nshop,Home\n",
			"2026-04-31,shop,-1.00\n2026-04-02,shop,abc\n",
			nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			report := runFormat(t, "csv", tt.categories, exportHeader+tt.export)
			got, err := csv.NewReader(strings.NewReader(report)).ReadAll()
			if err != nil {
				t.Fatalf("report is not CSV: %v\n%s", err, report)
			}
			want := append([][]string{{"month", "category", "amount"}}, tt.want...)
			if !reflect.DeepEqual(got, want) {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}

func TestRunPrintsJSONReport(t *testing.T) {
	tests := []struct {
		name       string
		categories string
		export     string
		want       decodedReport // an empty list is [], not null
	}{
		{
			"category names with quotes and with signs",
			"Match,Category\nshop,\"The \"\"Lamp\"\"\"\ncafe,Food & drink\n",
			"2026-01-01,shop,-2.00\n2026-01-02,cafe,-1.5\n",
			decodedReport{
				Months: []decodedMonth{{"2026-01", []decodedCategory{
					{`The "Lamp"`, "2.00"},
					{"Food & drink", "1.50"},
				}, "3.50"}},
				Skipped: []decodedSkipped{},
			},
		},
		{
			"large amounts stay exact",
			"Match,Category\nshop,Home\ncafe,Eating out\n",
			"2026-01-01,shop,-90071992547409.93\n" +
				"2026-01-02,bus,-0.01\n" +
				"2026-02-01,cafe,92233720368547758.07\n" +
				"2026-02-02,cafe,0.01\n",
			decodedReport{
				Months: []decodedMonth{
					{"2026-01", []decodedCategory{
						{"Home", "90071992547409.93"},
						{"Other", "0.01"},
					}, "90071992547409.94"},
					{"2026-02", []decodedCategory{
						{"Eating out", "-92233720368547758.08"},
					}, "-92233720368547758.08"},
				},
				Skipped: []decodedSkipped{},
			},
		},
		{
			"refunds, a category at zero and income",
			"Match,Category\nshop,Home\ncafe,Eating out\npay,Income\n",
			"2026-02-01,shop,-2.00\n" +
				"2026-02-02,shop,2.50\n" +
				"2026-02-03,cafe,-3.00\n" +
				"2026-02-04,cafe,3.00\n" +
				"2026-02-05,pay,100.00\n" +
				"2026-03-01,pay,100.00\n",
			decodedReport{
				Months: []decodedMonth{{"2026-02", []decodedCategory{
					{"Eating out", "0.00"},
					{"Home", "-0.50"},
				}, "-0.50"}},
				Skipped: []decodedSkipped{},
			},
		},
		{
			"only income",
			"Match,Category\npay,Income\n",
			"2026-03-01,pay,100.00\n",
			decodedReport{Months: []decodedMonth{}, Skipped: []decodedSkipped{}},
		},
		{
			"only skipped rows",
			"Match,Category\nshop,Home\n",
			"2026-04-31,shop,-1.00\n2026-04-02,shop,abc\n",
			decodedReport{
				Months: []decodedMonth{},
				Skipped: []decodedSkipped{
					{2, `bad date "2026-04-31"`},
					{3, `bad amount "abc"`},
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			report := runFormat(t, "json", tt.categories, exportHeader+tt.export)
			var got decodedReport
			if err := json.Unmarshal([]byte(report), &got); err != nil {
				t.Fatalf("report is not JSON: %v\n%s", err, report)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got:\n%s\nwant the values %+v", report, tt.want)
			}
		})
	}
}

func TestRunTakesOnlyKnownFormats(t *testing.T) {
	tests := []struct {
		format string
		known  bool
	}{
		{"text", true},
		{"csv", true},
		{"json", true},
		{"xml", false},
		{"csv,json", false},
	}
	categories, exportFile := writeInputs(t, "Match,Category\nshop,Home\n", exportHeader+"2026-01-01,shop,-1.00\n")
	for _, tt := range tests {
		t.Run(tt.format, func(t *testing.T) {
			var got bytes.Buffer
			err := run([]string{"-categories", categories, "-format", tt.format, exportFile}, &got)
			if tt.known {
				if err != nil {
					t.Fatal(err)
				}
				if got.Len() == 0 {
					t.Error("got no report")
				}
				return
			}
			if err == nil {
				t.Error("got no error, want one")
			}
			if got.Len() != 0 {
				t.Errorf("refused format wrote:\n%s", &got)
			}
		})
	}
}

func TestRunReportsFailedWriteOfCSVAndJSON(t *testing.T) {
	for _, format := range []string{"csv", "json"} {
		t.Run(format, func(t *testing.T) {
			args := []string{
				"-categories", samplePath("bad-rows", "categories.csv"),
				"-format", format,
				samplePath("bad-rows", "export.csv"),
			}
			var report bytes.Buffer
			if err := run(args, &report); err != nil {
				t.Fatal(err)
			}
			size := report.Len()
			if err := run(args, &failingWriter{remaining: size}); err != nil {
				t.Errorf("writer with room for the report: %v", err)
			}
			for _, remaining := range []int{0, size / 2, size - 1} {
				if err := run(args, &failingWriter{remaining: remaining}); err == nil {
					t.Errorf("writer failing after %d of %d bytes: run returned no error, want one", remaining, size)
				}
			}
		})
	}
}
