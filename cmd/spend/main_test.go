package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const exportHeader = "Date,Description,Amount\n"

// samplePath is the path of one file of a sample.
func samplePath(sample, file string) string {
	return filepath.Join("..", "..", "samples", sample, file)
}

// textLine is one line with a category or a total in the text report, as
// README.md describes it: the name fills 20 characters and the amount is
// aligned to the right in 12.
func textLine(name, amount string) string {
	return fmt.Sprintf("  %-20s%12s\n", name, amount)
}

// textReport is a sample's report.txt.
func textReport(t *testing.T, sample string) string {
	t.Helper()
	want, err := os.ReadFile(samplePath(sample, "report.txt"))
	if err != nil {
		t.Fatal(err)
	}
	return string(want)
}

// buildSpend builds the command into a temporary directory and returns its path.
func buildSpend(t *testing.T) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "spend")
	out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput()
	if err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return binary
}

func TestCommandPrintsSampleReports(t *testing.T) {
	spend := buildSpend(t)
	for _, sample := range []string{"one-month", "refunds", "bad-rows"} {
		for _, format := range []string{"", "text"} {
			name := sample + "/default"
			args := []string{"-categories", samplePath(sample, "categories.csv")}
			if format != "" {
				name = sample + "/" + format
				args = append(args, "-format", format)
			}
			args = append(args, samplePath(sample, "export.csv"))
			t.Run(name, func(t *testing.T) {
				cmd := exec.Command(spend, args...)
				var stderr bytes.Buffer
				cmd.Stderr = &stderr
				got, err := cmd.Output()
				if err != nil {
					t.Fatalf("command: %v; stderr:\n%s", err, &stderr)
				}
				if want := textReport(t, sample); string(got) != want {
					t.Errorf("got:\n%s\nwant:\n%s", got, want)
				}
			})
		}
	}
}

func TestRunPrintsTextReport(t *testing.T) {
	tests := []struct {
		name       string
		categories string
		export     string
		want       string
	}{
		{
			"exact amounts and the first matching rule in any case",
			"Match,Category\n\u039f\u03a3,First\nmarket,Second\n",
			exportHeader +
				"2026-01-01,\u03bf\u03c2 MARKET,-90071992547409.93\n" +
				"2026-01-02,Unmatched,-0.01\n",
			"Spending report\n\n2026-01\n" +
				textLine("First", "90071992547409.93") +
				textLine("Other", "0.01") +
				textLine("Total", "90071992547409.94"),
		},
		{
			"refunds, a category at zero and income",
			"Match,Category\nshop,Home\ncafe,Eating out\npay,Income\n",
			exportHeader +
				"2026-02-01,shop,-2.00\n" +
				"2026-02-02,shop,2.50\n" +
				"2026-02-03,cafe,-3.00\n" +
				"2026-02-04,cafe,3.00\n" +
				"2026-02-05,pay,100.00\n" +
				"2026-03-01,pay,100.00\n",
			"Spending report\n\n2026-02\n" +
				textLine("Eating out", "0.00") +
				textLine("Home", "-0.50") +
				textLine("Total", "-0.50"),
		},
		{
			"all months after the skipped rows",
			"Match,Category\nshop,Home\ncafe,Eating out\n",
			exportHeader +
				"2026-01-01,shop,-10.00\n" +
				"2026-01-32,shop,-5.00\n" +
				"2026-02-01,cafe,-4.00\n" +
				"2026-02-02,shop,-1.50\n",
			"Spending report\n\n2026-01\n" +
				textLine("Home", "10.00") +
				textLine("Total", "10.00") +
				"\n2026-02\n" +
				textLine("Eating out", "4.00") +
				textLine("Home", "1.50") +
				textLine("Total", "5.50") +
				"\nSkipped rows\n  line 3: bad date \"2026-01-32\"\n" +
				"\nAll months\n" +
				textLine("Home", "11.50") +
				textLine("Eating out", "4.00") +
				textLine("Total", "15.50"),
		},
		{
			"all months with refunds and a month of only income",
			"Match,Category\ngrocer,Groceries\nshop,Home\nbooks,Books\nbus,Travel\nvet,Pets\npay,Income\n",
			exportHeader +
				"2026-01-03,grocer,-5.00\n" +
				"2026-01-04,shop,-4.00\n" +
				"2026-01-05,books,-3.00\n" +
				"2026-02-01,pay,500.00\n" +
				"2026-03-01,bus,-8.00\n" +
				"2026-03-02,shop,-4.00\n" +
				"2026-03-03,books,3.00\n" +
				"2026-03-04,vet,2.00\n",
			"Spending report\n\n2026-01\n" +
				textLine("Groceries", "5.00") +
				textLine("Home", "4.00") +
				textLine("Books", "3.00") +
				textLine("Total", "12.00") +
				"\n2026-03\n" +
				textLine("Travel", "8.00") +
				textLine("Home", "4.00") +
				textLine("Pets", "-2.00") +
				textLine("Books", "-3.00") +
				textLine("Total", "7.00") +
				"\nAll months\n" +
				textLine("Home", "8.00") +
				textLine("Travel", "8.00") +
				textLine("Groceries", "5.00") +
				textLine("Books", "0.00") +
				textLine("Pets", "-2.00") +
				textLine("Total", "19.00"),
		},
		{
			"no month, only a skipped row",
			"Match,Category\nshop,Home\n",
			exportHeader + "2026-01-32,shop,-5.00\n",
			"Spending report\n\nSkipped rows\n  line 2: bad date \"2026-01-32\"\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			categories := filepath.Join(dir, "categories.csv")
			exportFile := filepath.Join(dir, "export.csv")
			if err := os.WriteFile(categories, []byte(tt.categories), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(exportFile, []byte(tt.export), 0600); err != nil {
				t.Fatal(err)
			}
			var got bytes.Buffer
			if err := run([]string{"-categories", categories, exportFile}, &got); err != nil {
				t.Fatal(err)
			}
			if got.String() != tt.want {
				t.Errorf("got:\n%s\nwant:\n%s", &got, tt.want)
			}
		})
	}
}

func TestCommandFailsOnUnreadableInputs(t *testing.T) {
	spend := buildSpend(t)
	dir := t.TempDir()
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("good-categories.csv", "Match,Category\nshop,Home\n")
	write("good-export.csv", exportHeader+"2026-01-01,shop,-1.00\n")
	write("bad-categories.csv", "Category,Match\nHome,shop\n")
	write("bad-export.csv", "Date,Amount,Description\n2026-01-01,-1.00,shop\n")
	write("broken-export.csv", exportHeader+"2026-01-01,\"shop,-1.00\n")

	tests := []struct {
		name       string
		categories string
		export     string
		wantOutput string // empty when the command must fail
	}{
		{"good inputs", "good-categories.csv", "good-export.csv", "Spending report\n\n2026-01\n" + textLine("Home", "1.00") + textLine("Total", "1.00")},
		{"missing categories file", "missing-categories.csv", "good-export.csv", ""},
		{"categories with another header", "bad-categories.csv", "good-export.csv", ""},
		{"missing export file", "good-categories.csv", "missing-export.csv", ""},
		{"export with another header", "good-categories.csv", "bad-export.csv", ""},
		{"export with broken quoting", "good-categories.csv", "broken-export.csv", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := exec.Command(spend, "-categories", filepath.Join(dir, tt.categories), filepath.Join(dir, tt.export))
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			err := cmd.Run()
			if tt.wantOutput == "" {
				var exit *exec.ExitError
				if !errors.As(err, &exit) {
					t.Fatalf("command: %v, want a failed exit; stderr:\n%s", err, &stderr)
				}
				if strings.TrimSpace(stderr.String()) == "" {
					t.Error("command failed without saying why on standard error")
				}
				return
			}
			if err != nil {
				t.Fatalf("command: %v; stderr:\n%s", err, &stderr)
			}
			if stdout.String() != tt.wantOutput {
				t.Errorf("got:\n%s\nwant:\n%s", &stdout, tt.wantOutput)
			}
		})
	}
}

// failingWriter takes writes until more than its remaining bytes were written,
// then fails.
type failingWriter struct {
	remaining int
}

func (w *failingWriter) Write(p []byte) (int, error) {
	if len(p) > w.remaining {
		n := w.remaining
		w.remaining = 0
		return n, errors.New("write failed")
	}
	w.remaining -= len(p)
	return len(p), nil
}

func TestRunReportsFailedWrite(t *testing.T) {
	args := []string{"-categories", samplePath("bad-rows", "categories.csv"), samplePath("bad-rows", "export.csv")}
	for _, remaining := range []int{0, 100} {
		w := &failingWriter{remaining: remaining}
		if err := run(args, w); err == nil {
			t.Errorf("writer failing after %d bytes: run returned no error, want one", remaining)
		}
	}
}
