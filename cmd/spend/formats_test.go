package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestSpendMachineSampleReports(t *testing.T) {
	binary := buildSpend(t)
	for _, sample := range []string{"one-month", "refunds", "bad-rows"} {
		t.Run(sample, func(t *testing.T) {
			for _, format := range []string{"csv", "json"} {
				t.Run(format, func(t *testing.T) {
					want, err := os.ReadFile(spendSample(sample, "report."+format))
					if err != nil {
						t.Fatal(err)
					}
					var stderr bytes.Buffer
					cmd := exec.Command(binary, "-categories", spendSample(sample, "categories.csv"),
						"-format", format, spendSample(sample, "export.csv"))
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

func TestRunRefusesUnsupportedReportFormats(t *testing.T) {
	rules := spendSample("one-month", "categories.csv")
	export := spendSample("one-month", "export.csv")
	tests := []struct {
		name   string
		format string
	}{
		{"unsupported name", "xml"},
		{"empty format", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			status := run([]string{"-categories", rules, "-format", tt.format, export}, &stdout, &stderr)
			if status != 2 {
				t.Errorf("run status = %d, want 2", status)
			}
			if stdout.Len() != 0 {
				t.Errorf("stdout = %q, want no report", stdout.String())
			}
			want := fmt.Sprintf("spend: unsupported format %q\n", tt.format)
			if stderr.String() != want {
				t.Errorf("stderr = %q, want %q", stderr.String(), want)
			}
		})
	}
}

func TestRunReportsMachineOutputFailure(t *testing.T) {
	want := errors.New("output interrupted")
	for _, format := range []string{"csv", "json"} {
		t.Run(format, func(t *testing.T) {
			args := []string{"-categories", spendSample("one-month", "categories.csv"),
				"-format", format, spendSample("one-month", "export.csv")}
			var stderr bytes.Buffer
			if status := run(args, failingSpendOutput{want}, &stderr); status != 1 {
				t.Errorf("run status = %d, want 1", status)
			}
			if !strings.Contains(stderr.String(), want.Error()) {
				t.Errorf("stderr = %q, want it to include %q", stderr.String(), want.Error())
			}
		})
	}
}
