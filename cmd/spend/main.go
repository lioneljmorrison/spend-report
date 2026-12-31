// Command spend says what a bank export spent each month, by category.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/lioneljmorrison/spend-report/internal/report"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// fail writes the error to stderr and returns the command's exit code.
func fail(stderr io.Writer, err error) int {
	fmt.Fprintf(stderr, "spend: %v\n", err)
	return 1
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("spend", flag.ContinueOnError)
	fs.SetOutput(stderr)
	categories := fs.String("categories", "", "path to the categories CSV file")
	format := fs.String("format", "text", "report format: text, csv or json")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: spend -categories categories.csv [-format text|csv|json] export.csv")
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		// The flag package has already written the error and usage to stderr.
		return 1
	}
	if *categories == "" {
		fs.Usage()
		return fail(stderr, fmt.Errorf("missing -categories"))
	}
	if *format != "text" && *format != "csv" && *format != "json" {
		fs.Usage()
		return fail(stderr, fmt.Errorf("unknown format %q: want text, csv or json", *format))
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return fail(stderr, fmt.Errorf("want one export file, got %d", fs.NArg()))
	}

	exportPath := fs.Arg(0)
	exportFile, err := os.Open(exportPath)
	if err != nil {
		return fail(stderr, fmt.Errorf("opening %q: %w", exportPath, err))
	}
	defer exportFile.Close()
	categoriesFile, err := os.Open(*categories)
	if err != nil {
		return fail(stderr, fmt.Errorf("opening %q: %w", *categories, err))
	}
	defer categoriesFile.Close()

	rep, err := report.Build(exportFile, categoriesFile)
	if err != nil {
		return fail(stderr, err)
	}

	var writeErr error
	switch *format {
	case "text":
		writeErr = rep.WriteMonthlyText(stdout)
	case "csv":
		if writeErr = rep.WriteCSV(stdout); writeErr == nil {
			// CSV has no skipped rows: say which rows were left out on stderr,
			// in the same wording as the text report.
			writeErr = rep.WriteSkipped(stderr)
		}
	case "json":
		writeErr = rep.WriteJSON(stdout)
	}
	if writeErr != nil {
		return fail(stderr, writeErr)
	}
	return 0
}
