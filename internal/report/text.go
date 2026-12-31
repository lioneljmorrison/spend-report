package report

import (
	"cmp"
	"fmt"
	"io"
	"math/big"
	"slices"

	"github.com/lioneljmorrison/spend-report/internal/export"
)

// WriteText writes the spending report for months and skipped rows in plain
// text. All amounts are formatted as exact signed hundredths with two digits
// after the decimal point.
func WriteText(w io.Writer, months []MonthSpend, skipped []export.Skipped) error {
	if _, err := io.WriteString(w, "Spending report\n"); err != nil {
		return err
	}
	for _, month := range months {
		if _, err := fmt.Fprintf(w, "\n%s\n", month.Month); err != nil {
			return err
		}
		for _, category := range month.Categories {
			if err := writeTextRow(w, category.Category, category.Amount); err != nil {
				return err
			}
		}
		if err := writeTextRow(w, "Total", month.Total); err != nil {
			return err
		}
	}
	if len(skipped) > 0 {
		if _, err := io.WriteString(w, "\nSkipped rows\n"); err != nil {
			return err
		}
		for _, row := range skipped {
			if _, err := fmt.Fprintf(w, "  line %d: %s\n", row.Line, row.Reason); err != nil {
				return err
			}
		}
	}
	if len(months) >= 2 {
		// Combined sums can exceed int64, so keep them exact in big.Int.
		combined := map[string]*big.Int{}
		total := new(big.Int)
		for _, month := range months {
			for _, category := range month.Categories {
				sum := combined[category.Category]
				if sum == nil {
					sum = new(big.Int)
					combined[category.Category] = sum
				}
				amount := big.NewInt(category.Amount)
				sum.Add(sum, amount)
				total.Add(total, amount)
			}
		}
		cats := make([]categoryTotal, 0, len(combined))
		for category, amount := range combined {
			cats = append(cats, categoryTotal{Category: category, Amount: amount})
		}
		slices.SortFunc(cats, func(a, b categoryTotal) int {
			if c := b.Amount.Cmp(a.Amount); c != 0 {
				return c
			}
			return cmp.Compare(a.Category, b.Category)
		})
		if _, err := io.WriteString(w, "\nAll months\n"); err != nil {
			return err
		}
		for _, category := range cats {
			if err := writeTextBigRow(w, category.Category, category.Amount); err != nil {
				return err
			}
		}
		if err := writeTextBigRow(w, "Total", total); err != nil {
			return err
		}
	}
	return nil
}

type categoryTotal struct {
	Category string
	Amount   *big.Int
}

func writeTextRow(w io.Writer, name string, amount int64) error {
	return writeTextAmount(w, name, formatHundredths(amount))
}

func writeTextBigRow(w io.Writer, name string, amount *big.Int) error {
	return writeTextAmount(w, name, formatBigHundredths(amount))
}

func writeTextAmount(w io.Writer, name, amount string) error {
	_, err := fmt.Fprintf(w, "  %-20s%12s\n", name, amount)
	return err
}

// formatHundredths converts an exact count of hundredths into a signed decimal
// string with two fractional digits, without going through floating point.
func formatHundredths(amount int64) string {
	negative := amount < 0
	var magnitude uint64
	if negative {
		// -amount would overflow for math.MinInt64.
		magnitude = uint64(-(amount + 1)) + 1
	} else {
		magnitude = uint64(amount)
	}
	sign := ""
	if negative {
		sign = "-"
	}
	return fmt.Sprintf("%s%d.%02d", sign, magnitude/100, magnitude%100)
}

// formatBigHundredths converts an exact count of hundredths of arbitrary size
// into a signed decimal string with two fractional digits.
func formatBigHundredths(amount *big.Int) string {
	sign := ""
	if amount.Sign() < 0 {
		sign = "-"
	}
	whole, frac := new(big.Int).QuoRem(new(big.Int).Abs(amount), big.NewInt(100), new(big.Int))
	return fmt.Sprintf("%s%s.%02d", sign, whole.String(), frac.Int64())
}
