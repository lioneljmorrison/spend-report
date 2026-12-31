package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func buildSpend(t *testing.T) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "spend")
	if output, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build spend: %v\n%s", err, output)
	}
	return binary
}

func spendSample(sample, name string) string {
	return filepath.Join("..", "..", "samples", sample, name)
}

func writeSpendInput(t *testing.T, name, contents string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSpendSampleReports(t *testing.T) {
	binary := buildSpend(t)
	formats := []struct {
		name string
		args []string
	}{
		{"default", nil},
		{"explicit text", []string{"-format", "text"}},
	}
	for _, sample := range []string{"one-month", "refunds", "bad-rows"} {
		t.Run(sample, func(t *testing.T) {
			want, err := os.ReadFile(spendSample(sample, "report.txt"))
			if err != nil {
				t.Fatal(err)
			}
			want, _, _ = bytes.Cut(want, []byte("\nAll months\n"))
			for _, format := range formats {
				t.Run(format.name, func(t *testing.T) {
					args := []string{"-categories", spendSample(sample, "categories.csv")}
					args = append(args, format.args...)
					args = append(args, spendSample(sample, "export.csv"))
					var stderr bytes.Buffer
					cmd := exec.Command(binary, args...)
					cmd.Stderr = &stderr
					got, err := cmd.Output()
					if err != nil {
						t.Fatalf("spend: %v\n%s", err, stderr.String())
					}
					if !bytes.Equal(got, want) {
						t.Errorf("stdout = %q, want %q", got, want)
					}
				})
			}
		})
	}
}

func TestSpendRefusesUnreadableInputs(t *testing.T) {
	binary := buildSpend(t)
	rules := spendSample("one-month", "categories.csv")
	export := spendSample("one-month", "export.csv")
	missing := t.TempDir()
	badRules := writeSpendInput(t, "rules.csv", "Match,Category\nstall,Snacks\nbroken\n")
	badHeader := writeSpendInput(t, "header.csv", "Date,Description\n2026-05-06,Stall,-2\n")
	badQuote := writeSpendInput(t, "quote.csv",
		"Date,Description,Amount\n2026-05-06,Stall,-2\n2026-05-07,\"Market\n2026-05-08,Stall,-3\n")
	tests := []struct {
		name   string
		rules  string
		export string
		detail string
	}{
		{"missing categories file", filepath.Join(missing, "absent-rules.csv"), export, "absent-rules.csv"},
		{"missing export file", rules, filepath.Join(missing, "absent-export.csv"), "absent-export.csv"},
		{"invalid categories row after a usable rule", badRules, export, "categories: reading row 3:"},
		{"unreadable export header", rules, badHeader, "export: reading header:"},
		{"broken quoting across lines after a usable row", rules, badQuote, "export: reading row:"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stderr bytes.Buffer
			cmd := exec.Command(binary, "-categories", tt.rules, tt.export)
			cmd.Stderr = &stderr
			got, err := cmd.Output()
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatalf("spend error = %v, want nonzero exit", err)
			}
			if len(got) != 0 {
				t.Errorf("stdout = %q, want no report", got)
			}
			if !strings.Contains(stderr.String(), tt.detail) {
				t.Errorf("stderr = %q, want it to include %q", stderr.String(), tt.detail)
			}
		})
	}
}

func TestRunRequiresInputPaths(t *testing.T) {
	rules := spendSample("one-month", "categories.csv")
	export := spendSample("one-month", "export.csv")
	tests := []struct {
		name   string
		args   []string
		detail string
	}{
		{"missing categories option", []string{export}, "-categories"},
		{"no export argument", []string{"-categories", rules}, "export.csv"},
		{"two export arguments", []string{"-categories", rules, export, export}, "export.csv"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if status := run(tt.args, &stdout, &stderr); status == 0 {
				t.Error("run succeeded with missing or extra input paths")
			}
			if stdout.Len() != 0 {
				t.Errorf("stdout = %q, want no report", stdout.String())
			}
			if !strings.Contains(stderr.String(), tt.detail) {
				t.Errorf("stderr = %q, want it to include %q", stderr.String(), tt.detail)
			}
		})
	}
}

func TestRunPrintsSkippedRowsWithoutMonths(t *testing.T) {
	rules := spendSample("one-month", "categories.csv")
	export := writeSpendInput(t, "export.csv",
		"Date,Description,Amount\n2026-05-01,Market,none\n\n2026-05-02,Stall\n")
	var stdout, stderr bytes.Buffer
	if status := run([]string{"-categories", rules, export}, &stdout, &stderr); status != 0 {
		t.Fatalf("run status = %d: %s", status, stderr.String())
	}
	const want = "Spending report\n\nSkipped rows\n" +
		"  line 2: bad amount \"none\"\n" +
		"  line 4: expected 3 columns, found 2\n"
	if stdout.String() != want {
		t.Errorf("stdout = %q, want %q", stdout.String(), want)
	}
}

type failingSpendOutput struct {
	err error
}

func (w failingSpendOutput) Write([]byte) (int, error) {
	return 0, w.err
}

func TestRunReportsOutputFailure(t *testing.T) {
	want := errors.New("output interrupted")
	for _, sample := range []string{"one-month", "bad-rows"} {
		t.Run(sample, func(t *testing.T) {
			args := []string{"-categories", spendSample(sample, "categories.csv"), spendSample(sample, "export.csv")}
			var stderr bytes.Buffer
			if status := run(args, failingSpendOutput{want}, &stderr); status == 0 {
				t.Error("run reported success after its output failed")
			}
			if !strings.Contains(stderr.String(), want.Error()) {
				t.Errorf("stderr = %q, want it to include %q", stderr.String(), want)
			}
		})
	}
}
