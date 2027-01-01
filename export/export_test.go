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

func day(year int, month time.Month, d int) time.Time {
	return time.Date(year, month, d, 0, 0, 0, 0, time.UTC)
}

func check(t *testing.T, got, want []export.Transaction) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d transactions, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		g := got[i]
		if !g.Date.Equal(w.Date) || g.Description != w.Description || g.Amount != w.Amount {
			t.Errorf("transaction %d: got %+v, want %+v", i, g, w)
		}
	}
}

func TestReadSamples(t *testing.T) {
	tests := []struct {
		sample string
		want   []export.Transaction
	}{
		{"one-month", []export.Transaction{
			{day(2026, 1, 3), "Greenway Grocers", -5420},
			{day(2026, 1, 5), "Corner Cafe", -450},
			{day(2026, 1, 9), "GREENWAY GROCERS 114", -3105},
			{day(2026, 1, 12), "City Buses", -2000},
			{day(2026, 1, 25), "Harbour Books", -1550},
			{day(2026, 1, 28), "Acme Payroll", 210000},
		}},
		{"refunds", []export.Transaction{
			{day(2026, 2, 2), "Lamp & Co, Riverside", -6000},
			{day(2026, 2, 20), "Greenway Grocers", -4210},
			{day(2026, 1, 15), "Greenway Grocers", -1875},
			{day(2026, 3, 4), "Lamp & Co, Riverside", 6000},
			{day(2026, 3, 6), "Greenway Grocers", -999},
			{day(2026, 1, 30), "Lamp & Co, Riverside", -1875},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.sample, func(t *testing.T) {
			f, err := os.Open(filepath.Join("..", "samples", tt.sample, "export.csv"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			got, err := export.Read(f)
			if err != nil {
				t.Fatal(err)
			}
			check(t, got, tt.want)
		})
	}
}

func TestReadHeaderOnly(t *testing.T) {
	got, err := export.Read(strings.NewReader(header))
	if err != nil {
		t.Fatal(err)
	}
	check(t, got, nil)
}

func TestReadIgnoresSpacesAroundValues(t *testing.T) {
	in := header +
		"2026-04-11, Corner Cafe , -3.25 \n" +
		"  2026-04-12  ,City Buses,  20\n"
	got, err := export.Read(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	check(t, got, []export.Transaction{
		{day(2026, 4, 11), "Corner Cafe", -325},
		{day(2026, 4, 12), "City Buses", 2000},
	})
}

func TestReadIgnoresBlankLines(t *testing.T) {
	in := header +
		"2026-04-01,Greenway Grocers,-12.00\n" +
		"\n" +
		"2026-04-02,Corner Cafe,-3.25\n" +
		"\n"
	got, err := export.Read(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	check(t, got, []export.Transaction{
		{day(2026, 4, 1), "Greenway Grocers", -1200},
		{day(2026, 4, 2), "Corner Cafe", -325},
	})
}

func TestReadKeepsAmountsExact(t *testing.T) {
	tests := []struct {
		amount string
		want   int64
	}{
		{"0", 0},
		{"7", 700},
		{"7.5", 750},
		{"7.05", 705},
		{"0.29", 29},
		{"-0.5", -50},
		{"-0.05", -5},
		{"-1.15", -115},
		{"-19.99", -1999},
		{"90071992547409.93", 9007199254740993},
		{"-90071992547409.93", -9007199254740993},
	}
	for _, tt := range tests {
		t.Run(tt.amount, func(t *testing.T) {
			got, err := export.Read(strings.NewReader(header + "2026-04-01,Corner Cafe," + tt.amount + "\n"))
			if err != nil {
				t.Fatal(err)
			}
			check(t, got, []export.Transaction{{day(2026, 4, 1), "Corner Cafe", tt.want}})
		})
	}
}

func TestReadLeapDay(t *testing.T) {
	got, err := export.Read(strings.NewReader(header + "2028-02-29,Corner Cafe,-3.25\n"))
	if err != nil {
		t.Fatal(err)
	}
	check(t, got, []export.Transaction{{day(2028, 2, 29), "Corner Cafe", -325}})
}

// refuse checks that one bad row between two good ones makes Read fail.
func refuse(t *testing.T, row string) {
	t.Helper()
	in := header +
		"2026-04-01,Greenway Grocers,-12.00\n" +
		row + "\n" +
		"2026-04-30,Greenway Grocers,-7.00\n"
	got, err := export.Read(strings.NewReader(in))
	if err == nil {
		t.Errorf("row %q: got %+v and no error, want an error", row, got)
	}
}

func TestReadRefusesBadDate(t *testing.T) {
	for _, date := range []string{
		"",
		"2026-04-31",
		"2026-02-29",
		"2026-13-01",
		"2026-4-1",
		"01/04/2026",
		"20260401",
		"2026-04-01 10:00",
	} {
		refuse(t, date+",Corner Cafe,-3.25")
	}
}

func TestReadRefusesBadAmount(t *testing.T) {
	for _, amount := range []string{
		"",
		"-",
		".",
		"abc",
		"\"1,204.50\"",
		"+3.25",
		"--3.25",
		"- 3.25",
		"3.25-",
		"3.",
		".25",
		"-.25",
		"3.255",
		"3.250",
		"3.-5",
		"3.+5",
		"3.2.5",
		"1 204.50",
		"1e3",
		"$3.25",
	} {
		refuse(t, "2026-04-09,Corner Cafe,"+amount)
	}
}

func TestReadRefusesWrongNumberOfColumns(t *testing.T) {
	for _, row := range []string{
		"2026-04-10",
		"2026-04-10,Corner Cafe",
		"2026-04-10,-3.25",
		"2026-04-10,Corner Cafe,-3.25,",
		"2026-04-10,Corner Cafe,-3.25,extra",
	} {
		refuse(t, row)
	}
}

func TestReadReportsFailedReader(t *testing.T) {
	for _, before := range []string{
		"",
		header,
		header + "2026-04-01,Greenway Grocers,-12.00\n",
	} {
		r := io.MultiReader(strings.NewReader(before), iotest.ErrReader(errors.New("disk gone")))
		got, err := export.Read(r)
		if err == nil {
			t.Errorf("reader failing after %q: got %+v and no error, want an error", before, got)
		}
	}
}
