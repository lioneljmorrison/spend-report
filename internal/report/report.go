// Package report builds spending reports from a bank export and categories.
package report

import (
	"bytes"
	"cmp"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"slices"
	"strings"

	"github.com/lioneljmorrison/spend-report/internal/category"
	"github.com/lioneljmorrison/spend-report/internal/export"
	"github.com/lioneljmorrison/spend-report/internal/spending"
)

// Report holds the spending of a bank export and the rows that were skipped.
// Its fields are private; callers use the Write methods.
type Report struct {
	months        []month
	skipped       []export.Skipped
	allCategories []entry
	allTotal      *big.Int
}

type month struct {
	name       string
	categories []entry
	total      *big.Int
}

type entry struct {
	category string
	amount   *big.Int // in cents; positive is spending
}

// Build reads an export and a categories file and adds up spending by month
// and category. Bad rows of the export are kept as skipped rows; a file that
// is not an export, or a categories file that cannot be read in full, is an
// error with a nil report.
func Build(exportCSV, categoriesCSV io.Reader) (*Report, error) {
	txs, skipped, err := export.Read(exportCSV)
	if err != nil {
		return nil, err
	}
	rules, err := category.Read(categoriesCSV)
	if err != nil {
		return nil, fmt.Errorf("categories: %w", err)
	}

	// spending.ByMonth leaves out months whose non-income transactions are all
	// 0.00, and keeps 0.00 categories in the months it does include.
	byMonth := spending.ByMonth(txs, rules)
	rep := &Report{
		months:  make([]month, 0, len(byMonth)),
		skipped: skipped,
	}
	overall := make(map[string]*big.Int)
	for _, sm := range byMonth {
		entries := make([]entry, 0, len(sm.Categories))
		for _, c := range sm.Categories {
			entries = append(entries, entry{category: c.Name, amount: new(big.Int).Set(c.Amount)})
			sum := overall[c.Name]
			if sum == nil {
				sum = new(big.Int)
				overall[c.Name] = sum
			}
			sum.Add(sum, c.Amount)
		}
		rep.months = append(rep.months, month{
			name:       sm.Month,
			categories: entries,
			total:      new(big.Int).Set(sm.Total),
		})
	}
	rep.allCategories, rep.allTotal = sortedEntries(overall)
	return rep, nil
}

// sortedEntries orders categories by decreasing amount, then by name, and
// computes their total. It does not mutate the given amounts.
func sortedEntries(cats map[string]*big.Int) ([]entry, *big.Int) {
	entries := make([]entry, 0, len(cats))
	total := new(big.Int)
	for name, amount := range cats {
		entries = append(entries, entry{category: name, amount: new(big.Int).Set(amount)})
		total.Add(total, amount)
	}
	slices.SortFunc(entries, func(a, b entry) int {
		if c := a.amount.Cmp(b.amount); c != 0 {
			return -c
		}
		return cmp.Compare(a.category, b.category)
	})
	return entries, total
}

// formatCents writes exact cents with two digits after the point.
func formatCents(cents *big.Int) string {
	sign := ""
	if cents.Sign() < 0 {
		sign = "-"
	}
	whole, frac := new(big.Int), new(big.Int)
	whole.QuoRem(new(big.Int).Abs(cents), big.NewInt(100), frac)
	return sign + whole.String() + "." + fmt.Sprintf("%02d", frac.Int64())
}

// writeAll writes s and wraps any error from w.
func writeAll(w io.Writer, s string) error {
	if _, err := io.WriteString(w, s); err != nil {
		return fmt.Errorf("writing the report: %w", err)
	}
	return nil
}

// WriteText writes the complete text report: one section per month, then
// skipped rows if any, then a section adding up all months when there is more
// than one.
func (r *Report) WriteText(w io.Writer) error {
	return r.writeText(w, true)
}

// WriteMonthlyText writes the monthly text report: one section per month, then
// skipped rows if any. Unlike WriteText, it stops before the All months
// summary.
func (r *Report) WriteMonthlyText(w io.Writer) error {
	return r.writeText(w, false)
}

func (r *Report) writeText(w io.Writer, includeAllMonths bool) error {
	var b strings.Builder
	b.WriteString("Spending report\n")
	for _, m := range r.months {
		b.WriteByte('\n')
		b.WriteString(m.name)
		b.WriteByte('\n')
		writeAmountLines(&b, m.categories, m.total)
	}
	if len(r.skipped) > 0 {
		b.WriteByte('\n')
		writeSkipped(&b, r.skipped)
	}
	if includeAllMonths && len(r.months) > 1 {
		b.WriteByte('\n')
		b.WriteString("All months\n")
		writeAmountLines(&b, r.allCategories, r.allTotal)
	}
	return writeAll(w, b.String())
}

func writeAmountLines(b *strings.Builder, entries []entry, total *big.Int) {
	for _, e := range entries {
		fmt.Fprintf(b, "  %-20s%12s\n", e.category, formatCents(e.amount))
	}
	fmt.Fprintf(b, "  %-20s%12s\n", "Total", formatCents(total))
}

// WriteSkipped writes the skipped rows section, or nothing when no row was
// skipped. WriteText uses the same wording.
func (r *Report) WriteSkipped(w io.Writer) error {
	if len(r.skipped) == 0 {
		return nil
	}
	var b strings.Builder
	writeSkipped(&b, r.skipped)
	return writeAll(w, b.String())
}

func writeSkipped(b *strings.Builder, skipped []export.Skipped) {
	b.WriteString("Skipped rows\n")
	for _, s := range skipped {
		fmt.Fprintf(b, "  line %d: %s\n", s.Line, s.Reason)
	}
}

// WriteCSV writes spending by month and category. Skipped rows are not part
// of this format.
func (r *Report) WriteCSV(w io.Writer) error {
	var b bytes.Buffer
	cw := csv.NewWriter(&b)
	writeRow := func(fields ...string) error {
		if err := cw.Write(fields); err != nil {
			return fmt.Errorf("writing the report: %w", err)
		}
		return nil
	}
	if err := writeRow("month", "category", "amount"); err != nil {
		return err
	}
	for _, m := range r.months {
		for _, e := range m.categories {
			if err := writeRow(m.name, e.category, formatCents(e.amount)); err != nil {
				return err
			}
		}
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return fmt.Errorf("writing the report: %w", err)
	}
	return writeAll(w, b.String())
}

type jsonReport struct {
	Months  []jsonMonth   `json:"months"`
	Skipped []jsonSkipped `json:"skipped"`
}

type jsonMonth struct {
	Month      string      `json:"month"`
	Categories []jsonEntry `json:"categories"`
	Total      string      `json:"total"`
}

type jsonEntry struct {
	Category string `json:"category"`
	Amount   string `json:"amount"`
}

type jsonSkipped struct {
	Line   int    `json:"line"`
	Reason string `json:"reason"`
}

// WriteJSON writes the report as indented JSON, with months and skipped always
// present as arrays.
func (r *Report) WriteJSON(w io.Writer) error {
	out := jsonReport{
		Months:  make([]jsonMonth, 0, len(r.months)),
		Skipped: make([]jsonSkipped, 0, len(r.skipped)),
	}
	for _, m := range r.months {
		jm := jsonMonth{
			Month:      m.name,
			Categories: make([]jsonEntry, 0, len(m.categories)),
			Total:      formatCents(m.total),
		}
		for _, e := range m.categories {
			jm.Categories = append(jm.Categories, jsonEntry{e.category, formatCents(e.amount)})
		}
		out.Months = append(out.Months, jm)
	}
	for _, s := range r.skipped {
		out.Skipped = append(out.Skipped, jsonSkipped{s.Line, s.Reason})
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return fmt.Errorf("writing the report: %w", err)
	}
	return writeAll(w, string(data)+"\n")
}
