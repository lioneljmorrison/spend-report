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

// textReport is a sample's report.txt without the section that adds up all
// months, which is not part of this story.
func textReport(t *testing.T, sample string) string {
	t.Helper()
	want, err := os.ReadFile(samplePath(sample, "report.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if i := bytes.Index(want, []byte("\nAll months\n")); i >= 0 {
		want = want[:i]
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
