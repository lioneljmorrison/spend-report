package report_test

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"slices"
	"testing"
	"time"

	"github.com/lioneljmorrison/spend-report/export"
	"github.com/lioneljmorrison/spend-report/report"
	"github.com/lioneljmorrison/spend-report/spending"
)

func writeCSV(t *testing.T, months []spending.Month) string {
	t.Helper()
	var got bytes.Buffer
	if err := report.CSV(&got, months); err != nil {
		t.Fatalf("CSV: %v", err)
	}
	return got.String()
}

func writeJSON(t *testing.T, months []spending.Month, skipped []export.Skipped) string {
	t.Helper()
	var got bytes.Buffer
	if err := report.JSON(&got, months, skipped); err != nil {
		t.Fatalf("JSON: %v", err)
	}
	return got.String()
}

func TestCSVLayout(t *testing.T) {
	january := month(2026, time.January, 1525, spent("Groceries", 1200), spent("Eating out", 325))
	march := month(2026, time.March, -5001, spent("Groceries", 999), spent("Travel", 0), spent("Home", -6000))

	const header = "month,category,amount\n"
	const januaryRows = "2026-01,Groceries,12.00\n2026-01,Eating out,3.25\n"
	const marchRows = "2026-03,Groceries,9.99\n2026-03,Travel,0.00\n2026-03,Home,-60.00\n"

	tests := []struct {
		name   string
		months []spending.Month
		want   string
	}{
		{"one month", []spending.Month{january}, header + januaryRows},
		{"two months", []spending.Month{january, march}, header + januaryRows + marchRows},
		{"no month", nil, header},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := writeCSV(t, tt.months); got != tt.want {
				t.Errorf("report:\n got %q\nwant %q", got, tt.want)
			}
		})
	}
}

func TestJSONLayout(t *testing.T) {
	january := month(2026, time.January, 1200, spent("Groceries", 1200))
	march := month(2026, time.March, -5001, spent("Groceries", 999), spent("Home", -6000))
	skipped := []export.Skipped{
		{Line: 3, Reason: "bad date \"2026-04-31\""},
		{Line: 12, Reason: "expected 3 columns, found 2"},
	}

	tests := []struct {
		name    string
		months  []spending.Month
		skipped []export.Skipped
		want    string
	}{
		{
			name:    "two months and skipped rows",
			months:  []spending.Month{january, march},
			skipped: skipped,
			want: `{
  "months": [
    {
      "month": "2026-01",
      "categories": [
        {
          "category": "Groceries",
          "amount": "12.00"
        }
      ],
      "total": "12.00"
    },
    {
      "month": "2026-03",
      "categories": [
        {
          "category": "Groceries",
          "amount": "9.99"
        },
        {
          "category": "Home",
          "amount": "-60.00"
        }
      ],
      "total": "-50.01"
    }
  ],
  "skipped": [
    {
      "line": 3,
      "reason": "bad date \"2026-04-31\""
    },
    {
      "line": 12,
      "reason": "expected 3 columns, found 2"
    }
  ]
}
`,
		},
		{
			name:   "no skipped row",
			months: []spending.Month{january},
			want: `{
  "months": [
    {
      "month": "2026-01",
      "categories": [
        {
          "category": "Groceries",
          "amount": "12.00"
        }
      ],
      "total": "12.00"
    }
  ],
  "skipped": []
}
`,
		},
		{
			name:    "only skipped rows",
			skipped: skipped[1:],
			want: `{
  "months": [],
  "skipped": [
    {
      "line": 12,
      "reason": "expected 3 columns, found 2"
    }
  ]
}
`,
		},
		{
			name: "no month and no skipped row",
			want: `{
  "months": [],
  "skipped": []
}
`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := writeJSON(t, tt.months, tt.skipped); got != tt.want {
				t.Errorf("report:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

// jsonReport is what a reader of the JSON report gets.
type jsonReport struct {
	Months []struct {
		Month      string
		Categories []struct {
			Category string
			Amount   string
		}
		Total string
	}
	Skipped []struct {
		Line   int
		Reason string
	}
}

// TestFormatsKeepText reads the reports back, so it does not matter which of
// the allowed ways to quote or escape a character they use.
func TestFormatsKeepText(t *testing.T) {
	tests := []string{
		"Presents, cards and flowers",
		"The \"fun\" budget",
		"Subscriptions & apps",
		"Books <new>",
		"Médicaments et hygiène",
	}
	for _, text := range tests {
		t.Run(text, func(t *testing.T) {
			months := []spending.Month{month(2026, time.May, 1525, spent(text, 1200), spent("Eating out", 325))}

			records, err := csv.NewReader(bytes.NewBufferString(writeCSV(t, months))).ReadAll()
			if err != nil {
				t.Fatalf("read the CSV report: %v", err)
			}
			want := [][]string{
				{"month", "category", "amount"},
				{"2026-05", text, "12.00"},
				{"2026-05", "Eating out", "3.25"},
			}
			if !slices.EqualFunc(records, want, slices.Equal[[]string]) {
				t.Errorf("CSV records:\n got %q\nwant %q", records, want)
			}

			var got jsonReport
			skipped := []export.Skipped{{Line: 2, Reason: text}}
			if err := json.Unmarshal([]byte(writeJSON(t, months, skipped)), &got); err != nil {
				t.Fatalf("read the JSON report: %v", err)
			}
			if len(got.Months) != 1 || len(got.Months[0].Categories) != 2 || len(got.Skipped) != 1 {
				t.Fatalf("JSON report: got %+v, want one month with two categories and one skipped row", got)
			}
			if c := got.Months[0].Categories[0].Category; c != text {
				t.Errorf("JSON category: got %q, want %q", c, text)
			}
			if r := got.Skipped[0].Reason; r != text {
				t.Errorf("JSON reason: got %q, want %q", r, text)
			}
		})
	}
}

func TestFormatsAmounts(t *testing.T) {
	tests := []struct {
		cents string
		want  string
	}{
		{"0", "0.00"},
		{"5", "0.05"},
		{"50", "0.50"},
		{"-5", "-0.05"},
		{"-105", "-1.05"},
		{"123456789", "1234567.89"},
		// More cents than a float64 can count one by one.
		{"9007199254740993", "90071992547409.93"},
		// More cents than an int64 holds.
		{"18446744073709551714", "184467440737095517.14"},
		{"-18446744073709551714", "-184467440737095517.14"},
	}
	for _, tt := range tests {
		t.Run(tt.cents, func(t *testing.T) {
			cents, ok := new(big.Int).SetString(tt.cents, 10)
			if !ok {
				t.Fatalf("%q is not a number", tt.cents)
			}
			months := []spending.Month{{
				Year:       2026,
				Month:      time.May,
				Categories: []spending.CategoryAmount{{Category: "Home", Amount: cents}},
				Total:      new(big.Int).Set(cents),
			}}

			want := "month,category,amount\n2026-05,Home," + tt.want + "\n"
			if got := writeCSV(t, months); got != want {
				t.Errorf("CSV report:\n got %q\nwant %q", got, want)
			}

			var got jsonReport
			if err := json.Unmarshal([]byte(writeJSON(t, months, nil)), &got); err != nil {
				t.Fatalf("read the JSON report: %v", err)
			}
			if len(got.Months) != 1 || len(got.Months[0].Categories) != 1 {
				t.Fatalf("JSON report: got %+v, want one month with one category", got)
			}
			if a := got.Months[0].Categories[0].Amount; a != tt.want {
				t.Errorf("JSON amount: got %q, want %q", a, tt.want)
			}
			if total := got.Months[0].Total; total != tt.want {
				t.Errorf("JSON total: got %q, want %q", total, tt.want)
			}
		})
	}
}

func TestFormatsReturnWriteError(t *testing.T) {
	full := errors.New("disk full")
	months := []spending.Month{month(2026, time.May, 1200, spent("Groceries", 1200))}
	skipped := []export.Skipped{{Line: 3, Reason: "bad date \"2026-04-31\""}}

	tests := []struct {
		name  string
		write func(w io.Writer) error
	}{
		{"CSV", func(w io.Writer) error { return report.CSV(w, months) }},
		{"JSON", func(w io.Writer) error { return report.JSON(w, months, skipped) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var whole bytes.Buffer
			if err := tt.write(&whole); err != nil {
				t.Fatalf("%s: %v", tt.name, err)
			}
			if whole.Len() == 0 {
				t.Fatalf("%s wrote nothing", tt.name)
			}
			for room := 0; room < whole.Len(); room++ {
				if err := tt.write(&fullWriter{room: room, err: full}); !errors.Is(err, full) {
					t.Errorf("with room for %d of %d bytes: %s error = %v, want %v", room, whole.Len(), tt.name, err, full)
				}
			}
		})
	}
}

// TestFormatsKeepOrder gives months, categories and skipped rows that are in
// no sorted order, by name, by amount or by date, rising or falling.
func TestFormatsKeepOrder(t *testing.T) {
	months := []spending.Month{
		month(2026, time.March, 2524, spent("Eating out", 325), spent("Travel", 1200), spent("Groceries", 999)),
		month(2025, time.December, 500, spent("Home", 500)),
		month(2026, time.April, 600, spent("Pets", 200), spent("Books", 100), spent("Gifts", 300)),
	}
	skipped := []export.Skipped{
		{Line: 7, Reason: "expected 3 columns, found 2"},
		{Line: 12, Reason: "bad date \"2026-04-31\""},
		{Line: 3, Reason: "expected 3 columns, found 4"},
	}

	t.Run("CSV", func(t *testing.T) {
		const want = "month,category,amount\n" +
			"2026-03,Eating out,3.25\n" +
			"2026-03,Travel,12.00\n" +
			"2026-03,Groceries,9.99\n" +
			"2025-12,Home,5.00\n" +
			"2026-04,Pets,2.00\n" +
			"2026-04,Books,1.00\n" +
			"2026-04,Gifts,3.00\n"
		if got := writeCSV(t, months); got != want {
			t.Errorf("report:\n got %q\nwant %q", got, want)
		}
	})

	t.Run("JSON", func(t *testing.T) {
		var got jsonReport
		if err := json.Unmarshal([]byte(writeJSON(t, months, skipped)), &got); err != nil {
			t.Fatalf("read the JSON report: %v", err)
		}

		var order []string
		for _, m := range got.Months {
			order = append(order, m.Month+" total "+m.Total)
			for _, c := range m.Categories {
				order = append(order, c.Category+" "+c.Amount)
			}
		}
		want := []string{
			"2026-03 total 25.24", "Eating out 3.25", "Travel 12.00", "Groceries 9.99",
			"2025-12 total 5.00", "Home 5.00",
			"2026-04 total 6.00", "Pets 2.00", "Books 1.00", "Gifts 3.00",
		}
		if !slices.Equal(order, want) {
			t.Errorf("months and categories:\n got %q\nwant %q", order, want)
		}

		var lines []int
		for _, s := range got.Skipped {
			lines = append(lines, s.Line)
		}
		if want := []int{7, 12, 3}; !slices.Equal(lines, want) {
			t.Errorf("lines of the skipped rows: got %v, want %v", lines, want)
		}
	})
}
