// Command spend says what a bank export spent each month, by category.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/lioneljmorrison/spend-report/internal/bankexport"
	"github.com/lioneljmorrison/spend-report/internal/categories"
	"github.com/lioneljmorrison/spend-report/internal/report"
	"github.com/lioneljmorrison/spend-report/internal/spending"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run executes the spend command and returns its exit status.
func run(args []string, stdout, stderr io.Writer) int {
	if err := spend(args, stdout, stderr); err != nil {
		fmt.Fprintf(stderr, "spend: %v\n", err)
		return 1
	}
	return 0
}

func spend(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("spend", flag.ContinueOnError)
	fs.SetOutput(stderr)
	categoriesPath := fs.String("categories", "", "CSV file of category rules")
	format := fs.String("format", "text", "report format: text, csv or json")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *categoriesPath == "" {
		return errors.New("missing -categories")
	}
	switch *format {
	case "text", "csv", "json":
	default:
		return fmt.Errorf("unsupported format %q", *format)
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("expected one export CSV file, got %d", fs.NArg())
	}

	rulesFile, err := os.Open(*categoriesPath)
	if err != nil {
		return fmt.Errorf("open categories: %w", err)
	}
	defer rulesFile.Close()
	rules, err := categories.Read(rulesFile)
	if err != nil {
		return fmt.Errorf("read categories: %w", err)
	}

	exportFile, err := os.Open(fs.Arg(0))
	if err != nil {
		return fmt.Errorf("open export: %w", err)
	}
	defer exportFile.Close()
	transactions, skipped, err := bankexport.Read(exportFile)
	if err != nil {
		return fmt.Errorf("read export: %w", err)
	}

	categorised := make([]spending.Transaction, 0, len(transactions))
	for _, tx := range transactions {
		categorised = append(categorised, spending.Transaction{
			Date:        tx.Date,
			Category:    categories.Find(rules, tx.Description),
			AmountCents: tx.AmountCents,
		})
	}
	months := spending.ByMonth(categorised)
	var out string
	switch *format {
	case "csv":
		var err error
		out, err = report.CSV(months)
		if err != nil {
			return fmt.Errorf("build report: %w", err)
		}
	case "json":
		var err error
		out, err = report.JSON(months, skipped)
		if err != nil {
			return fmt.Errorf("build report: %w", err)
		}
	default:
		out = report.Text(months, skipped)
	}
	if _, err := io.WriteString(stdout, out); err != nil {
		return fmt.Errorf("write report: %w", err)
	}
	return nil
}
