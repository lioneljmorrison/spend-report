package export_test

import (
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/lioneljmorrison/spend-report/export"
)

func checkSkipped(t *testing.T, got, want []export.Skipped) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d skipped rows, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		if got[i].Line != w.Line || got[i].Reason != w.Reason {
			t.Errorf("skipped row %d: got %+v, want %+v", i, got[i], w)
		}
	}
}

// skipOne checks that one bad row between two good ones is the only row left
// out, and that it is remembered with its line and the reason.
func skipOne(t *testing.T, row, reason string) {
	t.Helper()
	in := header +
		"2026-04-01,Greenway Grocers,-12.00\n" +
		row + "\n" +
		"2026-04-30,Corner Cafe,-7.00\n"
	got, skipped, err := export.ReadWithSkipped(strings.NewReader(in))
	if err != nil {
		t.Fatalf("row %q: %v", row, err)
	}
	check(t, got, []export.Transaction{
		{day(2026, 4, 1), "Greenway Grocers", -1200},
		{day(2026, 4, 30), "Corner Cafe", -700},
	})
	checkSkipped(t, skipped, []export.Skipped{{3, reason}})
}

func TestReadWithSkippedSamples(t *testing.T) {
	tests := []struct {
		sample  string
		want    []export.Transaction
		skipped []export.Skipped
	}{
		{"bad-rows", []export.Transaction{
			{day(2026, 4, 1), "Greenway Grocers", -1200},
			{day(2026, 4, 11), "Corner Cafe", -325},
		}, []export.Skipped{
			{3, `bad date "2026-04-31"`},
			{5, `bad amount "1,204.50"`},
			{6, `expected 3 columns, found 2`},
		}},
		{"refunds", []export.Transaction{
			{day(2026, 2, 2), "Lamp & Co, Riverside", -6000},
			{day(2026, 2, 20), "Greenway Grocers", -4210},
			{day(2026, 1, 15), "Greenway Grocers", -1875},
			{day(2026, 3, 4), "Lamp & Co, Riverside", 6000},
			{day(2026, 3, 6), "Greenway Grocers", -999},
			{day(2026, 1, 30), "Lamp & Co, Riverside", -1875},
		}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.sample, func(t *testing.T) {
			f, err := os.Open(filepath.Join("..", "samples", tt.sample, "export.csv"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			got, skipped, err := export.ReadWithSkipped(f)
			if err != nil {
				t.Fatal(err)
			}
			check(t, got, tt.want)
			checkSkipped(t, skipped, tt.skipped)
		})
	}
}

// A description is never a reason to leave a row out, and what is inside quotes
// comes back unchanged, also when the rows around it are skipped.
func TestReadWithSkippedKeepsDescriptions(t *testing.T) {
	tests := []struct {
		name  string
		field string
		want  string
	}{
		{"empty", "", ""},
		{"only spaces", "   ", ""},
		{"quoted empty", "\"\"", ""},
		{"quoted spaces", "\"  \"", "  "},
		{"spaces around", "  Corner Cafe ", "Corner Cafe"},
		{"spaces around quotes", " \"Corner Cafe\"  ", "Corner Cafe"},
		{"nonbreaking spaces around quotes", "\u00a0\"Corner Cafe\"\u00a0", "Corner Cafe"},
		{"spaces inside quotes", "\"  Corner Cafe \"", "  Corner Cafe "},
		{"two lines", "\"Corner\nCafe\"", "Corner\nCafe"},
		{"two lines and spaces inside quotes", "\"  Corner\nCafe  \"", "  Corner\nCafe  "},
		{"blank line inside quotes", "\"Corner\n\nCafe\n\"", "Corner\n\nCafe\n"},
		{"comma and doubled quotes", "\"The \"\"Lamp\"\", Riverside\"", "The \"Lamp\", Riverside"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := header +
				"2026-04-31,Greenway Grocers,-12.00\n" +
				"2000-02-29," + tt.field + ",7.5\n" +
				"2026-04-30,Greenway Grocers,abc\n"
			got, skipped, err := export.ReadWithSkipped(strings.NewReader(in))
			if err != nil {
				t.Fatal(err)
			}
			check(t, got, []export.Transaction{{day(2000, 2, 29), tt.want, 750}})
			checkSkipped(t, skipped, []export.Skipped{
				{2, `bad date "2026-04-31"`},
				{4 + strings.Count(tt.field, "\n"), `bad amount "abc"`},
			})
		})
	}
}

func TestReadWithSkippedBadDate(t *testing.T) {
	tests := []struct {
		date   string
		reason string
	}{
		{"", `bad date ""`},
		{"2026-02-29", `bad date "2026-02-29"`},
		{"2026-13-01", `bad date "2026-13-01"`},
		{"2026-4-1", `bad date "2026-4-1"`},
		{"01/04/2026", `bad date "01/04/2026"`},
		{"2026-04-01 10:00", `bad date "2026-04-01 10:00"`},
		{"  2026-04-31 ", `bad date "2026-04-31"`},
		{"\"2026-04-31\"", `bad date "2026-04-31"`},
	}
	for _, tt := range tests {
		t.Run(tt.date, func(t *testing.T) {
			skipOne(t, tt.date+",Corner Cafe,-3.25", tt.reason)
		})
	}
}

func TestReadWithSkippedBadAmount(t *testing.T) {
	tests := []struct {
		amount string
		reason string
	}{
		{"", `bad amount ""`},
		{"-", `bad amount "-"`},
		{"abc", `bad amount "abc"`},
		{"+3.25", `bad amount "+3.25"`},
		{"3.", `bad amount "3."`},
		{"-.25", `bad amount "-.25"`},
		{"3.255", `bad amount "3.255"`},
		{"3.-5", `bad amount "3.-5"`},
		{"1 204.50", `bad amount "1 204.50"`},
		{"  $3.25 ", `bad amount "$3.25"`},
		{"\"-1,204.50\"", `bad amount "-1,204.50"`},
	}
	for _, tt := range tests {
		t.Run(tt.amount, func(t *testing.T) {
			skipOne(t, "2026-04-09,Corner Cafe,"+tt.amount, tt.reason)
		})
	}
}

func TestReadWithSkippedAmountOutOfRange(t *testing.T) {
	in := header +
		"2026-04-01,Largest,92233720368547758.07\n" +
		"2026-04-02,Too large,92233720368547758.08\n" +
		"2026-04-03,Smallest,-92233720368547758.08\n" +
		"2026-04-04,Too small,-92233720368547758.09\n" +
		"2026-04-05,Far too large,100000000000000000000\n"
	got, skipped, err := export.ReadWithSkipped(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	check(t, got, []export.Transaction{
		{day(2026, 4, 1), "Largest", math.MaxInt64},
		{day(2026, 4, 3), "Smallest", math.MinInt64},
	})
	checkSkipped(t, skipped, []export.Skipped{
		{3, `bad amount "92233720368547758.08"`},
		{5, `bad amount "-92233720368547758.09"`},
		{6, `bad amount "100000000000000000000"`},
	})
}

func TestReadWithSkippedWrongNumberOfColumns(t *testing.T) {
	tests := []struct {
		row    string
		reason string
	}{
		{"2026-04-10", "expected 3 columns, found 1"},
		{"2026-04-10,-3.25", "expected 3 columns, found 2"},
		{"2026-04-10,\"Lamp & Co, Riverside\"", "expected 3 columns, found 2"},
		{"2026-04-10,Corner Cafe,-3.25,", "expected 3 columns, found 4"},
		{"2026-04-10,Corner Cafe,1,204.50", "expected 3 columns, found 4"},
		{"2026-04-10,Corner Cafe,-3.25,extra,more", "expected 3 columns, found 5"},
	}
	for _, tt := range tests {
		t.Run(tt.row, func(t *testing.T) {
			skipOne(t, tt.row, tt.reason)
		})
	}
}

func TestReadWithSkippedRowWithSeveralFaultsOnce(t *testing.T) {
	tests := []struct {
		row    string
		reason string
	}{
		{"2026-04-31,Corner Cafe,abc", `bad date "2026-04-31"`},
		{"2026-04-31,Corner Cafe", "expected 3 columns, found 2"},
		{"2026-04-10,Corner Cafe,abc,extra", "expected 3 columns, found 4"},
	}
	for _, tt := range tests {
		t.Run(tt.row, func(t *testing.T) {
			skipOne(t, tt.row, tt.reason)
		})
	}
}

func TestReadWithSkippedLineNumbers(t *testing.T) {
	const bad = "2026-04-31,Corner Cafe,-3.25"
	tests := []struct {
		name  string
		in    string
		want  []export.Transaction
		lines []int
	}{
		{"right after the header", header + bad + "\n", nil, []int{2}},
		{"no final newline", header + bad, nil, []int{2}},
		{"two in a row", header + bad + "\n" + bad + "\n", nil, []int{2, 3}},
		{"after blank lines", header + "\n\n" + bad + "\n", nil, []int{4}},
		{"after a line of spaces", header + "  \t \n" + bad + "\n", nil, []int{3}},
		{"blank line before the header", "\n" + header + bad + "\n", nil, []int{3}},
		{"after a value on two lines", header + "2026-04-01,\"Corner\nCafe\",-3.25\n" + bad + "\n",
			[]export.Transaction{{day(2026, 4, 1), "Corner\nCafe", -325}}, []int{4}},
		{"bad row on two lines", header + "2026-04-31,\"Corner\nCafe\",-3.25\n" + bad + "\n", nil, []int{2, 4}},
		{"CRLF line ends", "Date,Description,Amount\r\n2026-04-01,Corner Cafe,-3.25\r\n\r\n" + bad + "\r\n",
			[]export.Transaction{{day(2026, 4, 1), "Corner Cafe", -325}}, []int{4}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, skipped, err := export.ReadWithSkipped(strings.NewReader(tt.in))
			if err != nil {
				t.Fatal(err)
			}
			check(t, got, tt.want)
			var want []export.Skipped
			for _, line := range tt.lines {
				want = append(want, export.Skipped{Line: line, Reason: `bad date "2026-04-31"`})
			}
			checkSkipped(t, skipped, want)
		})
	}
}

func TestReadWithSkippedNoReadableRow(t *testing.T) {
	in := header +
		"2026-04-31,Corner Cafe,-3.25\n" +
		"2026-04-09,Corner Cafe,abc\n" +
		"2026-04-10\n"
	got, skipped, err := export.ReadWithSkipped(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	check(t, got, nil)
	checkSkipped(t, skipped, []export.Skipped{
		{2, `bad date "2026-04-31"`},
		{3, `bad amount "abc"`},
		{4, `expected 3 columns, found 1`},
	})
}

func TestReadWithSkippedRefusesBadHeader(t *testing.T) {
	const row = "2026-04-01,Corner Cafe,-3.25\n"
	for _, in := range []string{
		"",
		"\n",
		row,
		"Date,Description\n" + row,
		"Date,Amount,Description\n" + row,
		"Date,Description,Amount,Extra\n" + row,
	} {
		got, skipped, err := export.ReadWithSkipped(strings.NewReader(in))
		if err == nil {
			t.Errorf("input %q: got %+v, skipped %+v and no error, want an error", in, got, skipped)
		}
	}
}

func TestReadWithSkippedRefusesBrokenQuoting(t *testing.T) {
	for _, row := range []string{
		"2026-04-02,\"Corner Cafe,-3.25",
		"2026-04-02,Corner \"Cafe\",-3.25",
		"2026-04-02,\"Corner\" Cafe,-3.25",
	} {
		in := header +
			"2026-04-31,Greenway Grocers,-12.00\n" +
			row + "\n" +
			"2026-04-30,Greenway Grocers,-7.00\n"
		got, skipped, err := export.ReadWithSkipped(strings.NewReader(in))
		if err == nil {
			t.Errorf("row %q: got %+v, skipped %+v and no error, want an error", row, got, skipped)
		}
	}
}

func TestReadWithSkippedReportsFailedReader(t *testing.T) {
	for _, before := range []string{
		"",
		header,
		header + "2026-04-01,Greenway Grocers,-12.00\n",
		header + "2026-04-31,Greenway Grocers,-12.00\n",
		header + "2026-04-01,Greenway",
	} {
		r := io.MultiReader(strings.NewReader(before), iotest.ErrReader(errors.New("disk gone")))
		got, skipped, err := export.ReadWithSkipped(r)
		if err == nil {
			t.Errorf("reader failing after %q: got %+v, skipped %+v and no error, want an error", before, got, skipped)
		}
	}
}
