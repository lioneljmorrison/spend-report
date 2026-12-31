package export_test

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/lioneljmorrison/spend-report/internal/export"
)

const header = "Date,Description,Amount\n"

func tx(year int, month time.Month, day int, description string, cents int64) export.Transaction {
	return export.Transaction{
		Date:        time.Date(year, month, day, 0, 0, 0, 0, time.UTC),
		Description: description,
		Amount:      cents,
	}
}

func skip(line int, reason string) export.Skipped {
	return export.Skipped{Line: line, Reason: reason}
}

// check reads input and compares everything that comes back.
func check(t *testing.T, input io.Reader, want []export.Transaction, wantSkipped []export.Skipped) {
	t.Helper()
	got, skipped, err := export.Read(input)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	same := slices.EqualFunc(got, want, func(a, b export.Transaction) bool {
		return a.Date.Equal(b.Date) && a.Description == b.Description && a.Amount == b.Amount
	})
	if !same {
		t.Errorf("transactions:\n got %+v\nwant %+v", got, want)
	}
	if !slices.Equal(skipped, wantSkipped) {
		t.Errorf("skipped:\n got %+v\nwant %+v", skipped, wantSkipped)
	}
}

func TestReadSamples(t *testing.T) {
	tests := []struct {
		name    string
		want    []export.Transaction
		skipped []export.Skipped
	}{
		{
			"one-month",
			[]export.Transaction{
				tx(2026, 1, 3, "Greenway Grocers", -5420),
				tx(2026, 1, 5, "Corner Cafe", -450),
				tx(2026, 1, 9, "GREENWAY GROCERS 114", -3105),
				tx(2026, 1, 12, "City Buses", -2000),
				tx(2026, 1, 25, "Harbour Books", -1550),
				tx(2026, 1, 28, "Acme Payroll", 210000),
			},
			nil,
		},
		{
			// Not in date order: the file's order is kept.
			"refunds",
			[]export.Transaction{
				tx(2026, 2, 2, "Lamp & Co, Riverside", -6000),
				tx(2026, 2, 20, "Greenway Grocers", -4210),
				tx(2026, 1, 15, "Greenway Grocers", -1875),
				tx(2026, 3, 4, "Lamp & Co, Riverside", 6000),
				tx(2026, 3, 6, "Greenway Grocers", -999),
				tx(2026, 1, 30, "Lamp & Co, Riverside", -1875),
			},
			nil,
		},
		{
			"bad-rows",
			[]export.Transaction{
				tx(2026, 4, 1, "Greenway Grocers", -1200),
				tx(2026, 4, 11, "Corner Cafe", -325),
			},
			[]export.Skipped{
				skip(3, `bad date "2026-04-31"`),
				skip(5, `bad amount "1,204.50"`),
				skip(6, "expected 3 columns, found 2"),
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, err := os.Open(filepath.Join("..", "..", "samples", tt.name, "export.csv"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			check(t, f, tt.want, tt.skipped)
		})
	}
}

func TestReadAmounts(t *testing.T) {
	tests := []struct {
		amount string
		cents  int64
	}{
		{"0", 0},
		{"-0.00", 0},
		{"7", 700},
		{"-20", -2000},
		{"4.5", 450},
		{"-4.05", -405},
		{"-0.5", -50},
		{"-0.07", -7},
		{"007.10", 710},
		{"1.15", 115},
		{"-19.99", -1999},
		{" -3.25 ", -325},
		// Past 2^53, where a float64 no longer holds every cent.
		{"90071992547409.93", 9007199254740993},
		{"92233720368547758.07", 9223372036854775807},
		{"-92233720368547758.07", -9223372036854775807},
	}
	for _, tt := range tests {
		t.Run(tt.amount, func(t *testing.T) {
			input := header + "2026-01-02,Corner Cafe," + tt.amount + "\n"
			check(t, strings.NewReader(input), []export.Transaction{tx(2026, 1, 2, "Corner Cafe", tt.cents)}, nil)
		})
	}
}

func TestReadSkipsBadAmounts(t *testing.T) {
	amounts := []string{
		"", "-", ".", "+5.00", "--5", "5-", "- 5", "5.", ".50", "-.50", "1.234", "1.2.3", "1.-5",
		"1,204.50", "1 204.50", "1_000", "1e3", "0x10", "$5.00", "ten", "NaN", "\uff15",
		"92233720368547758.08", "-92233720368547758.09", "92233720368547759",
		"184467440737095516.17", "100000000000000000000000000",
	}
	for _, amount := range amounts {
		t.Run(amount, func(t *testing.T) {
			input := header + `2026-01-02,Corner Cafe,"` + amount + "\"\n2026-01-03,City Buses,-2.00\n"
			check(t, strings.NewReader(input),
				[]export.Transaction{tx(2026, 1, 3, "City Buses", -200)},
				[]export.Skipped{skip(2, fmt.Sprintf("bad amount %q", amount))})
		})
	}
}

func TestReadDates(t *testing.T) {
	tests := []struct {
		date string
		want export.Transaction
	}{
		{"2024-02-29", tx(2024, 2, 29, "Corner Cafe", -100)},
		{"2025-12-31", tx(2025, 12, 31, "Corner Cafe", -100)},
		{" 2026-01-01 ", tx(2026, 1, 1, "Corner Cafe", -100)},
	}
	for _, tt := range tests {
		t.Run(tt.date, func(t *testing.T) {
			input := header + tt.date + ",Corner Cafe,-1.00\n"
			check(t, strings.NewReader(input), []export.Transaction{tt.want}, nil)
		})
	}
}

func TestReadSkipsBadDates(t *testing.T) {
	dates := []string{
		"", "2026-02-29", "2026-04-31", "2026-13-01", "2026-00-10", "2026-01-00", "2026-4-1",
		"26-04-01", "2026/04/01", "01-04-2026", "20260401", "2026-04-01 10:00", "yesterday",
	}
	for _, date := range dates {
		t.Run(date, func(t *testing.T) {
			input := header + date + ",Corner Cafe,-1.00\n2026-01-03,City Buses,-2.00\n"
			check(t, strings.NewReader(input),
				[]export.Transaction{tx(2026, 1, 3, "City Buses", -200)},
				[]export.Skipped{skip(2, fmt.Sprintf("bad date %q", date))})
		})
	}
}

func TestReadDescriptions(t *testing.T) {
	tests := []struct {
		name, field, want string
	}{
		{"comma in quotes", `"Lamp & Co, Riverside"`, "Lamp & Co, Riverside"},
		{"doubled quotes", `"The ""Corner"" Cafe"`, `The "Corner" Cafe`},
		{"spaces around", "  Corner Cafe  ", "Corner Cafe"},
		{"spaces inside unquoted field", "Corner  Cafe", "Corner  Cafe"},
		{"space before a quote", ` "Lamp & Co, Riverside"`, "Lamp & Co, Riverside"},
		{"space after a quote", `"Lamp & Co, Riverside" `, "Lamp & Co, Riverside"},
		{"leading and trailing spaces in quotes", `"  Corner Cafe  "`, "  Corner Cafe  "},
		{"comma and spaces in quotes", `"  Lamp & Co, Riverside  "`, "  Lamp & Co, Riverside  "},
		{"only spaces in quotes", `"   "`, "   "},
		{"line break in quotes", "\"Corner Cafe\nHigh Street\"", "Corner Cafe\nHigh Street"},
		{"other letters", "Caf\u00e9 \u6771\u4eac", "Caf\u00e9 \u6771\u4eac"},
		{"empty", "", ""},
		{"empty in quotes", `""`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := header + "2026-01-02," + tt.field + ",-1.00\n2026-01-03,City Buses,-2.00\n"
			check(t, strings.NewReader(input), []export.Transaction{
				tx(2026, 1, 2, tt.want, -100),
				tx(2026, 1, 3, "City Buses", -200),
			}, nil)
		})
	}
}

func TestReadLongLine(t *testing.T) {
	long := strings.Repeat("x", 200_000)
	input := header + "2026-01-02," + long + ",-1.00\n2026-01-03,City Buses,-2.00\n"
	got, skipped, err := export.Read(strings.NewReader(input))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if len(got) != 2 || len(skipped) != 0 {
		t.Fatalf("got %d transactions and %d skipped, want 2 and 0", len(got), len(skipped))
	}
	if got[0].Description != long {
		t.Errorf("description has %d bytes, want all %d", len(got[0].Description), len(long))
	}
}

func TestReadKeepsIdenticalRows(t *testing.T) {
	row := "2026-01-02,City Buses,-2.00\n"
	bus := tx(2026, 1, 2, "City Buses", -200)
	check(t, strings.NewReader(header+row+row+row), []export.Transaction{bus, bus, bus}, nil)
}

func TestReadLineEndings(t *testing.T) {
	lines := []string{
		"Date,Description,Amount",
		"2026-01-02,Corner Cafe,-4.50",
		"",
		"2026-01-03,City Buses,two",
		"2026-01-04,City Buses,-2.00",
	}
	tests := []struct {
		name, input string
	}{
		{"LF", strings.Join(lines, "\n") + "\n"},
		{"LF, none at the end", strings.Join(lines, "\n")},
		{"CRLF", strings.Join(lines, "\r\n") + "\r\n"},
		{"CRLF, none at the end", strings.Join(lines, "\r\n")},
		{"blank lines at the end", strings.Join(lines, "\n") + "\n\n\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			check(t, strings.NewReader(tt.input), []export.Transaction{
				tx(2026, 1, 2, "Corner Cafe", -450),
				tx(2026, 1, 4, "City Buses", -200),
			}, []export.Skipped{skip(4, `bad amount "two"`)})
		})
	}
}

func TestReadLineNumbersAfterLineBreakInQuotes(t *testing.T) {
	input := header +
		"2026-01-02,\"Corner Cafe\nHigh Street\nRiverside\",-4.50\n" + // lines 2 to 4
		"2026-01-03,City Buses,two\n" + // line 5
		"soon,\"Corner Cafe\nHigh Street\",-4.50\n" + // lines 6 and 7
		"2026-01-04,City Buses\n" // line 8
	check(t, strings.NewReader(input),
		[]export.Transaction{tx(2026, 1, 2, "Corner Cafe\nHigh Street\nRiverside", -450)},
		[]export.Skipped{
			skip(5, `bad amount "two"`),
			skip(6, `bad date "soon"`),
			skip(8, "expected 3 columns, found 2"),
		})
}

func TestReadGivesFirstReason(t *testing.T) {
	tests := []struct {
		name, row, reason string
	}{
		{"one column", "Corner Cafe", "expected 3 columns, found 1"},
		{"extra column", "2026-01-02,Corner Cafe,-1.00,99.00", "expected 3 columns, found 4"},
		{"comma at the end", "2026-01-02,Corner Cafe,-1.00,", "expected 3 columns, found 4"},
		{"columns before date", "soon,Corner Cafe", "expected 3 columns, found 2"},
		{"columns before amount", "2026-01-02,Corner Cafe,ten,99.00", "expected 3 columns, found 4"},
		{"date before amount", "soon,Corner Cafe,ten", `bad date "soon"`},
		{"spaces left out of the date", " soon ,Corner Cafe,-1.00", `bad date "soon"`},
		{"spaces left out of the amount", "2026-01-02,Corner Cafe, ten ", `bad amount "ten"`},
		{"quoting before columns", `2026-01-02,"Corner" Cafe`, "bad quoting"},
		{"quoting before date", `soon,"Corner" Cafe,ten`, "bad quoting"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := header + tt.row + "\n2026-01-03,City Buses,-2.00\n"
			check(t, strings.NewReader(input),
				[]export.Transaction{tx(2026, 1, 3, "City Buses", -200)},
				[]export.Skipped{skip(2, tt.reason)})
		})
	}
}

// A row with broken quoting costs that row and none of the rows after it.
func TestReadBadQuotingSkipsOneLine(t *testing.T) {
	tests := []struct {
		name, row string
	}{
		{"never closed", `2026-01-02,"Corner Cafe,-4.50`},
		{"never closed in the last column", `2026-01-02,Corner Cafe,"-4.50`},
		{"text after the closing quote", `2026-01-02,"Corner" Cafe,-4.50`},
		{"quote in a plain value", `2026-01-02,Corner 12" Cafe,-4.50`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plain := header + tt.row + "\n2026-01-03,City Buses,-2.00\n2026-01-04,City Buses,-2.50\n"
			buses := []export.Transaction{
				tx(2026, 1, 3, "City Buses", -200),
				tx(2026, 1, 4, "City Buses", -250),
			}
			check(t, strings.NewReader(plain), buses, []export.Skipped{skip(2, "bad quoting")})

			// A later quoted value must not be taken for the missing quote.
			quoted := plain + "2026-01-05,\"Lamp & Co, Riverside\",-60.00\n2026-01-06,City Buses,two\n"
			check(t, strings.NewReader(quoted),
				append(buses, tx(2026, 1, 5, "Lamp & Co, Riverside", -6000)),
				[]export.Skipped{skip(2, "bad quoting"), skip(6, `bad amount "two"`)})
		})
	}
}

func TestReadBadQuotingOnLastLine(t *testing.T) {
	input := header + "2026-01-02,City Buses,-2.00\n2026-01-03,\"Corner Cafe,-4.50"
	check(t, strings.NewReader(input),
		[]export.Transaction{tx(2026, 1, 2, "City Buses", -200)},
		[]export.Skipped{skip(3, "bad quoting")})
}

func TestReadHeaderOnly(t *testing.T) {
	for _, input := range []string{"Date,Description,Amount", header, header + "\n"} {
		t.Run(fmt.Sprintf("%q", input), func(t *testing.T) {
			check(t, strings.NewReader(input), nil, nil)
		})
	}
}

func TestReadRefusesFileWithoutHeader(t *testing.T) {
	row := "2026-01-02,Corner Cafe,-4.50\n"
	tests := []struct {
		name, input string
	}{
		{"empty", ""},
		{"starts with a transaction", row + row},
		{"column missing", "Date,Description\n" + row},
		{"extra column", "Date,Description,Amount,Balance\n" + row},
		{"other order", "Date,Amount,Description\n" + row},
		{"another file", "Match,Category\ngreenway,Groceries\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, skipped, err := export.Read(strings.NewReader(tt.input))
			if err == nil {
				t.Fatalf("no error; got %+v, skipped %+v", got, skipped)
			}
			if got != nil || skipped != nil {
				t.Errorf("with an error, got %+v and skipped %+v, want nil", got, skipped)
			}
		})
	}
}

func TestReadReportsFailedRead(t *testing.T) {
	broken := errors.New("disk unplugged")
	tests := []struct {
		name, before string
	}{
		{"at the start", ""},
		{"after the header", header},
		{"between rows", header + "2026-01-02,Corner Cafe,-4.50\nsoon,City Buses,-2.00\n"},
		{"inside an amount", header + "2026-01-02,Corner Cafe,-4.50\n2026-01-03,City Buses,-2"},
		{"inside quotes", header + "2026-01-02,\"Corner Cafe"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := io.MultiReader(strings.NewReader(tt.before), iotest.ErrReader(broken))
			got, skipped, err := export.Read(input)
			if !errors.Is(err, broken) {
				t.Fatalf("error is %v, want one that wraps %q", err, broken)
			}
			if got != nil || skipped != nil {
				t.Errorf("with an error, got %+v and skipped %+v, want nil", got, skipped)
			}
		})
	}
}
