// Command spend says what a bank export spent each month, by category.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/lioneljmorrison/spend-report/bank"
	"github.com/lioneljmorrison/spend-report/category"
	"github.com/lioneljmorrison/spend-report/report"
	"github.com/lioneljmorrison/spend-report/spending"
)

func main() {
	categories := flag.String("categories", "", "path to the categories CSV file")
	format := flag.String("format", "text", "report format (text, csv or json)")
	flag.Parse()

	var makeReport func([]spending.Month, []bank.SkippedRow) (string, error)
	switch *format {
	case "text":
		makeReport = func(months []spending.Month, skipped []bank.SkippedRow) (string, error) {
			return report.Text(months, skipped), nil
		}
	case "csv":
		makeReport = func(months []spending.Month, skipped []bank.SkippedRow) (string, error) {
			return report.CSV(months)
		}
	case "json":
		makeReport = report.JSON
	default:
		fmt.Fprintf(os.Stderr, "spend: unsupported format %q\n", *format)
		os.Exit(1)
	}
	if *categories == "" {
		fmt.Fprintln(os.Stderr, "spend: missing -categories")
		os.Exit(1)
	}
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "spend: expected one export file")
		os.Exit(1)
	}

	rules, err := category.ReadRules(*categories)
	if err != nil {
		fmt.Fprintf(os.Stderr, "spend: %v\n", err)
		os.Exit(1)
	}
	transactions, skipped, err := bank.ReadExport(flag.Arg(0))
	if err != nil {
		fmt.Fprintf(os.Stderr, "spend: %v\n", err)
		os.Exit(1)
	}

	out, err := makeReport(spending.ByMonth(transactions, rules), skipped)
	if err != nil {
		fmt.Fprintf(os.Stderr, "spend: %v\n", err)
		os.Exit(1)
	}
	if _, err := os.Stdout.WriteString(out); err != nil {
		fmt.Fprintf(os.Stderr, "spend: %v\n", err)
		os.Exit(1)
	}
}
