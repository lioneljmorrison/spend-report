package export_test

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/lioneljmorrison/spend-report/export"
)

func checkSkipped(t *testing.T, got, want []export.Skipped) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("skipped rows:\n got %+v\nwant %+v", got, want)
	}
}

func TestReadBadRowsSample(t *testing.T) {
	f, err := os.Open(filepath.Join("..", "samples", "bad-rows", "export.csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	got, skipped, err := export.Read(f)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	checkTransactions(t, got, []export.Transaction{
		transaction(2026, time.April, 1, "Greenway Grocers", -1200),
		transaction(2026, time.April, 11, "Corner Cafe", -325),
	})
	checkSkipped(t, skipped, []export.Skipped{
		{Line: 3, Reason: "bad date \"2026-04-31\""},
		{Line: 5, Reason: "bad amount \"1,204.50\""},
		{Line: 6, Reason: "expected 3 columns, found 2"},
	})
}

func TestReadSkipsInvalidRows(t *testing.T) {
	tests := []struct {
		name    string
		rows    string
		want    []export.Transaction
		skipped []export.Skipped
	}{
		{
			name: "all rows invalid",
			rows: "2026/05/02,Market,-3.20\n" +
				"2026-05-03,Market,-4.501\n" +
				"2026-05-04,Books,-8.30,extra\n" +
				"2026-05-05,Market,",
			skipped: []export.Skipped{
				{Line: 2, Reason: "bad date \"2026/05/02\""},
				{Line: 3, Reason: "bad amount \"-4.501\""},
				{Line: 4, Reason: "expected 3 columns, found 4"},
				{Line: 5, Reason: "bad amount \"\""},
			},
		},
		{
			name: "blank line and multiline records",
			rows: "2026-05-02,\"Harbor\nMarket\",-3.20\n\n" +
				"2026-05-03,\"Station\nKiosk\", -5.125 \n" +
				" 2026-02-30 ,Cafe,-5.20\n" +
				"2026-05-04,\"Loft\nBooks\"\n" +
				"2026-05-05,Books,2.05\n" +
				"2026-05-01,Transit,-4",
			want: []export.Transaction{
				transaction(2026, time.May, 2, "Harbor\nMarket", -320),
				transaction(2026, time.May, 5, "Books", 205),
				transaction(2026, time.May, 1, "Transit", -400),
			},
			skipped: []export.Skipped{
				{Line: 5, Reason: "bad amount \"-5.125\""},
				{Line: 7, Reason: "bad date \"2026-02-30\""},
				{Line: 8, Reason: "expected 3 columns, found 2"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := iotest.DataErrReader(strings.NewReader(header + tt.rows))
			got, skipped, err := export.Read(r)
			if err != nil {
				t.Fatalf("Read: %v", err)
			}
			checkTransactions(t, got, tt.want)
			checkSkipped(t, skipped, tt.skipped)
		})
	}
}

func TestReadSkipsOutOfRangeAmounts(t *testing.T) {
	tests := []struct {
		name     string
		outside  string
		endpoint string
		cents    int64
	}{
		{"above maximum", "92233720368547758.08", "92233720368547758.07", math.MaxInt64},
		{"below minimum", "-92233720368547758.09", "-92233720368547758.08", math.MinInt64},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := header + "2026-05-01,Market," + tt.outside + "\n" +
				"2026-05-02,Books," + tt.endpoint + "\n"
			got, skipped, err := export.Read(strings.NewReader(input))
			if err != nil {
				t.Fatalf("Read: %v", err)
			}
			checkTransactions(t, got, []export.Transaction{
				transaction(2026, time.May, 2, "Books", tt.cents),
			})
			checkSkipped(t, skipped, []export.Skipped{
				{Line: 2, Reason: fmt.Sprintf("bad amount %q", tt.outside)},
			})
		})
	}
}

func TestReadKeepsHeaderAndEmptyInputBehavior(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    []export.Transaction
		skipped []export.Skipped
		wantErr bool
	}{
		{name: "empty input"},
		{name: "header only", input: "When,What,Value\n"},
		{
			name:  "other header names with data",
			input: "When,What,Value\n2026-05-02,Books,-3.25\n2026-05-03,Market\n",
			want: []export.Transaction{
				transaction(2026, time.May, 2, "Books", -325),
			},
			skipped: []export.Skipped{
				{Line: 3, Reason: "expected 3 columns, found 2"},
			},
		},
		{name: "short header", input: "Date,Description\n2026-05-02,Books,-3.25\n", wantErr: true},
		{name: "wide header", input: "Date,Description,Amount,Extra\n2026-05-02,Books,-3.25\n", wantErr: true},
		{name: "broken header quoting", input: "Date,Descrip\"tion,Amount\n2026-05-02,Books,-3.25\n", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, skipped, err := export.Read(strings.NewReader(tt.input))
			if tt.wantErr {
				if err == nil {
					t.Fatal("Read succeeded with an invalid header")
				}
				return
			}
			if err != nil {
				t.Fatalf("Read: %v", err)
			}
			checkTransactions(t, got, tt.want)
			checkSkipped(t, skipped, tt.skipped)
		})
	}
}

func TestReadReportsBytesWithInputFailure(t *testing.T) {
	broken := errors.New("disk unplugged")
	tests := []struct {
		name    string
		before  string
		last    string
		failure error
	}{
		{"complete header", "", header, broken},
		{"complete row after a skipped row", header + "2026-02-30,Market,-3.00\n", "2026-05-03,Books,-4.50\n", broken},
		{"wrong number of fields", header, "2026-05-03,Books\n", broken},
		{"broken quoting", header, "2026-05-03,Boo\"ks,-2\n", broken},
		{"error wrapping EOF", header, "2026-05-03,Books,-2", fmt.Errorf("input interrupted: %w", io.EOF)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			last := iotest.DataErrReader(io.MultiReader(strings.NewReader(tt.last), iotest.ErrReader(tt.failure)))
			r := io.MultiReader(strings.NewReader(tt.before), last)
			_, _, err := export.Read(r)
			if !errors.Is(err, tt.failure) {
				t.Fatalf("Read error = %v, want %v", err, tt.failure)
			}
		})
	}
}
