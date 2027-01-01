package main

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

// TestSpendProcess does nothing under a normal test run. Each test runs the
// command by starting this test binary again with SPEND_RUN_MAIN=1, so the
// status that is checked is the one the program exits with; "go run" exits
// with status 1 for any failure and would hide the real status.
func TestSpendProcess(t *testing.T) {
	if os.Getenv("SPEND_RUN_MAIN") != "1" {
		return
	}
	for i, arg := range os.Args {
		if arg == "--" {
			os.Args = append([]string{"spend"}, os.Args[i+1:]...)
			break
		}
	}
	main()
	os.Exit(0)
}

// startSpend runs the command with args, writes its standard output to stdout,
// and returns its standard error and the status it exited with.
func startSpend(t *testing.T, stdout io.Writer, args ...string) (stderr string, status int) {
	t.Helper()
	var errOut bytes.Buffer
	cmd := exec.Command(os.Args[0], append([]string{"-test.run=^TestSpendProcess$", "--"}, args...)...)
	cmd.Env = append(os.Environ(), "SPEND_RUN_MAIN=1")
	cmd.Stdout = stdout
	cmd.Stderr = &errOut
	err := cmd.Run()
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		t.Fatal(err)
	}
	return errOut.String(), cmd.ProcessState.ExitCode()
}

func runSpend(t *testing.T, args ...string) (stdout, stderr string, status int) {
	t.Helper()
	var out bytes.Buffer
	stderr, status = startSpend(t, &out, args...)
	return out.String(), stderr, status
}

func checkReport(t *testing.T, want string, args ...string) {
	t.Helper()
	stdout, stderr, status := runSpend(t, args...)
	if status != 0 {
		t.Fatalf("spend %q exited with status %d, want 0; stderr: %s", args, status, stderr)
	}
	if stdout != want {
		t.Errorf("spend %q printed:\n%s\nwant:\n%s", args, stdout, want)
	}
}

// writeInput puts content in a new file and returns its path. With no content
// the file is not made, so the path leads nowhere.
func writeInput(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if content == "" {
		return path
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

const (
	goodCategories = "Match,Category\ntile,Home\npayroll,Income\n"
	goodExport     = "Date,Description,Amount\n2026-06-01,Tile Shop,-7.05\n"
	goodReport     = "Spending report\n\n2026-06\n" +
		"  Home                        7.05\n" +
		"  Total                       7.05\n"
)

func TestSpendPrintsSampleReports(t *testing.T) {
	for _, sample := range []string{"one-month", "bad-rows", "refunds"} {
		t.Run(sample, func(t *testing.T) {
			dir := filepath.Join("..", "..", "samples", sample)
			categories := filepath.Join(dir, "categories.csv")
			exportFile := filepath.Join(dir, "export.csv")
			reference, err := os.ReadFile(filepath.Join(dir, "report.txt"))
			if err != nil {
				t.Fatal(err)
			}
			want := string(reference)

			checkReport(t, want, "-categories", categories, exportFile)
			checkReport(t, want, "-categories", categories, "-format", "text", exportFile)
		})
	}
}

func TestSpendEndsWithAllMonths(t *testing.T) {
	categories := writeInput(t, "rules.csv", goodCategories)

	t.Run("after the skipped rows", func(t *testing.T) {
		exportFile := writeInput(t, "bank.csv", "Date,Description,Amount\n"+
			"2026-07-02,Tile Shop,2.00\n"+
			"2026-06-01,Tile Shop,-7.05\n"+
			"2026-06-31,Tile Shop,-1.00\n"+
			"2026-06-03,Corner Cafe,-3.25\n"+
			"2026-07-05,Acme Payroll,900\n")
		want := "Spending report\n" +
			"\n2026-06\n" +
			"  Home" + strings.Repeat(" ", 24) + "7.05\n" +
			"  Other" + strings.Repeat(" ", 23) + "3.25\n" +
			"  Total" + strings.Repeat(" ", 22) + "10.30\n" +
			"\n2026-07\n" +
			"  Home" + strings.Repeat(" ", 23) + "-2.00\n" +
			"  Total" + strings.Repeat(" ", 22) + "-2.00\n" +
			"\nSkipped rows\n" +
			"  line 4: bad date \"2026-06-31\"\n" +
			"\nAll months\n" +
			"  Home" + strings.Repeat(" ", 24) + "5.05\n" +
			"  Other" + strings.Repeat(" ", 23) + "3.25\n" +
			"  Total" + strings.Repeat(" ", 23) + "8.30\n"
		checkReport(t, want, "-categories", categories, exportFile)
	})
	t.Run("not when the other month has only income", func(t *testing.T) {
		exportFile := writeInput(t, "bank.csv", goodExport+"2026-07-05,Acme Payroll,900\n")
		checkReport(t, goodReport, "-categories", categories, exportFile)
	})
	t.Run("with a sum no single month could hold", func(t *testing.T) {
		exportFile := writeInput(t, "bank.csv", "Date,Description,Amount\n"+
			"2026-06-01,Tile Shop,-92233720368547758.07\n"+
			"2026-07-01,Tile Shop,-92233720368547758.07\n")
		stdout, stderr, status := runSpend(t, "-categories", categories, exportFile)
		if status != 0 {
			t.Fatalf("exited with status %d, want 0; stderr: %s", status, stderr)
		}
		if want := " 184467440737095516.14\n"; !strings.HasSuffix(stdout, want) {
			t.Errorf("printed:\n%s\nwant a last line ending with%s", stdout, want)
		}
	})
}

func TestSpendReportsSkippedRowsWithoutSpending(t *testing.T) {
	categories := writeInput(t, "rules.csv", goodCategories)

	t.Run("income and a bad row", func(t *testing.T) {
		exportFile := writeInput(t, "bank.csv", "Date,Description,Amount\n"+
			"2026-06-01,Acme Payroll,900\n"+
			"2026-06-02,Tile Shop,seven\n")
		want := "Spending report\n\nSkipped rows\n  line 3: bad amount \"seven\"\n"
		checkReport(t, want, "-categories", categories, exportFile)
	})
	t.Run("only income", func(t *testing.T) {
		exportFile := writeInput(t, "bank.csv", "Date,Description,Amount\n2026-06-01,Acme Payroll,900\n")
		checkReport(t, "Spending report\n", "-categories", categories, exportFile)
	})
}

func TestSpendFailsWithStatusOne(t *testing.T) {
	cases := []struct {
		name       string
		categories string
		export     string
	}{
		{"missing categories file", "", goodExport},
		{"missing export file", goodCategories, ""},
		{"categories header is wrong", "Match\ntile\n", goodExport},
		{"export header is wrong", goodCategories, "Date,Amount\n2026-06-01,-7.05\n"},
		{
			"sum is too large to be exact",
			goodCategories,
			goodExport + "2026-06-02,Tile Shop,-92233720368547758.07\n",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// The same command works with good files, so the failure below comes
			// from the one bad input.
			checkReport(t, goodReport,
				"-categories", writeInput(t, "rules.csv", goodCategories), writeInput(t, "bank.csv", goodExport))

			stdout, stderr, status := runSpend(t,
				"-categories", writeInput(t, "rules.csv", c.categories), writeInput(t, "bank.csv", c.export))
			if status != 1 {
				t.Errorf("exited with status %d, want 1; stderr: %s", status, stderr)
			}
			if stdout != "" {
				t.Errorf("printed on standard output:\n%s\nwant nothing", stdout)
			}
			if !strings.HasPrefix(stderr, "spend: ") {
				t.Errorf("standard error is %q, want a message starting with %q", stderr, "spend: ")
			}
		})
	}
}

func TestSpendFailsWhenReportCannotBeWritten(t *testing.T) {
	full, err := os.OpenFile("/dev/full", os.O_WRONLY, 0)
	if err != nil {
		t.Skipf("no device that refuses writes: %v", err)
	}
	defer full.Close()

	categories := writeInput(t, "rules.csv", goodCategories)
	exportFile := writeInput(t, "bank.csv", goodExport)
	checkReport(t, goodReport, "-categories", categories, exportFile)

	stderr, status := startSpend(t, full, "-categories", categories, exportFile)
	if status != 1 {
		t.Errorf("exited with status %d, want 1; stderr: %s", status, stderr)
	}
	if !strings.HasPrefix(stderr, "spend: ") {
		t.Errorf("standard error is %q, want a message starting with %q", stderr, "spend: ")
	}
}
