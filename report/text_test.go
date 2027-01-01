package report_test

import (
	"bytes"
	"errors"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/lioneljmorrison/spend-report/export"
	"github.com/lioneljmorrison/spend-report/report"
	"github.com/lioneljmorrison/spend-report/spending"
)

// spent is a category with its amount in cents; positive is money spent.
func spent(category string, cents int64) spending.CategoryAmount {
	return spending.CategoryAmount{Category: category, Amount: big.NewInt(cents)}
}

func month(year int, m time.Month, total int64, categories ...spending.CategoryAmount) spending.Month {
	return spending.Month{Year: year, Month: m, Categories: categories, Total: big.NewInt(total)}
}

func checkText(t *testing.T, months []spending.Month, skipped []export.Skipped, want string) {
	t.Helper()
	var got bytes.Buffer
	if err := report.Text(&got, months, skipped); err != nil {
		t.Fatalf("Text: %v", err)
	}
	if got.String() != want {
		t.Errorf("report:\n got %q\nwant %q", got.String(), want)
	}
}

func TestTextLayout(t *testing.T) {
	january := month(2026, time.January, 1525, spent("Groceries", 1200), spent("Eating out", 325))
	march := month(2026, time.March, -5001, spent("Groceries", 999), spent("Home", -6000))
	skipped := []export.Skipped{
		{Line: 3, Reason: "bad date \"2026-04-31\""},
		{Line: 12, Reason: "expected 3 columns, found 2"},
	}

	const januaryText = "\n2026-01\n" +
		"  Groceries                  12.00\n" +
		"  Eating out                  3.25\n" +
		"  Total                      15.25\n"
	const marchText = "\n2026-03\n" +
		"  Groceries                   9.99\n" +
		"  Home                      -60.00\n" +
		"  Total                     -50.01\n"
	const skippedText = "\nSkipped rows\n" +
		"  line 3: bad date \"2026-04-31\"\n" +
		"  line 12: expected 3 columns, found 2\n"

	tests := []struct {
		name    string
		months  []spending.Month
		skipped []export.Skipped
		want    string
	}{
		{"one month", []spending.Month{january}, nil, "Spending report\n" + januaryText},
		{"two months", []spending.Month{january, march}, nil, "Spending report\n" + januaryText + marchText},
		{"a month and skipped rows", []spending.Month{march}, skipped, "Spending report\n" + marchText + skippedText},
		{"only skipped rows", nil, skipped, "Spending report\n" + skippedText},
		{"no month and no skipped row", nil, nil, "Spending report\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkText(t, tt.months, tt.skipped, tt.want)
		})
	}
}

// TestTextWritesWhatItIsGiven gives Text what ByMonth and Read would not, to
// see that it neither sorts nor adds up.
func TestTextWritesWhatItIsGiven(t *testing.T) {
	tests := []struct {
		name    string
		months  []spending.Month
		skipped []export.Skipped
		want    string
	}{
		{
			name: "total above the sum of the categories",
			months: []spending.Month{
				month(2026, time.May, 12525, spent("Travel", 2000), spent("Eating out", 325)),
			},
			want: "Spending report\n\n2026-05\n" +
				"  Travel                     20.00\n" +
				"  Eating out                  3.25\n" +
				"  Total                     125.25\n",
		},
		{
			name: "total below the sum of the categories",
			months: []spending.Month{
				month(2026, time.May, -5001, spent("Travel", 2000)),
			},
			want: "Spending report\n\n2026-05\n" +
				"  Travel                     20.00\n" +
				"  Total                     -50.01\n",
		},
		{
			name: "months out of order",
			months: []spending.Month{
				month(2026, time.February, 1525, spent("Groceries", 1525)),
				month(2026, time.March, 1525, spent("Groceries", 1525)),
				month(2025, time.December, 1525, spent("Groceries", 1525)),
			},
			want: "Spending report\n" +
				"\n2026-02\n" +
				"  Groceries                  15.25\n" +
				"  Total                      15.25\n" +
				"\n2026-03\n" +
				"  Groceries                  15.25\n" +
				"  Total                      15.25\n" +
				"\n2025-12\n" +
				"  Groceries                  15.25\n" +
				"  Total                      15.25\n",
		},
		{
			name: "month without categories",
			months: []spending.Month{
				month(2026, time.May, 125),
			},
			want: "Spending report\n\n2026-05\n" +
				"  Total                       1.25\n",
		},
		{
			name: "months without categories before, between and after others",
			months: []spending.Month{
				month(2026, time.January, 325),
				month(2026, time.February, 1525, spent("Groceries", 1525)),
				month(2026, time.March, -5001),
				month(2026, time.April, 1525, spent("Groceries", 1525)),
				month(2026, time.May, 0, []spending.CategoryAmount{}...),
			},
			skipped: []export.Skipped{
				{Line: 2, Reason: "bad date \"\""},
			},
			want: "Spending report\n" +
				"\n2026-01\n" +
				"  Total                       3.25\n" +
				"\n2026-02\n" +
				"  Groceries                  15.25\n" +
				"  Total                      15.25\n" +
				"\n2026-03\n" +
				"  Total                     -50.01\n" +
				"\n2026-04\n" +
				"  Groceries                  15.25\n" +
				"  Total                      15.25\n" +
				"\n2026-05\n" +
				"  Total                       0.00\n" +
				"\nSkipped rows\n" +
				"  line 2: bad date \"\"\n",
		},
		{
			name: "categories out of order",
			months: []spending.Month{
				month(2026, time.May, 1525, spent("Home", -6000), spent("Travel", 2000), spent("Groceries", 999)),
			},
			want: "Spending report\n\n2026-05\n" +
				"  Home                      -60.00\n" +
				"  Travel                     20.00\n" +
				"  Groceries                   9.99\n" +
				"  Total                      15.25\n",
		},
		{
			name: "skipped rows out of order",
			skipped: []export.Skipped{
				{Line: 9, Reason: "bad amount \"1,204.50\""},
				{Line: 2, Reason: "bad date \"\""},
			},
			want: "Spending report\n\nSkipped rows\n" +
				"  line 9: bad amount \"1,204.50\"\n" +
				"  line 2: bad date \"\"\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkText(t, tt.months, tt.skipped, tt.want)
		})
	}
}

func TestTextCategoryNames(t *testing.T) {
	tests := []struct {
		category string
		spaces   int // that fill the name to 20 characters
	}{
		{"Home", 16},
		{"Subscriptions, apps", 1},
		{"Subscriptions & apps", 0},
		{"Household maintenance", 0},
		{"Presents, cards and flowers for the whole family", 0},
		// These have more bytes than characters.
		{"Épicerie", 12},
		{"Café et pâtisseries", 1},
		{"Médicaments et hygiène", 0},
	}
	for _, tt := range tests {
		t.Run(tt.category, func(t *testing.T) {
			months := []spending.Month{month(2026, time.May, 1525, spent(tt.category, 1200), spent("Eating out", 325))}
			checkText(t, months, nil, "Spending report\n\n2026-05\n"+
				"  "+tt.category+strings.Repeat(" ", tt.spaces)+"       12.00\n"+
				"  Eating out                  3.25\n"+
				"  Total                      15.25\n")
		})
	}
}

func TestTextAmounts(t *testing.T) {
	tests := []struct {
		cents string
		want  string // filled to 12 characters
	}{
		{"0", "        0.00"},
		{"5", "        0.05"},
		{"50", "        0.50"},
		{"100", "        1.00"},
		{"-5", "       -0.05"},
		{"-50", "       -0.50"},
		{"-100", "       -1.00"},
		{"-105", "       -1.05"},
		{"123456789", "  1234567.89"},
		{"12345678901", "123456789.01"},
		{"-12345678901", "-123456789.01"},
		// More cents than a float64 can count one by one.
		{"9007199254740993", "90071992547409.93"},
		{"-9007199254740993", "-90071992547409.93"},
		// More cents than an int64 holds.
		{"9223372036854775808", "92233720368547758.08"},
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
			checkText(t, months, nil, "Spending report\n\n2026-05\n"+
				"  Home"+strings.Repeat(" ", 16)+tt.want+"\n"+
				"  Total"+strings.Repeat(" ", 15)+tt.want+"\n")
		})
	}
}

// fullWriter takes room bytes and then fails with err.
type fullWriter struct {
	room int
	err  error
}

func (w *fullWriter) Write(p []byte) (int, error) {
	if len(p) > w.room {
		n := w.room
		w.room = 0
		return n, w.err
	}
	w.room -= len(p)
	return len(p), nil
}

func TestTextReturnsWriteError(t *testing.T) {
	full := errors.New("disk full")
	months := []spending.Month{month(2026, time.May, 1200, spent("Groceries", 1200))}
	skipped := []export.Skipped{{Line: 3, Reason: "bad date \"2026-04-31\""}}

	var whole bytes.Buffer
	if err := report.Text(&whole, months, skipped); err != nil {
		t.Fatalf("Text: %v", err)
	}
	if whole.Len() == 0 {
		t.Fatal("Text wrote nothing")
	}
	for room := 0; room < whole.Len(); room++ {
		if err := report.Text(&fullWriter{room: room, err: full}, months, skipped); !errors.Is(err, full) {
			t.Errorf("with room for %d of %d bytes: Text error = %v, want %v", room, whole.Len(), err, full)
		}
	}
}
