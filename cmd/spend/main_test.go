package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runSpendForTest(args ...string) (stdout, stderr string, status int) {
	var out, errOut strings.Builder
	status = run(args, &out, &errOut)
	return out.String(), errOut.String(), status
}

func writeTestFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

// withoutAllMonthsForTest removes the section that adds up all months, which
// these tests say nothing about, wherever it is in the report.
func withoutAllMonthsForTest(text string) string {
	before, section, found := strings.Cut(text, "\nAll months\n")
	if !found {
		return text
	}
	_, after, found := strings.Cut(section, "\n\n")
	if !found {
		return before
	}
	return before + "\n" + after
}

func TestSpendPrintsSampleReports(t *testing.T) {
	formats := []struct {
		name string
		args []string
	}{
		{"default format", nil},
		{"format text", []string{"-format", "text"}},
	}
	for _, sample := range []string{"one-month", "bad-rows", "refunds"} {
		for _, format := range formats {
			t.Run(sample+" "+format.name, func(t *testing.T) {
				dir := filepath.Join("..", "..", "samples", sample)
				content, err := os.ReadFile(filepath.Join(dir, "report.txt"))
				if err != nil {
					t.Fatal(err)
				}
				want := withoutAllMonthsForTest(string(content))

				args := []string{"-categories", filepath.Join(dir, "categories.csv")}
				args = append(args, format.args...)
				args = append(args, filepath.Join(dir, "export.csv"))
				stdout, stderr, status := runSpendForTest(args...)
				if status != 0 {
					t.Fatalf("spend gave status %d: %s", status, stderr)
				}
				if got := withoutAllMonthsForTest(stdout); got != want {
					t.Errorf("spend printed\n%s\nwant\n%s", got, want)
				}
			})
		}
	}
}

func TestSpendPrintsSkippedRowsAfterSeveralMonths(t *testing.T) {
	rules := writeTestFile(t, "categories.csv", "Match,Category\ngreenway,Groceries\n")
	export := writeTestFile(t, "export.csv", "Date,Description,Amount\n"+
		"2026-06-07,Harbour Books,-3.5\n"+
		`2026-05-03,Harbour Books,"5"" 50%d\n"`+"\n"+
		"\n"+
		` 2026\05\04 ,Harbour Books,-1.00`+"\n"+
		"2026-05-02,Greenway Grocers,-12.00\n"+
		"2026-06-08,Harbour Books,£3.25\n")
	const want = "Spending report\n" +
		"\n" +
		"2026-05\n" +
		"  Groceries                  12.00\n" +
		"  Total                      12.00\n" +
		"\n" +
		"2026-06\n" +
		"  Other                       3.50\n" +
		"  Total                       3.50\n" +
		"\n" +
		"Skipped rows\n" +
		`  line 3: bad amount "5" 50%d\n"` + "\n" +
		`  line 5: bad date "2026\05\04"` + "\n" +
		`  line 7: bad amount "£3.25"` + "\n"

	stdout, stderr, status := runSpendForTest("-categories", rules, export)
	if status != 0 {
		t.Fatalf("spend gave status %d: %s", status, stderr)
	}
	if got := withoutAllMonthsForTest(stdout); got != want {
		t.Errorf("spend printed\n%s\nwant\n%s", got, want)
	}
}

func TestSpendRefusesWhatItCannotUse(t *testing.T) {
	rules := writeTestFile(t, "categories.csv", "Match,Category\ngreenway,Groceries\n")
	export := writeTestFile(t, "export.csv", "Date,Description,Amount\n2026-05-02,Greenway Grocers,-12.00\n")
	unclosed := writeTestFile(t, "unclosed.csv", "Date,Description,Amount\n"+
		"2026-05-02,Greenway Grocers,-12.00\n"+
		"2026-05-03,\"Greenway Grocers,-7.00\n")
	missing := filepath.Join(t.TempDir(), "missing.csv")

	// The same files work when nothing is wrong with the command.
	stdout, stderr, status := runSpendForTest("-categories", rules, export)
	if status != 0 || !strings.HasPrefix(stdout, "Spending report\n") {
		t.Fatalf("spend with usable files gave status %d and printed %q: %s", status, stdout, stderr)
	}

	tests := []struct {
		name string
		args []string
	}{
		{"no arguments", nil},
		{"no categories", []string{export}},
		{"no export", []string{"-categories", rules}},
		{"two exports", []string{"-categories", rules, export, export}},
		{"unknown format", []string{"-categories", rules, "-format", "xml", export}},
		{"categories file missing", []string{"-categories", missing, export}},
		{"export file missing", []string{"-categories", rules, missing}},
		{"categories file with another header", []string{"-categories", export, export}},
		{"export with another header", []string{"-categories", rules, rules}},
		{"export broken after a good row", []string{"-categories", rules, unclosed}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr, status := runSpendForTest(tt.args...)
			if status == 0 {
				t.Error("spend gave status 0")
			}
			if stdout != "" {
				t.Errorf("spend printed %q to standard output, want nothing", stdout)
			}
			if stderr == "" {
				t.Error("spend printed no message to standard error")
			}
		})
	}
}

// TestSpendProgram builds the program and starts it, to see that main passes on
// the command line, both outputs and the exit status.
func TestSpendProgram(t *testing.T) {
	program := filepath.Join(t.TempDir(), "spend")
	if out, err := exec.Command("go", "build", "-buildvcs=false", "-o", program, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	dir := filepath.Join("..", "..", "samples", "bad-rows")
	rules := filepath.Join(dir, "categories.csv")
	want, err := os.ReadFile(filepath.Join(dir, "report.txt"))
	if err != nil {
		t.Fatal(err)
	}

	t.Run("prints the report", func(t *testing.T) {
		var stdout, stderr strings.Builder
		cmd := exec.Command(program, "-categories", rules, filepath.Join(dir, "export.csv"))
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			t.Fatalf("spend: %v\n%s", err, stderr.String())
		}
		if stdout.String() != string(want) {
			t.Errorf("spend printed\n%s\nwant\n%s", stdout.String(), want)
		}
	})

	t.Run("fails when the export is missing", func(t *testing.T) {
		var stdout, stderr strings.Builder
		cmd := exec.Command(program, "-categories", rules, filepath.Join(t.TempDir(), "missing.csv"))
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		err := cmd.Run()
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Errorf("spend ended with %v, want an exit status that is not 0", err)
		}
		if stdout.String() != "" {
			t.Errorf("spend printed %q to standard output, want nothing", stdout.String())
		}
		if stderr.String() == "" {
			t.Error("spend printed no message to standard error")
		}
	})
}
