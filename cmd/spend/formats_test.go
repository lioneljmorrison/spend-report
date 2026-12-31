package main

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type categoryForTest struct {
	Category string
	Amount   string
}

type monthForTest struct {
	Month      string
	Categories []categoryForTest
	Total      string
}

type skippedForTest struct {
	Line   int
	Reason string
}

type reportForTest struct {
	Months  []monthForTest
	Skipped []skippedForTest
}

// failingWriterForTest is an output that cannot be written to.
type failingWriterForTest struct{}

func (failingWriterForTest) Write([]byte) (int, error) {
	return 0, errors.New("the disk is full")
}

func TestSpendPrintsSampleReportsAsCSVAndJSON(t *testing.T) {
	for _, sample := range []string{"one-month", "bad-rows", "refunds"} {
		for _, format := range []string{"csv", "json"} {
			t.Run(sample+" "+format, func(t *testing.T) {
				dir := filepath.Join("..", "..", "samples", sample)
				want, err := os.ReadFile(filepath.Join(dir, "report."+format))
				if err != nil {
					t.Fatal(err)
				}
				stdout, stderr, status := runSpendForTest(
					"-categories", filepath.Join(dir, "categories.csv"),
					"-format", format,
					filepath.Join(dir, "export.csv"))
				if status != 0 {
					t.Fatalf("spend gave status %d: %s", status, stderr)
				}
				if stdout != string(want) {
					t.Errorf("spend printed\n%s\nwant\n%s", stdout, want)
				}
			})
		}
	}
}

func TestSpendKeepsTextInCSVAndJSON(t *testing.T) {
	const food = `Food, "fun" & more`
	rules := writeTestFile(t, "categories.csv", "Match,Category\n"+
		`greenway,"Food, ""fun"" & more"`+"\n"+
		"payroll,Income\n")
	export := writeTestFile(t, "export.csv", "Date,Description,Amount\n"+
		"2026-06-07,Harbour Books,-3.5\n"+
		`2026-05-03,Harbour Books,"5"" 50%d\n"`+"\n"+
		"2026-05-02,Greenway Grocers,-12.00\n"+
		` 2026\05\04 ,Harbour Books,-1.00`+"\n"+
		"2026-06-08,Greenway Grocers,4.00\n"+
		"2026-07-01,Acme Payroll,2100.00\n")

	t.Run("csv", func(t *testing.T) {
		stdout, stderr, status := runSpendForTest("-categories", rules, "-format", "csv", export)
		if status != 0 {
			t.Fatalf("spend gave status %d: %s", status, stderr)
		}
		got, err := csv.NewReader(strings.NewReader(stdout)).ReadAll()
		if err != nil {
			t.Fatalf("read the CSV report: %v\n%s", err, stdout)
		}
		want := [][]string{
			{"month", "category", "amount"},
			{"2026-05", food, "12.00"},
			{"2026-06", "Other", "3.50"},
			{"2026-06", food, "-4.00"},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("rows of the CSV report are %q, want %q", got, want)
		}
	})

	t.Run("json", func(t *testing.T) {
		stdout, stderr, status := runSpendForTest("-categories", rules, "-format", "json", export)
		if status != 0 {
			t.Fatalf("spend gave status %d: %s", status, stderr)
		}
		var got reportForTest
		if err := json.Unmarshal([]byte(stdout), &got); err != nil {
			t.Fatalf("read the JSON report: %v\n%s", err, stdout)
		}
		want := reportForTest{
			Months: []monthForTest{
				{"2026-05", []categoryForTest{{food, "12.00"}}, "12.00"},
				{"2026-06", []categoryForTest{{"Other", "3.50"}, {food, "-4.00"}}, "-0.50"},
			},
			Skipped: []skippedForTest{
				{3, `bad amount "5" 50%d\n"`},
				{5, `bad date "2026\05\04"`},
			},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("the JSON report holds %v, want %v", got, want)
		}
	})
}

func TestSpendPrintsNoPartOfCSVOrJSONWhenItFails(t *testing.T) {
	rules := writeTestFile(t, "categories.csv", "Match,Category\ngreenway,Groceries\n")
	export := writeTestFile(t, "export.csv", "Date,Description,Amount\n2026-05-02,Greenway Grocers,-12.00\n")
	unclosed := writeTestFile(t, "unclosed.csv", "Date,Description,Amount\n"+
		"2026-05-02,Greenway Grocers,-12.00\n"+
		"2026-05-03,\"Greenway Grocers,-7.00\n")
	missing := filepath.Join(t.TempDir(), "missing.csv")

	for _, format := range []string{"csv", "json"} {
		t.Run(format, func(t *testing.T) {
			// The same format works when nothing is wrong with the files.
			stdout, stderr, status := runSpendForTest("-categories", rules, "-format", format, export)
			if status != 0 || !strings.Contains(stdout, "Groceries") {
				t.Fatalf("spend with usable files gave status %d and printed %q: %s", status, stdout, stderr)
			}

			for _, bad := range []string{unclosed, missing} {
				stdout, stderr, status := runSpendForTest("-categories", rules, "-format", format, bad)
				if status == 0 {
					t.Errorf("spend with %s gave status 0", filepath.Base(bad))
				}
				if stdout != "" {
					t.Errorf("spend with %s printed %q to standard output, want nothing", filepath.Base(bad), stdout)
				}
				if stderr == "" {
					t.Errorf("spend with %s printed no message to standard error", filepath.Base(bad))
				}
			}
		})
	}
}

func TestSpendFailsWhenTheReportCannotBeWritten(t *testing.T) {
	dir := filepath.Join("..", "..", "samples", "bad-rows")
	for _, format := range []string{"text", "csv", "json"} {
		t.Run(format, func(t *testing.T) {
			var stderr strings.Builder
			status := run([]string{
				"-categories", filepath.Join(dir, "categories.csv"),
				"-format", format,
				filepath.Join(dir, "export.csv"),
			}, failingWriterForTest{}, &stderr)
			if status != 1 {
				t.Errorf("spend gave status %d, want 1", status)
			}
			if !strings.Contains(stderr.String(), "the disk is full") {
				t.Errorf("spend printed %q to standard error, want the reason the write failed", stderr.String())
			}
		})
	}
}
