// Command spend says what a bank export spent each month, by category.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/lioneljmorrison/spend-report/category"
	"github.com/lioneljmorrison/spend-report/export"
	"github.com/lioneljmorrison/spend-report/report"
)

func main() {
	run := func(args []string, stdout, stderr io.Writer) error {
		fs := flag.NewFlagSet("spend", flag.ContinueOnError)
		fs.SetOutput(stderr)
		categoriesPath := fs.String("categories", "", "path to the categories CSV file")
		format := fs.String("format", "text", "report format (text, csv or json)")
		if err := fs.Parse(args); err != nil {
			return err
		}
		if *categoriesPath == "" {
			return errors.New("missing -categories flag")
		}
		var writeReport func(io.Writer, []report.Month, []export.SkippedRow) error
		switch *format {
		case "text":
			writeReport = report.WriteText
		case "csv":
			writeReport = func(w io.Writer, months []report.Month, _ []export.SkippedRow) error {
				return report.WriteCSV(w, months)
			}
		case "json":
			writeReport = report.WriteJSON
		default:
			return fmt.Errorf("unsupported format %q", *format)
		}
		if fs.NArg() != 1 {
			return errors.New("expected exactly one export file")
		}

		categoriesFile, err := os.Open(*categoriesPath)
		if err != nil {
			return err
		}
		defer categoriesFile.Close()
		rules, err := category.ReadRules(categoriesFile)
		if err != nil {
			return err
		}

		exportFile, err := os.Open(fs.Arg(0))
		if err != nil {
			return err
		}
		defer exportFile.Close()
		transactions, skipped, err := export.Read(exportFile)
		if err != nil {
			return err
		}

		spends := make([]report.Spend, 0, len(transactions))
		for _, tx := range transactions {
			spends = append(spends, report.Spend{
				Date:     tx.Date,
				Category: category.Find(rules, tx.Description),
				Amount:   tx.Amount,
			})
		}
		months, err := report.ByMonth(spends)
		if err != nil {
			return err
		}

		// A closed stdout pipe should come back as a write error instead of
		// terminating the process on SIGPIPE.
		signal.Ignore(syscall.SIGPIPE)
		return writeReport(stdout, months, skipped)
	}

	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		fmt.Fprintf(os.Stderr, "spend: %v\n", err)
		os.Exit(1)
	}
}
