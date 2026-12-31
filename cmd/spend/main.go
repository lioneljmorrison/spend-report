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
	format := flag.String("format", "text", "report format (text)")
	flag.Parse()

	if *format != "text" {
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

	text := report.Text(spending.ByMonth(transactions, rules), skipped)
	if _, err := os.Stdout.WriteString(text); err != nil {
		fmt.Fprintf(os.Stderr, "spend: %v\n", err)
		os.Exit(1)
	}
}
