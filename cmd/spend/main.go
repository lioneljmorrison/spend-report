// Command spend says what a bank export spent each month, by category.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/lioneljmorrison/spend-report/category"
	"github.com/lioneljmorrison/spend-report/export"
	"github.com/lioneljmorrison/spend-report/report"
	"github.com/lioneljmorrison/spend-report/spending"
)

func main() {
	categoriesPath := flag.String("categories", "", "path to the category rules CSV")
	format := flag.String("format", "text", "report format (text)")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "Usage: spend -categories categories.csv [-format text] export.csv\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	if err := run(*categoriesPath, *format, flag.Args()); err != nil {
		fmt.Fprintf(os.Stderr, "spend: %v\n", err)
		os.Exit(1)
	}
}

func run(categoriesPath, format string, args []string) error {
	if categoriesPath == "" {
		return fmt.Errorf("missing -categories")
	}
	if format != "text" {
		return fmt.Errorf("unsupported format %q", format)
	}
	if len(args) != 1 {
		return fmt.Errorf("expected one export file, found %d", len(args))
	}

	rulesFile, err := os.Open(categoriesPath)
	if err != nil {
		return err
	}
	defer rulesFile.Close()
	rules, err := category.Read(rulesFile)
	if err != nil {
		return err
	}

	exportFile, err := os.Open(args[0])
	if err != nil {
		return err
	}
	defer exportFile.Close()
	transactions, skipped, err := export.Read(exportFile)
	if err != nil {
		return err
	}

	entries := make([]spending.Entry, 0, len(transactions))
	for _, t := range transactions {
		entries = append(entries, spending.Entry{
			Transaction: t,
			Category:    rules.Category(t),
		})
	}
	months := spending.ByMonth(entries)
	if err := report.Text(os.Stdout, months, skipped); err != nil {
		return err
	}
	return report.Totals(os.Stdout, months)
}
