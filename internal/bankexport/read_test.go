package bankexport_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lioneljmorrison/spend-report/internal/bankexport"
)

type transaction struct {
	date        string
	description string
	amountCents string
}

type skip struct {
	line   int
	reason string
}

func assertTransactions(t *testing.T, got []bankexport.Transaction, want []transaction) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("Read returned %d transactions, want %d: %+v", len(got), len(want), got)
	}
	counts := make(map[transaction]int)
	for _, tx := range want {
		counts[tx]++
	}
	for _, tx := range got {
		value := transaction{tx.Date.Format(time.DateOnly), tx.Description, tx.AmountCents.String()}
		if counts[value] == 0 {
			t.Errorf("unexpected transaction: %+v", value)
		}
		counts[value]--
	}
}

func assertSkipped(t *testing.T, got []bankexport.Skipped, want []skip) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("Read skipped %d rows, want %d: %+v", len(got), len(want), got)
	}
	for i, row := range want {
		if got[i].Line != row.line || got[i].Reason != row.reason {
			t.Errorf("skipped row %d is line %d %q, want line %d %q", i, got[i].Line, got[i].Reason, row.line, row.reason)
		}
	}
}

func TestReadTransactionValues(t *testing.T) {
	const input = "Date,Description,Amount\n" +
		"2028-02-29,  Nori Books  ,  -0.29  \n" +
		"2028-03-01,\"  Lake Cafe, West  \",-4.5\n" +
		"2028-03-02,FAIR RIDE,-20\n" +
		"2028-03-03,North Payroll,2100.00\n" +
		"2028-03-04,Desk Refund,3.7\n" +
		"2028-03-05,Cash Credit,7\n" +
		"2028-03-06,Adjustment,0.00\n" +
		"2028-03-07,Transfer,90071992547409.93\n"

	got, _, err := bankexport.Read(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	assertTransactions(t, got, []transaction{
		{"2028-02-29", "Nori Books", "-29"},
		{"2028-03-01", "Lake Cafe, West", "-450"},
		{"2028-03-02", "FAIR RIDE", "-2000"},
		{"2028-03-03", "North Payroll", "210000"},
		{"2028-03-04", "Desk Refund", "370"},
		{"2028-03-05", "Cash Credit", "700"},
		{"2028-03-06", "Adjustment", "0"},
		{"2028-03-07", "Transfer", "9007199254740993"},
	})
}

func TestReadExportFile(t *testing.T) {
	const input = "Date,Description,Amount\n" +
		" 2028-03-11 ,\"Market, East\",-9.99\n" +
		"\n" +
		"2028-03-08,Market Credit,9.99\n" +
		" 2028-03-11 ,\"Market, East\",-9.99\n"

	path := filepath.Join(t.TempDir(), "export.csv")
	if err := os.WriteFile(path, []byte(input), 0600); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	got, _, err := bankexport.Read(file)
	if err != nil {
		t.Fatal(err)
	}
	assertTransactions(t, got, []transaction{
		{"2028-03-11", "Market, East", "-999"},
		{"2028-03-08", "Market Credit", "999"},
		{"2028-03-11", "Market, East", "-999"},
	})
}

func TestReadHeaderOnly(t *testing.T) {
	got, _, err := bankexport.Read(strings.NewReader("Date,Description,Amount\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("Read returned %d transactions for a header-only export", len(got))
	}
}

func TestReadRejectsInvalidHeader(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{"empty file", ""},
		{"data without header", "2028-03-01,Map Shop,-3.25\n"},
		{"different column name", "Date,Memo,Amount\n2028-03-01,Map Shop,-3.25\n"},
		{"reordered columns", "Date,Amount,Description\n2028-03-01,-3.25,Map Shop\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, _, err := bankexport.Read(strings.NewReader(tt.input)); err == nil {
				t.Error("Read accepted an invalid export header")
			}
		})
	}
}

func TestReadSkipsBadRowsAndKeepsTheRest(t *testing.T) {
	const input = "Date,Description,Amount\n" +
		"2026-04-01,Greenway Grocers,-12.00\n" +
		"2026-04-31,Greenway Grocers,-7.00\n" +
		"\n" +
		"2026-04-09,Corner Cafe,\"1,204.50\"\n" +
		"2026-04-10,Corner Cafe\n" +
		"2026-04-11, Corner Cafe , -3.25 \n"

	got, skipped, err := bankexport.Read(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	assertTransactions(t, got, []transaction{
		{"2026-04-01", "Greenway Grocers", "-1200"},
		{"2026-04-11", "Corner Cafe", "-325"},
	})
	assertSkipped(t, skipped, []skip{
		{3, `bad date "2026-04-31"`},
		{5, `bad amount "1,204.50"`},
		{6, "expected 3 columns, found 2"},
	})
}

func TestReadBadRowsSample(t *testing.T) {
	file, err := os.Open(filepath.Join("..", "..", "samples", "bad-rows", "export.csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	got, skipped, err := bankexport.Read(file)
	if err != nil {
		t.Fatal(err)
	}
	assertTransactions(t, got, []transaction{
		{"2026-04-01", "Greenway Grocers", "-1200"},
		{"2026-04-11", "Corner Cafe", "-325"},
	})
	assertSkipped(t, skipped, []skip{
		{3, `bad date "2026-04-31"`},
		{5, `bad amount "1,204.50"`},
		{6, "expected 3 columns, found 2"},
	})
}

func TestReadSkipsOnlyBadRows(t *testing.T) {
	const input = "Date,Description,Amount\n" +
		"2028-04-31,Map Shop,-3.25\n" +
		"2028-04-01,Map Shop\n"

	got, skipped, err := bankexport.Read(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	assertTransactions(t, got, nil)
	assertSkipped(t, skipped, []skip{
		{2, `bad date "2028-04-31"`},
		{3, "expected 3 columns, found 2"},
	})
}

func TestReadSkipsInvalidRows(t *testing.T) {
	const prefix = "Date,Description,Amount\n2028-03-01,Map Shop,-3.25\n"
	const suffix = "2028-03-02,Map Credit,1.50\n"
	tests := []struct {
		name   string
		row    string
		reason string
	}{
		{"impossible date", "2028-04-31,Map Shop,-3.25", `bad date "2028-04-31"`},
		{"non-leap day", "2027-02-29,Map Shop,-3.25", `bad date "2027-02-29"`},
		{"unpadded date", "2028-4-01,Map Shop,-3.25", `bad date "2028-4-01"`},
		{"two-digit year", "28-04-01,Map Shop,-3.25", `bad date "28-04-01"`},
		{"grouped amount", `2028-04-01,Map Shop,"1,204.50"`, `bad amount "1,204.50"`},
		{"plus sign", "2028-04-01,Map Shop,+3.25", `bad amount "+3.25"`},
		{"extra fractional digit", "2028-04-01,Map Shop,-3.250", `bad amount "-3.250"`},
		{"missing whole digits", "2028-04-01,Map Shop,.25", `bad amount ".25"`},
		{"missing fractional digits", "2028-04-01,Map Shop,3.", `bad amount "3."`},
		{"lone minus sign", "2028-04-01,Map Shop,-", `bad amount "-"`},
		{"double minus sign", "2028-04-01,Map Shop,--3.25", `bad amount "--3.25"`},
		{"missing amount", "2028-04-01,Map Shop,", `bad amount ""`},
		{"one column", "2028-04-01", "expected 3 columns, found 1"},
		{"too few columns", "2028-04-01,Map Shop", "expected 3 columns, found 2"},
		{"too many columns", "2028-04-01,Map Shop,-3.25,extra", "expected 3 columns, found 4"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, skipped, err := bankexport.Read(strings.NewReader(prefix + tt.row + "\n" + suffix))
			if err != nil {
				t.Fatal(err)
			}
			assertTransactions(t, got, []transaction{
				{"2028-03-01", "Map Shop", "-325"},
				{"2028-03-02", "Map Credit", "150"},
			})
			assertSkipped(t, skipped, []skip{{3, tt.reason}})
		})
	}
}

func TestReadSkipReasonsUseTrimmedValues(t *testing.T) {
	const prefix = "Date,Description,Amount\n2026-04-01,Map Shop,-3.25\n"
	const suffix = "2026-04-02,Map Credit,1.50\n"
	tests := []struct {
		name   string
		row    string
		reason string
	}{
		{"padded bad date", " 2026-04-31 ,Map Shop,-3.25", `bad date "2026-04-31"`},
		{"padded bad amount", "2026-04-12,Corner Cafe, +3.25 ", `bad amount "+3.25"`},
		{"padded grouped amount", `2026-04-13,Corner Cafe,"  1,204.50  "`, `bad amount "1,204.50"`},
		{"padded extra digit", "2026-04-14 ,Map Shop, -3.250 ", `bad amount "-3.250"`},
		{"blank date", "  ,Map Shop,-3.25", `bad date ""`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, skipped, err := bankexport.Read(strings.NewReader(prefix + tt.row + "\n" + suffix))
			if err != nil {
				t.Fatal(err)
			}
			assertTransactions(t, got, []transaction{
				{"2026-04-01", "Map Shop", "-325"},
				{"2026-04-02", "Map Credit", "150"},
			})
			assertSkipped(t, skipped, []skip{{3, tt.reason}})
		})
	}
}

func TestReadSkipLinesCountMultilineRows(t *testing.T) {
	const input = "Date,Description,Amount\n2026-04-01,Map Shop,-3.25\n2026-04-02,\"Map\nShop\"\n2026-04-03,Map Shop,-1.00\n"

	got, skipped, err := bankexport.Read(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	assertTransactions(t, got, []transaction{
		{"2026-04-01", "Map Shop", "-325"},
		{"2026-04-03", "Map Shop", "-100"},
	})
	assertSkipped(t, skipped, []skip{{3, "expected 3 columns, found 2"}})
}

func TestReadRejectsUnclosedQuote(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{"alone", "Date,Description,Amount\n2028-04-01,\"Map Shop,-3.25\n"},
		{"after a skipped row", "Date,Description,Amount\n2028-04-31,Map Shop,-3.25\n2028-04-01,\"Map Shop,-3.25\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, _, err := bankexport.Read(strings.NewReader(tt.input)); err == nil {
				t.Error("Read accepted a row with an unclosed quote")
			}
		})
	}
}
