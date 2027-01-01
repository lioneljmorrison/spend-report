package report

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/lioneljmorrison/spend-report/export"
)

// monthOf returns a month whose total is the sum of its entries.
func monthOf(name string, entries ...Entry) Month {
	m := Month{Month: name, Categories: entries}
	for _, e := range entries {
		m.Total += e.Amount
	}
	return m
}

// readAllMonths writes the months as text and returns the lines below the
// "All months" heading, which must run to the end of the report.
func readAllMonths(t *testing.T, months []Month) []string {
	t.Helper()
	got := writeText(t, months, nil)
	_, section, found := strings.Cut(got, "\n\nAll months\n")
	if !found {
		t.Fatalf("got:\n%s\nwant a section named All months", got)
	}
	return strings.Split(strings.TrimSuffix(section, "\n"), "\n")
}

// wantLine is the line for a name of up to 20 characters.
func wantLine(name, amount string) string {
	return fmt.Sprintf("  %-20s%12s", name, amount)
}

func TestWriteTextAllMonthsAddsUpByCategory(t *testing.T) {
	cases := []struct {
		name   string
		months []Month
		want   []string
	}{
		{
			"largest sum first, whatever the order in a month",
			[]Month{
				monthOf("2026-05", Entry{Category: "Home", Amount: 3000}, Entry{Category: "Groceries", Amount: 1000}),
				monthOf("2026-06", Entry{Category: "Groceries", Amount: 1500}),
				monthOf("2026-07", Entry{Category: "Travel", Amount: 2600}, Entry{Category: "Groceries", Amount: 1200}, Entry{Category: "Home", Amount: -500}),
			},
			[]string{
				wantLine("Groceries", "37.00"),
				wantLine("Travel", "26.00"),
				wantLine("Home", "25.00"),
				wantLine("Total", "88.00"),
			},
		},
		{
			"equal sums go by name",
			[]Month{
				monthOf("2026-05", Entry{Category: "Home", Amount: 1500}, Entry{Category: "Cafe", Amount: 500}),
				monthOf("2026-07", Entry{Category: "Arts", Amount: 2000}, Entry{Category: "Cafe", Amount: 1500}, Entry{Category: "Home", Amount: 500}),
			},
			[]string{
				wantLine("Arts", "20.00"),
				wantLine("Cafe", "20.00"),
				wantLine("Home", "20.00"),
				wantLine("Total", "60.00"),
			},
		},
		{
			"sums at zero and below stay listed",
			[]Month{
				monthOf("2026-05", Entry{Category: "Home", Amount: 6000}, Entry{Category: "Pets", Amount: 100}),
				monthOf("2026-07", Entry{Category: "Travel", Amount: -250}, Entry{Category: "Home", Amount: -6000}),
			},
			[]string{
				wantLine("Pets", "1.00"),
				wantLine("Home", "0.00"),
				wantLine("Travel", "-2.50"),
				wantLine("Total", "-1.50"),
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := readAllMonths(t, c.months); !slices.Equal(got, c.want) {
				t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(c.want, "\n"))
			}
		})
	}
}

func TestWriteTextAllMonthsAlignsAmounts(t *testing.T) {
	cases := []struct {
		first, second int64
		want          string // the 12 characters of the amount column
	}{
		{3, 2, "        0.05"},
		{60, 40, "        1.00"},
		{20, -25, "       -0.05"},
		{-50, -49, "       -0.99"},
		{-150, 50, "       -1.00"},
		{99999999998, 1, "999999999.99"},
		{-9999999998, -1, "-99999999.99"},
	}
	for _, c := range cases {
		got := readAllMonths(t, []Month{
			monthOf("2026-05", Entry{Category: "Home", Amount: c.first}),
			monthOf("2026-07", Entry{Category: "Home", Amount: c.second}),
		})
		want := []string{wantLine("Home", c.want), wantLine("Total", c.want)}
		if !slices.Equal(got, want) {
			t.Errorf("%d and %d cents: got:\n%s\nwant:\n%s", c.first, c.second, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
}

func TestWriteTextAllMonthsKeepsHugeSumsExact(t *testing.T) {
	cases := []struct {
		name   string
		months []Month
		want   []string // name and amount, without the padding between them
	}{
		{
			"sums pass MaxInt64",
			[]Month{
				monthOf("2026-05", Entry{Category: "Home", Amount: math.MaxInt64}),
				monthOf("2026-06", Entry{Category: "Home", Amount: math.MaxInt64}),
			},
			[]string{"Home 184467440737095516.14", "Total 184467440737095516.14"},
		},
		{
			"sums pass MaxUint64",
			[]Month{
				monthOf("2026-05", Entry{Category: "Home", Amount: math.MaxInt64}),
				monthOf("2026-06", Entry{Category: "Home", Amount: math.MaxInt64}),
				monthOf("2026-07", Entry{Category: "Home", Amount: math.MaxInt64}),
			},
			[]string{"Home 276701161105643274.21", "Total 276701161105643274.21"},
		},
		{
			"sums pass MinInt64",
			[]Month{
				monthOf("2026-05", Entry{Category: "Home", Amount: math.MinInt64}),
				monthOf("2026-06", Entry{Category: "Home", Amount: math.MinInt64}),
			},
			[]string{"Home -184467440737095516.16", "Total -184467440737095516.16"},
		},
		{
			"only the total passes MaxInt64",
			[]Month{
				monthOf("2026-05", Entry{Category: "Home", Amount: math.MaxInt64}),
				monthOf("2026-06", Entry{Category: "Travel", Amount: 1}),
			},
			[]string{"Home 92233720368547758.07", "Travel 0.01", "Total 92233720368547758.08"},
		},
		{
			"one category passes MaxInt64 while the total fits",
			[]Month{
				monthOf("2026-05", Entry{Category: "Home", Amount: math.MaxInt64}),
				monthOf("2026-06", Entry{Category: "Home", Amount: 1}, Entry{Category: "Travel", Amount: -5}),
			},
			[]string{"Home 92233720368547758.08", "Travel -0.05", "Total 92233720368547758.03"},
		},
		{
			"sum passes MaxInt64 and comes back",
			[]Month{
				monthOf("2026-05", Entry{Category: "Home", Amount: math.MaxInt64}),
				monthOf("2026-06", Entry{Category: "Home", Amount: 1}),
				monthOf("2026-07", Entry{Category: "Home", Amount: -3}),
			},
			[]string{"Home 92233720368547758.05", "Total 92233720368547758.05"},
		},
		{
			"huge sum comes before a small one",
			[]Month{
				monthOf("2026-05", Entry{Category: "Home", Amount: math.MaxInt64}),
				monthOf("2026-06", Entry{Category: "Cafe", Amount: 100}),
				monthOf("2026-07", Entry{Category: "Home", Amount: math.MaxInt64}),
			},
			[]string{"Home 184467440737095516.14", "Cafe 1.00", "Total 184467440737095517.14"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got []string
			for _, line := range readAllMonths(t, c.months) {
				got = append(got, strings.Join(strings.Fields(line), " "))
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(c.want, "\n"))
			}
		})
	}
}

func TestWriteTextAllMonthsPadsNamesByCharacters(t *testing.T) {
	names := []string{
		"Pets",
		"Café",
		"Cafés & crêpes",
		"Household and garden", // exactly 20 characters
		"Épicerie et crèmerie", // exactly 20 characters, more bytes
	}
	for _, name := range names {
		got := readAllMonths(t, []Month{
			monthOf("2026-05", Entry{Category: name, Amount: 300}),
			monthOf("2026-07", Entry{Category: name, Amount: 25}),
		})
		want := []string{wantLine(name, "3.25"), wantLine("Total", "3.25")}
		if !slices.Equal(got, want) {
			t.Errorf("category %q: got:\n%s\nwant:\n%s", name, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
}

// lineNamed returns the first line that starts with the category name, or "".
func lineNamed(lines []string, name string) string {
	for _, line := range lines {
		if strings.HasPrefix(line, "  "+name) {
			return line
		}
	}
	return ""
}

func TestWriteTextAllMonthsPrintsLongNamesLikeAMonth(t *testing.T) {
	names := []string{
		"Household and gardens", // one character too long
		"Household and garden and more",
		"Cafés & crêpes & pâtisseries et glaces",
	}
	for _, name := range names {
		for _, cents := range []int64{325, -6005, 1234567890123} {
			entry := Entry{Category: name, Amount: cents}
			// The long name is in one month only, so its sum is that month's amount.
			one := writeText(t, []Month{monthOf("2026-05", entry)}, nil)
			want := lineNamed(strings.Split(one, "\n"), name)
			if want == "" {
				t.Fatalf("category %q is not in its month:\n%s", name, one)
			}
			lines := readAllMonths(t, []Month{
				monthOf("2026-05", entry),
				monthOf("2026-07", Entry{Category: "Pets", Amount: 100}),
			})
			if got := lineNamed(lines, name); got != want {
				t.Errorf("category %q, %d cents: All months has the line\n%q\na month has\n%q", name, cents, got, want)
			}
		}
	}
}

// TestWriteTextAllMonthsHugeSumLayout compares whole lines, spaces included, for
// sums outside int64, which the other tests compare with the spaces removed.
func TestWriteTextAllMonthsHugeSumLayout(t *testing.T) {
	longName := "Household and garden and more"
	cases := []struct {
		name   string
		months []Month
		want   []string
	}{
		{
			"sum passes MaxInt64",
			[]Month{
				monthOf("2026-05", Entry{Category: "Home", Amount: math.MaxInt64}),
				monthOf("2026-06", Entry{Category: "Home", Amount: math.MaxInt64}),
			},
			[]string{wantLine("Home", "184467440737095516.14"), wantLine("Total", "184467440737095516.14")},
		},
		{
			"sum passes MinInt64",
			[]Month{
				monthOf("2026-05", Entry{Category: "Home", Amount: math.MinInt64}),
				monthOf("2026-06", Entry{Category: "Home", Amount: math.MinInt64}),
			},
			[]string{wantLine("Home", "-184467440737095516.16"), wantLine("Total", "-184467440737095516.16")},
		},
		{
			"long name with a sum past MaxInt64",
			[]Month{
				monthOf("2026-05", Entry{Category: longName, Amount: math.MaxInt64}),
				monthOf("2026-06", Entry{Category: longName, Amount: 1}, Entry{Category: "Pets", Amount: 100}),
			},
			[]string{wantLine(longName, "92233720368547758.08"), wantLine("Pets", "1.00"), wantLine("Total", "92233720368547759.08")},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := readAllMonths(t, c.months); !slices.Equal(got, c.want) {
				t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(c.want, "\n"))
			}
		})
	}
}

func TestWriteTextReturnsWriteErrorWithAllMonths(t *testing.T) {
	months := []Month{
		monthOf("2026-05", Entry{Category: "Home", Amount: 325}),
		monthOf("2026-07", Entry{Category: "Travel", Amount: 200}, Entry{Category: "Home", Amount: -25}),
	}
	cases := []struct {
		name    string
		skipped []export.SkippedRow
	}{
		{"no skipped rows", nil},
		{"skipped rows", []export.SkippedRow{{Line: 4, Reason: `bad amount "x"`}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			report := writeText(t, months, c.skipped)
			if !strings.Contains(report, "\n\nAll months\n") {
				t.Fatalf("got:\n%s\nwant a section named All months", report)
			}
			size := len(report)
			for left := range size {
				if err := WriteText(&fullWriter{left: left}, months, c.skipped); !errors.Is(err, errWriterFull) {
					t.Errorf("writer full after %d of %d bytes: got error %v, want %v", left, size, err, errWriterFull)
				}
			}
		})
	}
}
