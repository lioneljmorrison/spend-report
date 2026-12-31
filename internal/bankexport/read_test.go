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

	got, err := bankexport.Read(strings.NewReader(input))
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

	got, err := bankexport.Read(file)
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
	got, err := bankexport.Read(strings.NewReader("Date,Description,Amount\n"))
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
			if _, err := bankexport.Read(strings.NewReader(tt.input)); err == nil {
				t.Error("Read accepted an invalid export header")
			}
		})
	}
}

func TestReadRejectsInvalidRows(t *testing.T) {
	const prefix = "Date,Description,Amount\n2028-03-01,Map Shop,-3.25\n"
	tests := []struct {
		name string
		row  string
	}{
		{"impossible date", "2028-04-31,Map Shop,-3.25"},
		{"unpadded date", "2028-4-01,Map Shop,-3.25"},
		{"grouped amount", "2028-04-01,Map Shop,\"1,204.50\""},
		{"plus sign", "2028-04-01,Map Shop,+3.25"},
		{"extra fractional digit", "2028-04-01,Map Shop,-3.250"},
		{"missing whole digits", "2028-04-01,Map Shop,.25"},
		{"missing fractional digits", "2028-04-01,Map Shop,3."},
		{"missing amount", "2028-04-01,Map Shop,"},
		{"too few columns", "2028-04-01,Map Shop"},
		{"too many columns", "2028-04-01,Map Shop,-3.25,extra"},
		{"unclosed quoted field", "2028-04-01,\"Map Shop,-3.25"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := bankexport.Read(strings.NewReader(prefix + tt.row + "\n")); err == nil {
				t.Error("Read accepted an invalid export row")
			}
		})
	}
}
