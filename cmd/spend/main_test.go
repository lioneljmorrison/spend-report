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

// With this variable set, TestCommand runs the command itself, so that the
// test can see its real output and exit code.
const asCommand = "SPEND_TEST_AS_COMMAND"

const skippedInSample = `Skipped rows
  line 3: bad date "2026-04-31"
  line 5: bad amount "1,204.50"
  line 6: expected 3 columns, found 2
`

func samplePath(name, file string) string {
	return filepath.Join("..", "..", "samples", name, file)
}

func readSample(t *testing.T, name, file string) string {
	t.Helper()
	b, err := os.ReadFile(samplePath(name, file))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// amountLine is a category or total line of the text report.
func amountLine(name, amount string) string {
	return fmt.Sprintf("  %-20s%12s\n", name, amount)
}

func writeFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "input.csv")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// checkRun runs the command and expects it to succeed with this output.
func checkRun(t *testing.T, args []string, wantOut, wantErr string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := run(args, &stdout, &stderr); code != 0 {
		t.Fatalf("run returned %d, stderr %q", code, stderr.String())
	}
	if stdout.String() != wantOut {
		t.Errorf("stdout:\n got %q\nwant %q", stdout.String(), wantOut)
	}
	if stderr.String() != wantErr {
		t.Errorf("stderr:\n got %q\nwant %q", stderr.String(), wantErr)
	}
}

func TestRunSamples(t *testing.T) {
	formats := []struct {
		format, file string
	}{
		{"text", "report.txt"},
		{"csv", "report.csv"},
		{"json", "report.json"},
	}
	for _, name := range []string{"one-month", "refunds", "bad-rows"} {
		for _, f := range formats {
			t.Run(name+" "+f.format, func(t *testing.T) {
				wantErr := ""
				if name == "bad-rows" && f.format == "csv" {
					wantErr = skippedInSample // the CSV itself has no place for them
				}
				args := []string{"-categories", samplePath(name, "categories.csv"), "-format", f.format, samplePath(name, "export.csv")}
				checkRun(t, args, readSample(t, name, f.file), wantErr)
			})
		}
	}
}

func TestRunDefaultsToText(t *testing.T) {
	for _, name := range []string{"refunds", "bad-rows"} {
		t.Run(name, func(t *testing.T) {
			args := []string{"-categories", samplePath(name, "categories.csv"), samplePath(name, "export.csv")}
			checkRun(t, args, readSample(t, name, "report.txt"), "")
		})
	}
}

func TestRunTextSkippedRowsBeforeAllMonths(t *testing.T) {
	categories := writeFile(t, "Match,Category\nmint,Tea\nmetro,Travel\n")
	export := writeFile(t, "Date,Description,Amount\n"+
		"2027-02-03,Metro,-1.20\n"+
		"soon,Mint,-4.00\n"+
		"2027-01-02,Mint,-3.40\n"+
		"2027-02-04,Metro,unknown\n")
	want := "Spending report\n" +
		"\n2027-01\n" + amountLine("Tea", "3.40") + amountLine("Total", "3.40") +
		"\n2027-02\n" + amountLine("Travel", "1.20") + amountLine("Total", "1.20") +
		"\nSkipped rows\n  line 3: bad date \"soon\"\n  line 5: bad amount \"unknown\"\n" +
		"\nAll months\n" + amountLine("Tea", "3.40") + amountLine("Travel", "1.20") + amountLine("Total", "4.60")
	t.Run("default", func(t *testing.T) {
		checkRun(t, []string{"-categories", categories, export}, want, "")
	})
	t.Run("explicit text", func(t *testing.T) {
		checkRun(t, []string{"-categories", categories, "-format", "text", export}, want, "")
	})
}

// All months is for an export that lists more than one month. A month with
// only zero amounts, only income or only skipped rows is not listed, so it
// does not count.
func TestRunAllMonthsOnlyForSeveralMonths(t *testing.T) {
	categories := writeFile(t, "Match,Category\nmint,Tea\nmetro,Travel\npayroll,Income\n")
	travelFeb := "\n2027-02\n" + amountLine("Travel", "1.20") + amountLine("Total", "1.20")
	tests := []struct {
		name, rows, want string
	}{
		{
			"one month",
			"2027-02-03,Metro,-1.20\n",
			"Spending report\n" + travelFeb,
		},
		{
			"a month with only zero amounts",
			"2027-01-02,Mint,0.00\n2027-02-03,Metro,-1.20\n",
			"Spending report\n" + travelFeb,
		},
		{
			"a month with only income",
			"2027-01-28,Acme Payroll,2100.00\n2027-02-03,Metro,-1.20\n",
			"Spending report\n" + travelFeb,
		},
		{
			"a month with only skipped rows",
			"2027-01-28,Mint,ten\n2027-02-03,Metro,-1.20\n",
			"Spending report\n" + travelFeb + "\nSkipped rows\n  line 2: bad amount \"ten\"\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			export := writeFile(t, "Date,Description,Amount\n"+tt.rows)
			checkRun(t, []string{"-categories", categories, export}, tt.want, "")
		})
	}
}

// Even when no row can be read, the command says so and succeeds.
func TestRunOnlyBadRows(t *testing.T) {
	export := writeFile(t, "Date,Description,Amount\nsoon,Corner Cafe,-1.00\n")
	categories := samplePath("bad-rows", "categories.csv")
	const skipped = "Skipped rows\n  line 2: bad date \"soon\"\n"
	t.Run("text", func(t *testing.T) {
		checkRun(t, []string{"-categories", categories, export}, "Spending report\n\n"+skipped, "")
	})
	t.Run("csv", func(t *testing.T) {
		checkRun(t, []string{"-categories", categories, "-format", "csv", export}, "month,category,amount\n", skipped)
	})
}

func TestRunRefuses(t *testing.T) {
	export := samplePath("bad-rows", "export.csv")
	categories := samplePath("bad-rows", "categories.csv")
	missing := filepath.Join(t.TempDir(), "missing.csv")
	notExport := writeFile(t, "Date,Description\n2026-05-01,Corner Cafe\n")
	badCategories := writeFile(t, "Match,Category\ngreenway\n")
	tests := []struct {
		name    string
		args    []string
		message string // what stderr must contain
	}{
		{"no arguments", nil, ""},
		{"no categories", []string{export}, ""},
		{"no export", []string{"-categories", categories}, ""},
		{"two exports", []string{"-categories", categories, export, export}, ""},
		{"format after the export", []string{"-categories", categories, export, "-format", "csv"}, ""},
		{"unknown format", []string{"-categories", categories, "-format", "xml", export}, ""},
		{"unknown flag", []string{"-categories", categories, "-colour", export}, ""},
		{"missing export", []string{"-categories", categories, missing}, missing},
		{"missing categories", []string{"-categories", missing, export}, missing},
		{"export is a directory", []string{"-categories", categories, t.TempDir()}, ""},
		{"not an export", []string{"-categories", categories, notExport}, "export: not a bank export"},
		{"not an export, as csv", []string{"-categories", categories, "-format", "csv", notExport}, "export: not a bank export"},
		{"bad categories", []string{"-categories", badCategories, export}, "categories: "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := run(tt.args, &stdout, &stderr); code == 0 {
				t.Errorf("run returned 0, want a failure")
			}
			if stdout.Len() != 0 {
				t.Errorf("stdout: got %q, want nothing", stdout.String())
			}
			if stderr.Len() == 0 {
				t.Error("stderr is empty, want a message")
			}
			if !strings.Contains(stderr.String(), tt.message) {
				t.Errorf("stderr: got %q, want it to contain %q", stderr.String(), tt.message)
			}
		})
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) {
	return 0, errors.New("disk full")
}

func TestRunReportsFailedWrite(t *testing.T) {
	for _, format := range []string{"text", "csv", "json"} {
		t.Run(format, func(t *testing.T) {
			var stderr bytes.Buffer
			args := []string{"-categories", samplePath("one-month", "categories.csv"), "-format", format, samplePath("one-month", "export.csv")}
			if code := run(args, brokenWriter{}, &stderr); code == 0 {
				t.Error("run returned 0 although the report was not written")
			}
			if stderr.Len() == 0 {
				t.Error("stderr is empty, want a message")
			}
		})
	}
}

// TestCommand runs the test binary as the command, with the arguments after
// "--", and checks its real output and exit code. In that process the
// function calls main and never returns.
func TestCommand(t *testing.T) {
	if os.Getenv(asCommand) != "" {
		for i, arg := range os.Args {
			if arg == "--" {
				os.Args = append([]string{"spend"}, os.Args[i+1:]...)
				break
			}
		}
		main()
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	start := func(args ...string) (stdout, stderr string, err error) {
		var out, errOut bytes.Buffer
		cmd := exec.Command(self, append([]string{"-test.run=^TestCommand$", "--"}, args...)...)
		cmd.Env = append(os.Environ(), asCommand+"=1")
		cmd.Stdout, cmd.Stderr = &out, &errOut
		err = cmd.Run()
		return out.String(), errOut.String(), err
	}

	t.Run("bad rows do not fail it", func(t *testing.T) {
		stdout, stderr, err := start("-categories", samplePath("bad-rows", "categories.csv"), "-format", "csv", samplePath("bad-rows", "export.csv"))
		if err != nil {
			t.Fatalf("the command failed: %v, stderr %q", err, stderr)
		}
		if want := readSample(t, "bad-rows", "report.csv"); stdout != want {
			t.Errorf("stdout:\n got %q\nwant %q", stdout, want)
		}
		if stderr != skippedInSample {
			t.Errorf("stderr:\n got %q\nwant %q", stderr, skippedInSample)
		}
	})
	t.Run("a file that is not an export does", func(t *testing.T) {
		categories := samplePath("bad-rows", "categories.csv")
		stdout, stderr, err := start("-categories", categories, categories)
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("error is %v, want a nonzero exit code", err)
		}
		if stdout != "" {
			t.Errorf("stdout: got %q, want nothing", stdout)
		}
		if !strings.Contains(stderr, "export: not a bank export") {
			t.Errorf("stderr: got %q, want it to say the file is not a bank export", stderr)
		}
	})
}
