package report

import (
	"bytes"
	"encoding/csv"
	"errors"
	"math"
	"slices"
	"strings"
	"testing"
)

// amountCases are amounts in cents and how CSV and JSON write them.
var amountCases = []struct {
	cents int64
	want  string
}{
	{0, "0.00"},
	{5, "0.05"},
	{50, "0.50"},
	{100, "1.00"},
	{-5, "-0.05"},
	{-99, "-0.99"},
	{-6005, "-60.05"},
	{123456789, "1234567.89"},
	{9007199254740993, "90071992547409.93"},
	{-9007199254740993, "-90071992547409.93"},
	{math.MaxInt64, "92233720368547758.07"},
	{math.MinInt64, "-92233720368547758.08"},
}

func csvOutput(t *testing.T, months []Month) string {
	t.Helper()
	var out bytes.Buffer
	if err := WriteCSV(&out, months); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestWriteCSVRows(t *testing.T) {
	may := Month{
		Month:      "2026-05",
		Categories: []Entry{{Category: "Travel", Amount: 2000}, {Category: "Home", Amount: 0}},
		Total:      2000,
	}
	july := Month{
		Month:      "2026-07",
		Categories: []Entry{{Category: "Groceries", Amount: 999}, {Category: "Home", Amount: -6000}},
		Total:      -5001,
	}

	const header = "month,category,amount\n"
	const mayRows = "2026-05,Travel,20.00\n2026-05,Home,0.00\n"
	const julyRows = "2026-07,Groceries,9.99\n2026-07,Home,-60.00\n"

	cases := []struct {
		name   string
		months []Month
		want   string
	}{
		{"one month", []Month{may}, header + mayRows},
		{"two months", []Month{may, july}, header + mayRows + julyRows},
		{"nothing to report", nil, header},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := csvOutput(t, c.months); got != c.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, c.want)
			}
		})
	}
}

func TestWriteCSVNamesReadBack(t *testing.T) {
	names := []string{
		"Home, garden",
		`The "good" shop`,
		"Cafés & crêpes",
	}
	for _, name := range names {
		got := csvOutput(t, []Month{{
			Month:      "2026-05",
			Categories: []Entry{{Category: name, Amount: 325}},
			Total:      325,
		}})
		records, err := csv.NewReader(strings.NewReader(got)).ReadAll()
		if err != nil {
			t.Errorf("category %q: output is not CSV: %v\n%s", name, err, got)
			continue
		}
		if len(records) != 2 {
			t.Errorf("category %q: got %d records, want a header and one row:\n%s", name, len(records), got)
			continue
		}
		if want := []string{"2026-05", name, "3.25"}; !slices.Equal(records[1], want) {
			t.Errorf("category %q: row reads back as %q, want %q", name, records[1], want)
		}
	}
}

func TestWriteCSVKeepsAmountsExact(t *testing.T) {
	for _, c := range amountCases {
		got := csvOutput(t, []Month{{
			Month:      "2026-05",
			Categories: []Entry{{Category: "Home", Amount: c.cents}},
			Total:      c.cents,
		}})
		want := "month,category,amount\n2026-05,Home," + c.want + "\n"
		if got != want {
			t.Errorf("%d cents: got:\n%s\nwant:\n%s", c.cents, got, want)
		}
	}
}

func TestWriteCSVReturnsWriteError(t *testing.T) {
	months := []Month{{
		Month:      "2026-05",
		Categories: []Entry{{Category: "Home", Amount: 325}},
		Total:      325,
	}}

	size := len(csvOutput(t, months))
	if size == 0 {
		t.Fatal("WriteCSV wrote nothing")
	}
	for left := range size {
		if err := WriteCSV(&fullWriter{left: left}, months); !errors.Is(err, errWriterFull) {
			t.Errorf("writer full after %d of %d bytes: got error %v, want %v", left, size, err, errWriterFull)
		}
	}
}
