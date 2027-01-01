// Command spend says what a bank export spent each month, by category.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/lioneljmorrison/spend-report/export"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run parses the command-line arguments and writes the text spending report
// to stdout. args are the arguments without the program name.
func run(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("spend", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	categoriesPath := flags.String("categories", "", "path of the categories file")
	format := flags.String("format", "text", "report format")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *categoriesPath == "" {
		return fmt.Errorf("spend: -categories is required")
	}
	if *format != "text" {
		return fmt.Errorf("spend: unsupported format %q", *format)
	}
	if flags.NArg() != 1 {
		return fmt.Errorf("spend: want one export file, got %d", flags.NArg())
	}

	rules, err := readRulesFile(*categoriesPath)
	if err != nil {
		return err
	}
	transactions, skipped, err := readExportFile(flags.Arg(0))
	if err != nil {
		return err
	}

	categorised := make([]export.Categorised, 0, len(transactions))
	for _, tx := range transactions {
		categorised = append(categorised, export.Categorised{
			Date:     tx.Date,
			Category: rules.CategoryOf(tx.Description),
			Amount:   tx.Amount,
		})
	}
	months, err := export.ByMonth(categorised)
	if err != nil {
		return err
	}

	report := formatTextReport(months, skipped)
	n, err := io.WriteString(stdout, report)
	if err != nil {
		return err
	}
	if n != len(report) {
		return io.ErrShortWrite
	}
	return nil
}

func readRulesFile(path string) (export.Rules, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("spend: categories: %w", err)
	}
	defer f.Close()
	rules, err := export.ReadRules(f)
	if err != nil {
		return nil, err
	}
	return rules, nil
}

func readExportFile(path string) ([]export.Transaction, []export.Skipped, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, fmt.Errorf("spend: export: %w", err)
	}
	defer f.Close()
	transactions, skipped, err := export.ReadWithSkipped(f)
	if err != nil {
		return nil, nil, err
	}
	return transactions, skipped, nil
}

func formatTextReport(months []export.MonthSpending, skipped []export.Skipped) string {
	var b strings.Builder
	b.WriteString("Spending report\n\n")
	for i, month := range months {
		b.WriteString(month.Month)
		b.WriteByte('\n')
		for _, c := range month.Categories {
			writeTextLine(&b, c.Category, formatCents(c.Amount))
		}
		writeTextLine(&b, "Total", formatCents(month.Total))
		if i+1 < len(months) || len(skipped) > 0 {
			b.WriteByte('\n')
		}
	}
	if len(skipped) > 0 {
		b.WriteString("Skipped rows\n")
		for _, s := range skipped {
			fmt.Fprintf(&b, "  line %d: %s\n", s.Line, s.Reason)
		}
	}
	return b.String()
}

func writeTextLine(b *strings.Builder, name, amount string) {
	fmt.Fprintf(b, "  %-20s%12s\n", name, amount)
}

// formatCents formats an exact amount in cents with two digits after the
// point, using integer arithmetic only.
func formatCents(cents int64) string {
	neg := cents < 0
	var u uint64
	if neg {
		u = uint64(-(cents + 1)) + 1
	} else {
		u = uint64(cents)
	}
	s := fmt.Sprintf("%d.%02d", u/100, u%100)
	if neg {
		return "-" + s
	}
	return s
}
