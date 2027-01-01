package main_test

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// buildSpend builds the command in a temporary folder and returns its path.
func buildSpend(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "spend")
	out, err := exec.Command("go", "build", "-buildvcs=false", "-o", path, ".").CombinedOutput()
	if err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return path
}

// runSpend runs the built command with its standard output going to stdout. It
// returns what the command wrote to standard error and its exit status.
func runSpend(t *testing.T, path string, stdout io.Writer, args ...string) (string, int) {
	t.Helper()
	var stderr bytes.Buffer
	cmd := exec.Command(path, args...)
	cmd.Stdout = stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("run spend %q: %v", args, err)
	}
	return stderr.String(), cmd.ProcessState.ExitCode()
}

// checkPrints checks that the command succeeds and prints want.
func checkPrints(t *testing.T, path, want string, args ...string) {
	t.Helper()
	var stdout bytes.Buffer
	stderr, status := runSpend(t, path, &stdout, args...)
	if status != 0 {
		t.Fatalf("spend %q: exit status %d, want 0; standard error:\n%s", args, status, stderr)
	}
	if stdout.String() != want {
		t.Errorf("spend %q printed:\n%s\nwant:\n%s", args, stdout.String(), want)
	}
}

// checkFails checks that the command says what is wrong on standard error and
// does not exit with status 0.
func checkFails(t *testing.T, stderr string, status int) {
	t.Helper()
	if status == 0 {
		t.Error("exit status 0, want another")
	}
	if strings.TrimSpace(stderr) == "" {
		t.Error("nothing on standard error")
	}
	if strings.Contains(stderr, "goroutine ") {
		t.Errorf("the command crashed:\n%s", stderr)
	}
}

func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestSpendSamples compares with each report.txt up to the section that adds
// up all months.
func TestSpendSamples(t *testing.T) {
	spend := buildSpend(t)
	for _, sample := range []string{"one-month", "refunds", "bad-rows"} {
		t.Run(sample, func(t *testing.T) {
			dir := filepath.Join("..", "..", "samples", sample)
			report, err := os.ReadFile(filepath.Join(dir, "report.txt"))
			if err != nil {
				t.Fatal(err)
			}
			want, _, _ := strings.Cut(string(report), "\nAll months\n")

			categories := filepath.Join(dir, "categories.csv")
			exportFile := filepath.Join(dir, "export.csv")
			checkPrints(t, spend, want, "-categories", categories, exportFile)
			checkPrints(t, spend, want, "-categories", categories, "-format", "text", exportFile)
		})
	}
}

func TestSpendPrintsReport(t *testing.T) {
	spend := buildSpend(t)
	tests := []struct {
		name  string
		rules string
		rows  string
		want  string
	}{
		{
			name:  "category name longer than 20 characters",
			rules: "cafe,Coffee and working lunches\n",
			rows:  "2026-05-02,Corner Cafe,-12.00\n2026-05-03,Harbour Books,-3.25\n",
			want: "Spending report\n\n2026-05\n" +
				"  Coffee and working lunches       12.00\n" +
				"  Other                       3.25\n" +
				"  Total                      15.25\n",
		},
		{
			name:  "every row skipped",
			rules: "cafe,Eating out\n",
			rows:  "2026-02-30,Corner Cafe,-3.00\n2026-03-01,Corner Cafe\n",
			want: "Spending report\n\nSkipped rows\n" +
				"  line 2: bad date \"2026-02-30\"\n" +
				"  line 3: expected 3 columns, found 2\n",
		},
		{
			name:  "only Income",
			rules: "payroll,Income\n",
			rows:  "2026-05-28,Acme Payroll,2100.00\n",
			want:  "Spending report\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			categories := writeFile(t, dir, "categories.csv", "Match,Category\n"+tt.rules)
			exportFile := writeFile(t, dir, "export.csv", "Date,Description,Amount\n"+tt.rows)
			checkPrints(t, spend, tt.want, "-categories", categories, exportFile)
		})
	}
}

func TestSpendRefuses(t *testing.T) {
	spend := buildSpend(t)
	dir := t.TempDir()
	categories := writeFile(t, dir, "categories.csv", "Match,Category\ncafe,Eating out\n")
	exportFile := writeFile(t, dir, "export.csv", "Date,Description,Amount\n2026-05-02,Corner Cafe,-3.25\n")
	badCategories := writeFile(t, dir, "bad-categories.csv", "Match,Category\ncafe,Eating out\nbuses\n")
	badExport := writeFile(t, dir, "bad-export.csv", "Date,Description\n2026-05-02,Corner Cafe\n")
	missing := filepath.Join(dir, "missing.csv")

	// The same files are fine when nothing is wrong, so each refusal below is
	// for the one thing that its case changes.
	checkPrints(t, spend, "Spending report\n\n2026-05\n"+
		"  Eating out                  3.25\n"+
		"  Total                       3.25\n", "-categories", categories, exportFile)

	tests := []struct {
		name string
		args []string
	}{
		{"no arguments", nil},
		{"no categories", []string{exportFile}},
		{"no export", []string{"-categories", categories}},
		{"two exports", []string{"-categories", categories, exportFile, exportFile}},
		{"unknown format", []string{"-categories", categories, "-format", "poem", exportFile}},
		{"categories file is not there", []string{"-categories", missing, exportFile}},
		{"export is not there", []string{"-categories", categories, missing}},
		{"categories cannot be read", []string{"-categories", badCategories, exportFile}},
		{"export cannot be read", []string{"-categories", categories, badExport}},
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
}

// TestSpendFailsWhenReportIsNotWritten gives the command a standard output
// that is open only for reading.
func TestSpendFailsWhenReportIsNotWritten(t *testing.T) {
	spend := buildSpend(t)
	dir := t.TempDir()
	categories := writeFile(t, dir, "categories.csv", "Match,Category\ncafe,Eating out\n")
	exportFile := writeFile(t, dir, "export.csv", "Date,Description,Amount\n2026-05-02,Corner Cafe,-3.25\n")

	checkPrints(t, spend, "Spending report\n\n2026-05\n"+
		"  Eating out                  3.25\n"+
		"  Total                       3.25\n", "-categories", categories, exportFile)

	readOnly, err := os.Open(writeFile(t, dir, "output.txt", ""))
	if err != nil {
		t.Fatal(err)
	}
	defer readOnly.Close()
	stderr, status := runSpend(t, spend, readOnly, "-categories", categories, exportFile)
	checkFails(t, stderr, status)
}
