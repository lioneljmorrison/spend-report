package export_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/lioneljmorrison/spend-report/export"
)

const header = "Date,Description,Amount\n"

func transaction(year int, month time.Month, day int, description string, cents int64) export.Transaction {
	return export.Transaction{
		Date:        time.Date(year, month, day, 0, 0, 0, 0, time.UTC),
		Description: description,
		Amount:      cents,
	}
}

func checkTransactions(t *testing.T, got, want []export.Transaction) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d transactions, want %d: %v", len(got), len(want), got)
	}
	for i := range want {
		if !got[i].Date.Equal(want[i].Date) {
			t.Errorf("transaction %d: date %v, want %v", i, got[i].Date, want[i].Date)
		}
		if got[i].Description != want[i].Description {
			t.Errorf("transaction %d: description %q, want %q", i, got[i].Description, want[i].Description)
		}
		if got[i].Amount != want[i].Amount {
			t.Errorf("transaction %d: amount %d, want %d", i, got[i].Amount, want[i].Amount)
		}
	}
}

func TestReadSamples(t *testing.T) {
	tests := []struct {
		sample string
		want   []export.Transaction
	}{
		{"one-month", []export.Transaction{
			transaction(2026, time.January, 3, "Greenway Grocers", -5420),
			transaction(2026, time.January, 5, "Corner Cafe", -450),
			transaction(2026, time.January, 9, "GREENWAY GROCERS 114", -3105),
			transaction(2026, time.January, 12, "City Buses", -2000),
			transaction(2026, time.January, 25, "Harbour Books", -1550),
			transaction(2026, time.January, 28, "Acme Payroll", 210000),
		}},
		{"refunds", []export.Transaction{
			transaction(2026, time.February, 2, "Lamp & Co, Riverside", -6000),
			transaction(2026, time.February, 20, "Greenway Grocers", -4210),
			transaction(2026, time.January, 15, "Greenway Grocers", -1875),
			transaction(2026, time.March, 4, "Lamp & Co, Riverside", 6000),
			transaction(2026, time.March, 6, "Greenway Grocers", -999),
			transaction(2026, time.January, 30, "Lamp & Co, Riverside", -1875),
		}},
	}
	for _, tt := range tests {
		t.Run(tt.sample, func(t *testing.T) {
			f, err := os.Open(filepath.Join("..", "samples", tt.sample, "export.csv"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			got, skipped, err := export.Read(f)
			if err != nil {
				t.Fatalf("Read: %v", err)
			}
			checkTransactions(t, got, tt.want)
			checkSkipped(t, skipped, nil)
		})
	}
}

func TestReadRows(t *testing.T) {
	tests := []struct {
		name string
		rows string
		want []export.Transaction
	}{
		{"header only", "", nil},
		{"identical rows", "2026-05-02,Corner Cafe,-3.20\n2026-05-02,Corner Cafe,-3.20\n", []export.Transaction{
			transaction(2026, time.May, 2, "Corner Cafe", -320),
			transaction(2026, time.May, 2, "Corner Cafe", -320),
		}},
		{"no newline after the last row", "2026-05-02,Corner Cafe,-3.20\n2026-05-03,City Buses,-2", []export.Transaction{
			transaction(2026, time.May, 2, "Corner Cafe", -320),
			transaction(2026, time.May, 3, "City Buses", -200),
		}},
		{"blank line between rows", "2026-05-02,Corner Cafe,-3.20\n\n2026-05-03,City Buses,-2\n", []export.Transaction{
			transaction(2026, time.May, 2, "Corner Cafe", -320),
			transaction(2026, time.May, 3, "City Buses", -200),
		}},
		{"leap day", "2028-02-29,Harbour Books,-8.00\n", []export.Transaction{
			transaction(2028, time.February, 29, "Harbour Books", -800),
		}},
		{"quotes inside a description", "2026-05-04,\"The \"\"Old\"\" Mill, Riverside\",-7.10\n", []export.Transaction{
			transaction(2026, time.May, 4, `The "Old" Mill, Riverside`, -710),
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _, err := export.Read(strings.NewReader(header + tt.rows))
			if err != nil {
				t.Fatalf("Read: %v", err)
			}
			checkTransactions(t, got, tt.want)
		})
	}
}

func TestReadIgnoresSpacesAroundValues(t *testing.T) {
	tests := []struct {
		name string
		row  string
		want export.Transaction
	}{
		{"before", "  2026-04-11,  Corner Cafe,  -3.25", transaction(2026, time.April, 11, "Corner Cafe", -325)},
		{"after", "2026-04-11  ,Corner Cafe  ,-3.25  ", transaction(2026, time.April, 11, "Corner Cafe", -325)},
		{"both sides", " 2026-04-11 , Corner Cafe , 3.25 ", transaction(2026, time.April, 11, "Corner Cafe", 325)},
		{"before a quoted value", "2026-04-11, \"Lamp & Co, Riverside\", -60.00", transaction(2026, time.April, 11, "Lamp & Co, Riverside", -6000)},
		{"inside a value stay", "2026-04-11, Corner  Cafe 12 ,-3.25", transaction(2026, time.April, 11, "Corner  Cafe 12", -325)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _, err := export.Read(strings.NewReader(header + tt.row + "\n"))
			if err != nil {
				t.Fatalf("Read: %v", err)
			}
			checkTransactions(t, got, []export.Transaction{tt.want})
		})
	}
}

func TestReadKeepsAmountsExact(t *testing.T) {
	tests := []struct {
		amount string
		want   int64
	}{
		{"20", 2000},
		{"-20", -2000},
		{"4.5", 450},
		{"-4.5", -450},
		{"4.05", 405},
		{"-4.05", -405},
		{"0", 0},
		{"0.00", 0},
		{"0.07", 7},
		{"-0.05", -5},
		{"-0.5", -50},
		// Times 100 as a float64, these fall just short of the whole cent.
		{"0.29", 29},
		{"-19.99", -1999},
		{"1.15", 115},
		// More cents than a float64 can count one by one.
		{"90071992547409.93", 9007199254740993},
		{"-90071992547409.93", -9007199254740993},
	}
	for _, tt := range tests {
		t.Run(tt.amount, func(t *testing.T) {
			got, _, err := export.Read(strings.NewReader(header + "2026-01-05,Corner Cafe," + tt.amount + "\n"))
			if err != nil {
				t.Fatalf("Read: %v", err)
			}
			checkTransactions(t, got, []export.Transaction{
				transaction(2026, time.January, 5, "Corner Cafe", tt.want),
			})
		})
	}
}

func TestReadReportsInputFailure(t *testing.T) {
	broken := errors.New("disk unplugged")
	tests := []struct {
		name   string
		before string
	}{
		{"at the start", ""},
		{"after the header", header},
		{"between rows", header + "2026-01-05,Corner Cafe,-4.50\n"},
		{"inside a description", header + "2026-01-05,Corner Cafe,-4.50\n2026-01-06,City B"},
		{"inside an amount", header + "2026-01-05,Corner Cafe,-4.50\n2026-01-06,City Buses,-2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := export.Read(io.MultiReader(strings.NewReader(tt.before), iotest.ErrReader(broken)))
			if !errors.Is(err, broken) {
				t.Fatalf("Read error = %v, want %v", err, broken)
			}
		})
	}
}
