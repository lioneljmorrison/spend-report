package export_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lioneljmorrison/spend-report/internal/export"
)

const header = "Date,Description,Amount\n"

// row is a transaction as a test writes it down.
type row struct {
	date        string
	description string
	amount      int64
}

func checkRows(t *testing.T, got []export.Transaction, want []row) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d transactions, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		date, err := time.Parse(time.DateOnly, w.date)
		if err != nil {
			t.Fatalf("bad date in the test: %v", err)
		}
		if !got[i].Date.Equal(date) {
			t.Errorf("transaction %d: date = %v, want %v", i, got[i].Date, date)
		}
		if got[i].Description != w.description {
			t.Errorf("transaction %d: description = %q, want %q", i, got[i].Description, w.description)
		}
		if got[i].Amount != w.amount {
			t.Errorf("transaction %d: amount = %d, want %d", i, got[i].Amount, w.amount)
		}
	}
}

func TestReadSamples(t *testing.T) {
	tests := []struct {
		sample string
		want   []row
	}{
		{"one-month", []row{
			{"2026-01-03", "Greenway Grocers", -5420},
			{"2026-01-05", "Corner Cafe", -450},
			{"2026-01-09", "GREENWAY GROCERS 114", -3105},
			{"2026-01-12", "City Buses", -2000},
			{"2026-01-25", "Harbour Books", -1550},
			{"2026-01-28", "Acme Payroll", 210000},
		}},
		{"refunds", []row{
			{"2026-02-02", "Lamp & Co, Riverside", -6000},
			{"2026-02-20", "Greenway Grocers", -4210},
			{"2026-01-15", "Greenway Grocers", -1875},
			{"2026-03-04", "Lamp & Co, Riverside", 6000},
			{"2026-03-06", "Greenway Grocers", -999},
			{"2026-01-30", "Lamp & Co, Riverside", -1875},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.sample, func(t *testing.T) {
			f, err := os.Open(filepath.Join("..", "..", "samples", tt.sample, "export.csv"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			got, skipped, err := export.Read(f)
			if err != nil {
				t.Fatalf("Read: %v", err)
			}
			checkRows(t, got, tt.want)
			checkSkipped(t, skipped, nil)
		})
	}
}

func TestReadHeaderOnly(t *testing.T) {
	got, skipped, err := export.Read(strings.NewReader(header))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	checkRows(t, got, nil)
	checkSkipped(t, skipped, nil)
}

func TestReadIgnoresBlankLines(t *testing.T) {
	in := header +
		"2026-04-01,Greenway Grocers,-12.00\n" +
		"\n" +
		"2026-04-09,Corner Cafe,-3.25\n" +
		"\n"
	got, skipped, err := export.Read(strings.NewReader(in))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	checkRows(t, got, []row{
		{"2026-04-01", "Greenway Grocers", -1200},
		{"2026-04-09", "Corner Cafe", -325},
	})
	checkSkipped(t, skipped, nil)
}

func TestReadKeepsRepeatedRows(t *testing.T) {
	in := header +
		"2026-04-01,City Buses,-2.00\n" +
		"2026-04-01,City Buses,-2.00\n"
	got, _, err := export.Read(strings.NewReader(in))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	checkRows(t, got, []row{
		{"2026-04-01", "City Buses", -200},
		{"2026-04-01", "City Buses", -200},
	})
}

func TestReadIgnoresSpacesAroundValues(t *testing.T) {
	tests := []struct {
		name string
		line string
		want row
	}{
		{"plain values", ` 2026-04-11 , Corner Cafe , -3.25 `, row{"2026-04-11", "Corner Cafe", -325}},
		{"before a quoted value", `2026-04-12, "Lamp & Co, Riverside", 60.00`, row{"2026-04-12", "Lamp & Co, Riverside", 6000}},
		{"inside the quotes", `" 2026-04-13 "," City Buses "," -20 "`, row{"2026-04-13", "City Buses", -2000}},
		{"spaces between words stay", `2026-04-14, Harbour  Books ,-1.50`, row{"2026-04-14", "Harbour  Books", -150}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _, err := export.Read(strings.NewReader(header + tt.line + "\n"))
			if err != nil {
				t.Fatalf("Read: %v", err)
			}
			checkRows(t, got, []row{tt.want})
		})
	}
}

func TestReadAmountsExactly(t *testing.T) {
	tests := []struct {
		amount string
		want   int64
	}{
		{"0", 0},
		{"0.00", 0},
		{"7", 700},
		{"-7", -700},
		{"4.5", 450},
		{"-4.5", -450},
		{"4.05", 405},
		{"-4.05", -405},
		{"0.05", 5},
		{"-0.05", -5},
		{"-0.5", -50},
		{"0.29", 29},
		{"1.15", 115},
		{"-4.35", -435},
		{"010.08", 1008},
		{"90071992547409.93", 9007199254740993},
		{"-90071992547409.93", -9007199254740993},
	}
	for _, tt := range tests {
		t.Run(tt.amount, func(t *testing.T) {
			in := header + "2026-01-05,Corner Cafe," + tt.amount + "\n"
			got, _, err := export.Read(strings.NewReader(in))
			if err != nil {
				t.Fatalf("Read: %v", err)
			}
			checkRows(t, got, []row{{"2026-01-05", "Corner Cafe", tt.want}})
		})
	}
}

func TestReadLeapDay(t *testing.T) {
	got, _, err := export.Read(strings.NewReader(header + "2028-02-29,Corner Cafe,-4.50\n"))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	checkRows(t, got, []row{{"2028-02-29", "Corner Cafe", -450}})
}

func checkSkipped(t *testing.T, got, want []export.Skipped) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d skipped rows, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		if got[i] != w {
			t.Errorf("skipped row %d: got %+v, want %+v", i, got[i], w)
		}
	}
}

func TestReadBadRowsSample(t *testing.T) {
	f, err := os.Open(filepath.Join("..", "..", "samples", "bad-rows", "export.csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	got, skipped, err := export.Read(f)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	checkRows(t, got, []row{
		{"2026-04-01", "Greenway Grocers", -1200},
		{"2026-04-11", "Corner Cafe", -325},
	})
	checkSkipped(t, skipped, []export.Skipped{
		{Line: 3, Reason: "bad date \"2026-04-31\""},
		{Line: 5, Reason: "bad amount \"1,204.50\""},
		{Line: 6, Reason: "expected 3 columns, found 2"},
	})
}

func TestReadSkippedUsesPhysicalStartLines(t *testing.T) {
	in := "\n" + header +
		"2026-04-07,\"Harbour\nBooks\",-2.10\n" +
		"\n" +
		"\" 2026-4-08 \",\"Corner\nCafe\",-1\n" +
		"2026-04-09,\"City\nBuses\"\n" +
		"2026-04-10,Market,\" 2. \"\n" +
		"2026-04-06,Book Stall,-7"
	got, skipped, err := export.Read(strings.NewReader(in))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	checkRows(t, got, []row{
		{"2026-04-07", "Harbour\nBooks", -210},
		{"2026-04-06", "Book Stall", -700},
	})
	checkSkipped(t, skipped, []export.Skipped{
		{Line: 6, Reason: "bad date \"2026-4-08\""},
		{Line: 8, Reason: "expected 3 columns, found 2"},
		{Line: 10, Reason: "bad amount \"2.\""},
	})
}

func TestReadSkipsOverflowAndKeepsAmountEndpoints(t *testing.T) {
	in := header +
		"2026-01-01,Market,92233720368547758.08\n" +
		"2026-01-02,Market,92233720368547758.07\n" +
		"2026-01-03,Market,-92233720368547758.09\n" +
		"2026-01-04,Market,-92233720368547758.08\n" +
		"2026-01-05,Market,92233720368547759.00\n"
	got, skipped, err := export.Read(strings.NewReader(in))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	checkRows(t, got, []row{
		{"2026-01-02", "Market", 9223372036854775807},
		{"2026-01-04", "Market", -9223372036854775808},
	})
	checkSkipped(t, skipped, []export.Skipped{
		{Line: 2, Reason: "bad amount \"92233720368547758.08\""},
		{Line: 4, Reason: "bad amount \"-92233720368547758.09\""},
		{Line: 6, Reason: "bad amount \"92233720368547759.00\""},
	})
}
