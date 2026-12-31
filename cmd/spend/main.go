// Command spend says what a bank export spent each month, by category.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/lioneljmorrison/spend-report/internal/categories"
	"github.com/lioneljmorrison/spend-report/internal/export"
	"github.com/lioneljmorrison/spend-report/internal/report"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("spend", flag.ContinueOnError)
	flags.SetOutput(stderr)
	categoriesPath := flags.String("categories", "", "path to the categories file")
	format := flags.String("format", "text", "report format")
	if err := flags.Parse(args); err != nil {
		return 2
	}

	if *categoriesPath == "" {
		fmt.Fprintln(stderr, "spend: -categories is required")
		return 2
	}
	switch *format {
	case "text", "csv", "json":
	default:
		fmt.Fprintf(stderr, "spend: unsupported format %q\n", *format)
		return 2
	}
	if flags.NArg() != 1 {
		fmt.Fprintln(stderr, "spend: expected exactly one export.csv argument")
		return 2
	}
	exportPath := flags.Arg(0)

	rulesFile, err := os.Open(*categoriesPath)
	if err != nil {
		fmt.Fprintf(stderr, "spend: %v\n", err)
		return 1
	}
	defer rulesFile.Close()

	rules, err := categories.ReadRules(rulesFile)
	if err != nil {
		fmt.Fprintf(stderr, "spend: %v\n", err)
		return 1
	}

	exportFile, err := os.Open(exportPath)
	if err != nil {
		fmt.Fprintf(stderr, "spend: %v\n", err)
		return 1
	}
	defer exportFile.Close()

	tx, skipped, err := export.Read(exportFile)
	if err != nil {
		fmt.Fprintf(stderr, "spend: %v\n", err)
		return 1
	}

	categories.Assign(rules, tx)
	months := report.ByMonth(tx)
	switch *format {
	case "csv":
		err = report.WriteCSV(stdout, months)
	case "json":
		err = report.WriteJSON(stdout, months, skipped)
	default:
		err = report.WriteText(stdout, months, skipped)
	}
	if err != nil {
		fmt.Fprintf(stderr, "spend: %v\n", err)
		return 1
	}
	return 0
}
