package report

import (
	"bytes"
	"errors"
	"math"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/lioneljmorrison/spend-report/export"
)

func writeText(t *testing.T, months []Month, skipped []export.SkippedRow) string {
	t.Helper()
	var out bytes.Buffer
	if err := WriteText(&out, months, skipped); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestWriteTextSections(t *testing.T) {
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
	skipped := []export.SkippedRow{
		{Line: 3, Reason: `bad date "2026-05-32"`},
		{Line: 12, Reason: "expected 3 columns, found 2"},
	}

	const mayText = "\n2026-05\n" +
		"  Travel                     20.00\n" +
		"  Home                        0.00\n" +
		"  Total                      20.00\n"
	const julyText = "\n2026-07\n" +
		"  Groceries                   9.99\n" +
		"  Home                      -60.00\n" +
		"  Total                     -50.01\n"
	const skippedText = "\nSkipped rows\n" +
		"  line 3: bad date \"2026-05-32\"\n" +
		"  line 12: expected 3 columns, found 2\n"
	allText := "\nAll months\n" +
		"  Travel" + strings.Repeat(" ", 21) + "20.00\n" +
		"  Groceries" + strings.Repeat(" ", 19) + "9.99\n" +
		"  Home" + strings.Repeat(" ", 22) + "-60.00\n" +
		"  Total" + strings.Repeat(" ", 21) + "-30.01\n"

	cases := []struct {
		name    string
		months  []Month
		skipped []export.SkippedRow
		want    string
	}{
		{"one month", []Month{may}, nil, "Spending report\n" + mayText},
		{"two months", []Month{may, july}, nil, "Spending report\n" + mayText + julyText + allText},
		{"two months and skipped rows", []Month{may, july}, skipped, "Spending report\n" + mayText + julyText + skippedText + allText},
		{"month and skipped rows", []Month{july}, skipped, "Spending report\n" + julyText + skippedText},
		{"only skipped rows", nil, skipped, "Spending report\n" + skippedText},
		{"nothing to report", nil, nil, "Spending report\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := writeText(t, c.months, c.skipped); got != c.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, c.want)
			}
		})
	}
}

func TestWriteTextKeepsGivenOrder(t *testing.T) {
	months := []Month{
		{
			Month:      "2026-07",
			Categories: []Entry{{Category: "Home", Amount: -6000}, {Category: "Groceries", Amount: 999}},
			Total:      -5001,
		},
		{
			Month:      "2026-05",
			Categories: []Entry{{Category: "Travel", Amount: 2000}, {Category: "Cafe", Amount: 0}},
			Total:      2000,
		},
	}
	want := "Spending report\n" +
		"\n2026-07\n" +
		"  Home" + strings.Repeat(" ", 22) + "-60.00\n" +
		"  Groceries" + strings.Repeat(" ", 19) + "9.99\n" +
		"  Total" + strings.Repeat(" ", 21) + "-50.01\n" +
		"\n2026-05\n" +
		"  Travel" + strings.Repeat(" ", 21) + "20.00\n" +
		"  Cafe" + strings.Repeat(" ", 24) + "0.00\n" +
		"  Total" + strings.Repeat(" ", 22) + "20.00\n" +
		"\nAll months\n" +
		"  Travel" + strings.Repeat(" ", 21) + "20.00\n" +
		"  Groceries" + strings.Repeat(" ", 19) + "9.99\n" +
		"  Cafe" + strings.Repeat(" ", 24) + "0.00\n" +
		"  Home" + strings.Repeat(" ", 22) + "-60.00\n" +
		"  Total" + strings.Repeat(" ", 21) + "-30.01\n"
	if got := writeText(t, months, nil); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestWriteTextKeepsLongNames(t *testing.T) {
	names := []string{
		"Household and garden and more",
		"Cafés & crêpes & pâtisseries et glaces",
	}
	for _, name := range names {
		got := writeText(t, []Month{{
			Month:      "2026-05",
			Categories: []Entry{{Category: name, Amount: 325}},
			Total:      325,
		}}, nil)
		found := false
		for _, line := range strings.Split(got, "\n") {
			if strings.HasPrefix(line, "  "+name) && strings.HasSuffix(line, "3.25") {
				found = true
			}
		}
		if !found {
			t.Errorf("category %q: got:\n%s\nwant its whole name on a line ending with 3.25", name, got)
		}
	}
}

func TestWriteTextAlignsAmounts(t *testing.T) {
	cases := []struct {
		cents int64
		want  string // the 12 characters of the amount column
	}{
		{0, "        0.00"},
		{5, "        0.05"},
		{50, "        0.50"},
		{100, "        1.00"},
		{-5, "       -0.05"},
		{-99, "       -0.99"},
		{-100, "       -1.00"},
		{-6005, "      -60.05"},
		{123456789, "  1234567.89"},
		{99999999999, "999999999.99"},
		{-9999999999, "-99999999.99"},
	}
	for _, c := range cases {
		got := writeText(t, []Month{{
			Month:      "2026-05",
			Categories: []Entry{{Category: "Home", Amount: c.cents}},
			Total:      c.cents,
		}}, nil)
		want := "Spending report\n\n2026-05\n" +
			"  Home" + strings.Repeat(" ", 16) + c.want + "\n" +
			"  Total" + strings.Repeat(" ", 15) + c.want + "\n"
		if got != want {
			t.Errorf("%d cents: got:\n%s\nwant:\n%s", c.cents, got, want)
		}
	}
}

func TestWriteTextKeepsHugeAmountsExact(t *testing.T) {
	cases := []struct {
		cents int64
		want  string
	}{
		{9007199254740993, "90071992547409.93"},
		{-9007199254740993, "-90071992547409.93"},
		{math.MaxInt64, "92233720368547758.07"},
		{math.MinInt64, "-92233720368547758.08"},
	}
	for _, c := range cases {
		got := writeText(t, []Month{{
			Month:      "2026-05",
			Categories: []Entry{{Category: "Home", Amount: c.cents}},
			Total:      c.cents,
		}}, nil)
		if n := strings.Count(got, " "+c.want+"\n"); n != 2 {
			t.Errorf("%d cents: %s ends %d lines, want the category and the total:\n%s", c.cents, c.want, n, got)
		}
	}
}

func TestWriteTextPadsNamesByCharacters(t *testing.T) {
	names := []string{
		"Pets",
		"Café",
		"Cafés & crêpes",
		"Household and garden", // exactly 20 characters
		"Épicerie et crèmerie", // exactly 20 characters, more bytes
	}
	for _, name := range names {
		got := writeText(t, []Month{{
			Month:      "2026-05",
			Categories: []Entry{{Category: name, Amount: 325}},
			Total:      325,
		}}, nil)
		line := "\n  " + name + strings.Repeat(" ", 20-utf8.RuneCountInString(name)) + "        3.25\n"
		if !strings.Contains(got, line) {
			t.Errorf("category %q: got:\n%s\nwant the line:%s", name, got, line)
		}
	}
}

var errWriterFull = errors.New("writer is full")

// fullWriter accepts left bytes and then fails every write.
type fullWriter struct {
	left int
}

func (w *fullWriter) Write(p []byte) (int, error) {
	if len(p) > w.left {
		n := w.left
		w.left = 0
		return n, errWriterFull
	}
	w.left -= len(p)
	return len(p), nil
}

func TestWriteTextReturnsWriteError(t *testing.T) {
	months := []Month{{
		Month:      "2026-05",
		Categories: []Entry{{Category: "Home", Amount: 325}},
		Total:      325,
	}}
	skipped := []export.SkippedRow{{Line: 4, Reason: `bad amount "x"`}}

	size := len(writeText(t, months, skipped))
	if size == 0 {
		t.Fatal("WriteText wrote nothing")
	}
	for left := range size {
		if err := WriteText(&fullWriter{left: left}, months, skipped); !errors.Is(err, errWriterFull) {
			t.Errorf("writer full after %d of %d bytes: got error %v, want %v", left, size, err, errWriterFull)
		}
	}
}
