package export

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

func readFile(t *testing.T, path string) []Transaction {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	got, skipped, err := Read(f)
	if err != nil {
		t.Fatalf("Read(%s): %v", path, err)
	}
	if len(skipped) != 0 {
		t.Errorf("Read(%s) skipped rows %+v, want none", path, skipped)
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
		got, _, err := Read(strings.NewReader(input))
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

func TestReadMinimumInt64Amount(t *testing.T) {
	accepted := []struct {
		amount string
		want   int64
	}{
		{"92233720368547758.07", 9223372036854775807},
		{"-92233720368547758.08", -9223372036854775808},
		{"-092233720368547758.08", -9223372036854775808},
	}
	for _, c := range accepted {
		input := "Date,Description,Amount\n2027-01-01,Shop," + c.amount + "\n"
		got, skipped, err := Read(strings.NewReader(input))
		if err != nil {
			t.Fatalf("Read(amount %s): %v", c.amount, err)
		}
		if len(skipped) != 0 {
			t.Fatalf("amount %s: skipped rows %+v, want none", c.amount, skipped)
		}
		if len(got) != 1 {
			t.Fatalf("amount %s: got %d transactions, want 1", c.amount, len(got))
		}
		if got[0].Amount != c.want {
			t.Errorf("amount %s: got %d cents, want %d", c.amount, got[0].Amount, c.want)
		}
	}

	rejected := []string{
		"92233720368547758.08",
		"-92233720368547758.09",
		"-92233720368547759",
		"-9223372036854775808.00",
	}
	for _, amount := range rejected {
		input := "Date,Description,Amount\n2027-01-01,Shop," + amount + "\n"
		got, skipped, err := Read(strings.NewReader(input))
		if err != nil {
			t.Fatalf("Read(amount %s): %v", amount, err)
		}
		if len(got) != 0 {
			t.Errorf("amount %s: got transactions %+v, want none", amount, got)
		}
		want := []SkippedRow{{Line: 2, Reason: `bad amount "` + amount + `"`}}
		if !slices.Equal(skipped, want) {
			t.Errorf("amount %s: got skipped rows %+v, want %+v", amount, skipped, want)
		}
	}
}

func TestReadTrimsSpaces(t *testing.T) {
	input := "Date,Description,Amount\n 2026-04-11, Corner Cafe , -3.25 \n2026-04-12 ,Harbour Books,  7 \n"
	got, _, err := Read(strings.NewReader(input))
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
	got, _, err := Read(strings.NewReader(input))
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
	got, skipped, err := Read(strings.NewReader("Date,Description,Amount\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("got %d transactions, want 0: %+v", len(got), got)
	}
	if len(skipped) != 0 {
		t.Errorf("got skipped rows %+v, want none", skipped)
	}
}

func TestReadBadRowsSample(t *testing.T) {
	f, err := os.Open("../samples/bad-rows/export.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	got, skipped, err := Read(f)
	if err != nil {
		t.Fatal(err)
	}
	checkTransactions(t, got, []Transaction{
		{Date: day(2026, time.April, 1), Description: "Greenway Grocers", Amount: -1200},
		{Date: day(2026, time.April, 11), Description: "Corner Cafe", Amount: -325},
	})
	want := []SkippedRow{
		{Line: 3, Reason: `bad date "2026-04-31"`},
		{Line: 5, Reason: `bad amount "1,204.50"`},
		{Line: 6, Reason: "expected 3 columns, found 2"},
	}
	if !slices.Equal(skipped, want) {
		t.Errorf("got skipped rows %+v, want %+v", skipped, want)
	}
}

func TestReadSkipsInvalidRows(t *testing.T) {
	cases := []struct {
		name   string
		row    string
		reason string
	}{
		{"date format", " 2027-2-01 ,Shop,-2", `bad date "2027-2-01"`},
		{"empty date", ",Shop,-2", `bad date ""`},
		{"empty amount", "2027-02-01,Shop,  ", `bad amount ""`},
		{"plus sign", "2027-02-01,Shop, +1.00 ", `bad amount "+1.00"`},
		{"missing whole digits", "2027-02-01,Shop,.25", `bad amount ".25"`},
		{"missing fractional digits", "2027-02-01,Shop,1.", `bad amount "1."`},
		{"too many fractional digits", "2027-02-01,Shop,1.234", `bad amount "1.234"`},
		{"one column", "2027-02-01", "expected 3 columns, found 1"},
		{"extra column", "2027-02-01,Shop,-2,extra", "expected 3 columns, found 4"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			input := "Date,Description,Amount\n" + c.row + "\n2027-02-02,Market,-4\n" + c.row + "\n"
			got, skipped, err := Read(strings.NewReader(input))
			if err != nil {
				t.Fatal(err)
			}
			checkTransactions(t, got, []Transaction{
				{Date: day(2027, time.February, 2), Description: "Market", Amount: -400},
			})
			want := []SkippedRow{
				{Line: 2, Reason: c.reason},
				{Line: 4, Reason: c.reason},
			}
			if !slices.Equal(skipped, want) {
				t.Errorf("got skipped rows %+v, want %+v", skipped, want)
			}
		})
	}
}

func TestReadReportsRecordStartLines(t *testing.T) {
	input := "Date,Description,Amount\n" +
		"2027-02-30,\"Tile\nShop\",-2\n" +
		"\n" +
		"2027-02-01,\"Oak\nShop\"\n" +
		"2027-02-01,\"Cedar\nShop\", 3.456 \n"
	got, skipped, err := Read(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("got transactions %+v, want none", got)
	}
	want := []SkippedRow{
		{Line: 2, Reason: `bad date "2027-02-30"`},
		{Line: 5, Reason: "expected 3 columns, found 2"},
		{Line: 7, Reason: `bad amount "3.456"`},
	}
	if !slices.Equal(skipped, want) {
		t.Errorf("got skipped rows %+v, want %+v", skipped, want)
	}
}

func TestReadKeepsInputErrorsFatal(t *testing.T) {
	t.Run("wrong-width header", func(t *testing.T) {
		input := "Date,Amount\n2027-02-01,Shop,-2\n"
		if _, _, err := Read(strings.NewReader(input)); err == nil {
			t.Fatal("Read succeeded with a wrong-width header")
		}
	})
	t.Run("reader error after a bad row", func(t *testing.T) {
		input := "Date,Description,Amount\n2027-02-01,Shop,bad\n"
		r := iotest.TimeoutReader(strings.NewReader(input))
		if _, _, err := Read(r); !errors.Is(err, iotest.ErrTimeout) {
			t.Errorf("Read returned %v, want %v", err, iotest.ErrTimeout)
		}
	})
}

func TestReadSkipsMalformedCSVRows(t *testing.T) {
	input := "Date,Description,Amount\n" +
		"2027-02-01,Tile,-1\n" +
		"\n" +
		"2027-02-02,Sh\"op,-2\n" +
		"2027-02-03,Market,-4\n" +
		"2027-02-04,\"Oak\nShop,-5\n"
	got, skipped, err := Read(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	checkTransactions(t, got, []Transaction{
		{Date: day(2027, time.February, 1), Description: "Tile", Amount: -100},
		{Date: day(2027, time.February, 3), Description: "Market", Amount: -400},
	})
	want := []SkippedRow{
		{Line: 4, Reason: `bad CSV: bare " in non-quoted-field`},
		{Line: 6, Reason: `bad CSV: extraneous or missing " in quoted-field`},
	}
	if !slices.Equal(skipped, want) {
		t.Errorf("got skipped rows %+v, want %+v", skipped, want)
	}
}
