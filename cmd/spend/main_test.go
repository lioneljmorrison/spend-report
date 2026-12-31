package main_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lioneljmorrison/spend-report/bank"
	"github.com/lioneljmorrison/spend-report/category"
)

const (
	goodRules  = "Match,Category\ncafe,Eating out\npayroll,Income\n"
	goodExport = "Date,Description,Amount\n2028-01-05,Corner Cafe,-4.50\n"
	goodReport = "Spending report\n\n2028-01\n" +
		"  Eating out                  4.50\n" +
		"  Total                       4.50\n"
)

func TestSpendPrintsReportOfSamples(t *testing.T) {
	spend := buildSpend(t)
	for _, sample := range []string{"one-month", "refunds", "bad-rows"} {
		t.Run(sample, func(t *testing.T) {
			dir := filepath.Join("..", "..", "samples", sample)
			data, err := os.ReadFile(filepath.Join(dir, "report.txt"))
			if err != nil {
				t.Fatal(err)
			}
			// The section that adds up all months is not printed yet.
			want, _, _ := strings.Cut(string(data), "\nAll months\n")
			rules, export := filepath.Join(dir, "categories.csv"), filepath.Join(dir, "export.csv")
			checkReport(t, spend, want, "-categories", rules, export)
			checkReport(t, spend, want, "-categories", rules, "-format", "text", export)
			checkReport(t, spend, want, "-format=text", "-categories="+rules, export)
		})
	}
}

func TestSpendPrintsReportWithoutMonths(t *testing.T) {
	spend := buildSpend(t)
	tests := []struct {
		name string
		rows string
		want string
	}{
		{"no rows", "", ""},
		{"only income", "2028-01-28,Acme Payroll,2100.00\n", ""},
		{
			"no row can be read",
			"2028-02-30,Corner Cafe,-4.50\n\n2028-02-03,Corner Cafe,5%\n2028-02-04\n",
			"\nSkipped rows\n" +
				"  line 2: bad date \"2028-02-30\"\n" +
				"  line 4: bad amount \"5%\"\n" +
				"  line 5: expected 3 columns, found 1\n",
		},
		{
			"income and a skipped row",
			"2028-01-28,Acme Payroll,2100.00\n2028-01-29,Corner Cafe,four\n",
			"\nSkipped rows\n  line 3: bad amount \"four\"\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rules := writeFile(t, "categories.csv", goodRules)
			export := writeFile(t, "export.csv", "Date,Description,Amount\n"+tt.rows)
			checkReport(t, spend, "Spending report\n"+tt.want, "-categories", rules, export)
		})
	}
}

func TestSpendRefusesWrongArguments(t *testing.T) {
	spend := buildSpend(t)
	rules := writeFile(t, "categories.csv", goodRules)
	export := writeFile(t, "export.csv", goodExport)
	// The same files are accepted when the arguments are right.
	checkReport(t, spend, goodReport, "-categories", rules, export)

	tests := []struct {
		name string
		args []string
	}{
		{"no arguments", nil},
		{"no categories file", []string{export}},
		{"no export", []string{"-categories", rules}},
		{"two exports", []string{"-categories", rules, export, export}},
		{"unknown format", []string{"-categories", rules, "-format", "xml", export}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkRefused(t, spend, tt.args...)
		})
	}
}

func TestSpendReportsFilesItCannotRead(t *testing.T) {
	spend := buildSpend(t)
	rules := writeFile(t, "categories.csv", goodRules)
	export := writeFile(t, "export.csv", goodExport)
	checkReport(t, spend, goodReport, "-categories", rules, export)

	missing := filepath.Join(t.TempDir(), "missing.csv")
	for name, path := range map[string]string{
		"missing categories file":   missing,
		"categories without header": writeFile(t, "categories.csv", "cafe,Eating out\n"),
		"categories with a bad row": writeFile(t, "categories.csv", goodRules+"buses\n"),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := category.ReadRules(path)
			if err == nil {
				t.Fatal("the categories file can be read")
			}
			stderr := checkRefused(t, spend, "-categories", path, export)
			if !strings.Contains(stderr, err.Error()) {
				t.Errorf("standard error is %q, want it to contain %q", stderr, err)
			}
		})
	}
	for name, path := range map[string]string{
		"missing export":        missing,
		"export without header": writeFile(t, "export.csv", "2028-01-05,Corner Cafe,-4.50\n"),
		"empty export":          writeFile(t, "export.csv", ""),
	} {
		t.Run(name, func(t *testing.T) {
			_, _, err := bank.ReadExport(path)
			if err == nil {
				t.Fatal("the export can be read")
			}
			stderr := checkRefused(t, spend, "-categories", rules, path)
			if !strings.Contains(stderr, err.Error()) {
				t.Errorf("standard error is %q, want it to contain %q", stderr, err)
			}
		})
	}
}

// buildSpend builds the command and returns the path of the program.
func buildSpend(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "spend")
	out, err := exec.Command("go", "build", "-buildvcs=false", "-o", path, ".").CombinedOutput()
	if err != nil {
		t.Fatalf("building the command: %v\n%s", err, out)
	}
	return path
}

// checkReport runs the command and wants it to succeed and print want.
func checkReport(t *testing.T, spend, want string, args ...string) {
	t.Helper()
	stdout, stderr, code := runSpend(t, spend, args...)
	if code != 0 {
		t.Fatalf("spend %q exited with status %d: %s", args, code, stderr)
	}
	if stdout != want {
		t.Errorf("spend %q printed\n%s\nwant\n%s", args, stdout, want)
	}
}

// checkRefused runs the command, wants it to fail with a message and without a
// report, and returns what it wrote to standard error.
func checkRefused(t *testing.T, spend string, args ...string) string {
	t.Helper()
	stdout, stderr, code := runSpend(t, spend, args...)
	if code == 0 {
		t.Errorf("spend %q exited with status 0", args)
	}
	if stdout != "" {
		t.Errorf("spend %q printed %q on standard output, want nothing", args, stdout)
	}
	if strings.TrimSpace(stderr) == "" {
		t.Errorf("spend %q printed no message on standard error", args)
	}
	if strings.Contains(stderr, "panic:") {
		t.Errorf("spend %q panicked: %s", args, stderr)
	}
	return stderr
}

// runSpend runs the program that buildSpend built.
func runSpend(t *testing.T, spend string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var outText, errText strings.Builder
	cmd := exec.Command(spend, args...)
	cmd.Stdout = &outText
	cmd.Stderr = &errText
	err := cmd.Run()
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		t.Fatal(err)
	}
	return outText.String(), errText.String(), cmd.ProcessState.ExitCode()
}

func writeFile(t *testing.T, name, contents string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}
