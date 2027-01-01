// Command spend says what a bank export spent each month, by category.
package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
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

// run parses the command-line arguments and writes the spending report in the
// chosen format to stdout. args are the arguments without the program name.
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
	switch *format {
	case "text", "csv", "json":
	default:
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

	var report string
	switch *format {
	case "text":
		report, err = formatTextReport(months, skipped)
		if err != nil {
			return err
		}
	case "csv":
		report, err = formatCSVReport(months)
		if err != nil {
			return err
		}
	case "json":
		report, err = formatJSONReport(months, skipped)
		if err != nil {
			return err
		}
	}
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

func formatTextReport(months []export.MonthSpending, skipped []export.Skipped) (string, error) {
	var b strings.Builder
	b.WriteString("Spending report\n\n")
	hasSection := false
	for _, month := range months {
		if hasSection {
			b.WriteByte('\n')
		}
		hasSection = true
		b.WriteString(month.Month)
		b.WriteByte('\n')
		for _, c := range month.Categories {
			writeTextLine(&b, c.Category, formatCents(c.Amount))
		}
		writeTextLine(&b, "Total", formatCents(month.Total))
	}
	if len(skipped) > 0 {
		if hasSection {
			b.WriteByte('\n')
		}
		hasSection = true
		b.WriteString("Skipped rows\n")
		for _, s := range skipped {
			fmt.Fprintf(&b, "  line %d: %s\n", s.Line, s.Reason)
		}
	}
	if len(months) > 1 {
		categories, total, err := export.AllMonths(months)
		if err != nil {
			return "", err
		}
		if hasSection {
			b.WriteByte('\n')
		}
		b.WriteString("All months\n")
		for _, c := range categories {
			writeTextLine(&b, c.Category, formatCents(c.Amount))
		}
		writeTextLine(&b, "Total", formatCents(total))
	}
	return b.String(), nil
}

func writeTextLine(b *strings.Builder, name, amount string) {
	fmt.Fprintf(b, "  %-20s%12s\n", name, amount)
}

// formatCSVReport writes the header and one row for each category of each
// month, in the order ByMonth gives, using encoding/csv to quote names.
func formatCSVReport(months []export.MonthSpending) (string, error) {
	var b strings.Builder
	w := csv.NewWriter(&b)
	if err := w.Write([]string{"month", "category", "amount"}); err != nil {
		return "", err
	}
	for _, month := range months {
		for _, c := range month.Categories {
			if err := w.Write([]string{month.Month, c.Category, formatCents(c.Amount)}); err != nil {
				return "", err
			}
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return "", err
	}
	return b.String(), nil
}

type jsonReport struct {
	Months  []jsonMonth   `json:"months"`
	Skipped []jsonSkipped `json:"skipped"`
}

type jsonMonth struct {
	Month      string         `json:"month"`
	Categories []jsonCategory `json:"categories"`
	Total      string         `json:"total"`
}

type jsonCategory struct {
	Category string `json:"category"`
	Amount   string `json:"amount"`
}

type jsonSkipped struct {
	Line   int    `json:"line"`
	Reason string `json:"reason"`
}

// formatJSONReport writes the months and skipped rows with two-space indent
// and a trailing newline. Empty lists are always [] rather than null.
func formatJSONReport(months []export.MonthSpending, skipped []export.Skipped) (string, error) {
	report := jsonReport{
		Months:  make([]jsonMonth, 0, len(months)),
		Skipped: make([]jsonSkipped, 0, len(skipped)),
	}
	for _, month := range months {
		jm := jsonMonth{
			Month:      month.Month,
			Categories: make([]jsonCategory, 0, len(month.Categories)),
			Total:      formatCents(month.Total),
		}
		for _, c := range month.Categories {
			jm.Categories = append(jm.Categories, jsonCategory{
				Category: c.Category,
				Amount:   formatCents(c.Amount),
			})
		}
		report.Months = append(report.Months, jm)
	}
	for _, s := range skipped {
		report.Skipped = append(report.Skipped, jsonSkipped{
			Line:   s.Line,
			Reason: s.Reason,
		})
	}

	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(report); err != nil {
		return "", err
	}
	return b.String(), nil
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
