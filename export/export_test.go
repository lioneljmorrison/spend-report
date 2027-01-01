package export

import (
	"os"
	"strings"
	"testing"
	"time"
)

func readFile(t *testing.T, path string) []Transaction {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	got, err := Read(f)
	if err != nil {
		t.Fatalf("Read(%s): %v", path, err)
	}
	return got
}

func day(year int, month time.Month, d int) time.Time {
	return time.Date(year, month, d, 0, 0, 0, 0, time.UTC)
}

func checkTransactions(t *testing.T, got, want []Transaction) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d transactions, want %d: %+v", len(got), len(want), got)
	}
	for _, g := range got {
		if g.Date.Location() != time.UTC {
			t.Errorf("date %v is not in UTC", g.Date)
		}
	}
	for _, w := range want {
		found := false
		for _, g := range got {
			if g.Date.Equal(w.Date) && g.Description == w.Description && g.Amount == w.Amount {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("missing %+v in %+v", w, got)
		}
	}
}

func TestReadOneMonthSample(t *testing.T) {
	got := readFile(t, "../samples/one-month/export.csv")
	checkTransactions(t, got, []Transaction{
		{Date: day(2026, time.January, 3), Description: "Greenway Grocers", Amount: -5420},
		{Date: day(2026, time.January, 5), Description: "Corner Cafe", Amount: -450},
		{Date: day(2026, time.January, 9), Description: "GREENWAY GROCERS 114", Amount: -3105},
		{Date: day(2026, time.January, 12), Description: "City Buses", Amount: -2000},
		{Date: day(2026, time.January, 25), Description: "Harbour Books", Amount: -1550},
		{Date: day(2026, time.January, 28), Description: "Acme Payroll", Amount: 210000},
	})
}

func TestReadRefundsSample(t *testing.T) {
	got := readFile(t, "../samples/refunds/export.csv")
	checkTransactions(t, got, []Transaction{
		{Date: day(2026, time.February, 2), Description: "Lamp & Co, Riverside", Amount: -6000},
		{Date: day(2026, time.February, 20), Description: "Greenway Grocers", Amount: -4210},
		{Date: day(2026, time.January, 15), Description: "Greenway Grocers", Amount: -1875},
		{Date: day(2026, time.March, 4), Description: "Lamp & Co, Riverside", Amount: 6000},
		{Date: day(2026, time.March, 6), Description: "Greenway Grocers", Amount: -999},
		{Date: day(2026, time.January, 30), Description: "Lamp & Co, Riverside", Amount: -1875},
	})
}

func TestReadAmountsInCents(t *testing.T) {
	cases := []struct {
		amount string
		want   int64
	}{
		{"0.29", 29},
		{"-0.07", -7},
		{"0.5", 50},
		{"-4.5", -450},
		{"1.10", 110},
		{"-20", -2000},
		{"2100.00", 210000},
		{"-999.99", -99999},
		{"90071992547409.93", 9007199254740993},
		{"-90071992547409.93", -9007199254740993},
	}
	for _, c := range cases {
		input := "Date,Description,Amount\n2026-01-01,Shop," + c.amount + "\n"
		got, err := Read(strings.NewReader(input))
		if err != nil {
			t.Fatalf("Read(amount %s): %v", c.amount, err)
		}
		if len(got) != 1 {
			t.Fatalf("amount %s: got %d transactions, want 1", c.amount, len(got))
		}
		if got[0].Amount != c.want {
			t.Errorf("amount %s: got %d cents, want %d", c.amount, got[0].Amount, c.want)
		}
	}
}

func TestReadTrimsSpaces(t *testing.T) {
	input := "Date,Description,Amount\n 2026-04-11, Corner Cafe , -3.25 \n2026-04-12 ,Harbour Books,  7 \n"
	got, err := Read(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	checkTransactions(t, got, []Transaction{
		{Date: day(2026, time.April, 11), Description: "Corner Cafe", Amount: -325},
		{Date: day(2026, time.April, 12), Description: "Harbour Books", Amount: 700},
	})
}

func TestReadKeepsRepeatedRows(t *testing.T) {
	input := "Date,Description,Amount\n2026-05-01,Corner Cafe,-4.50\n2026-05-01,Corner Cafe,-4.50\n2026-05-01,Corner Cafe,-4.50\n"
	got, err := Read(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	checkTransactions(t, got, []Transaction{
		{Date: day(2026, time.May, 1), Description: "Corner Cafe", Amount: -450},
		{Date: day(2026, time.May, 1), Description: "Corner Cafe", Amount: -450},
		{Date: day(2026, time.May, 1), Description: "Corner Cafe", Amount: -450},
	})
}

func TestReadHeaderOnlyHasNoTransactions(t *testing.T) {
	got, err := Read(strings.NewReader("Date,Description,Amount\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("got %d transactions, want 0: %+v", len(got), got)
	}
}
