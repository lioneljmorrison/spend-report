package export_test

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/lioneljmorrison/spend-report/internal/export"
)

// checkSkippedRow checks a bad row between two good rows.
func checkSkippedRow(t *testing.T, line, reason string) {
	t.Helper()
	in := header +
		"2026-01-03,Greenway Grocers,-54.20\n" +
		line + "\n" +
		"2026-01-12,City Buses,-20\n"
	got, skipped, err := export.Read(strings.NewReader(in))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	checkRows(t, got, []row{
		{"2026-01-03", "Greenway Grocers", -5420},
		{"2026-01-12", "City Buses", -2000},
	})
	checkSkipped(t, skipped, []export.Skipped{{Line: 3, Reason: reason}})
}

func TestReadSkipsBadAmount(t *testing.T) {
	tests := []struct {
		name   string
		amount string
	}{
		{"empty", ""},
		{"only a minus", "-"},
		{"word", "none"},
		{"thousands comma", `"1,204.50"`},
		{"plus sign", "+5.00"},
		{"two minus signs", "--5.00"},
		{"space after the minus", "- 5.00"},
		{"minus at the end", "5.00-"},
		{"no digits before the point", ".50"},
		{"minus and no digits before the point", "-.50"},
		{"no digits after the point", "5."},
		{"three digits after the point", "5.125"},
		{"three digits ending in zero", "5.120"},
		{"two points", "1.2.3"},
		{"plus after the point", "5.+3"},
		{"minus after the point", "5.-3"},
		{"exponent", "1e3"},
		{"hexadecimal", "0x10"},
		{"underscore", "1_000"},
		{"currency", "$5.00"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkSkippedRow(t, "2026-01-05,Corner Cafe,"+tt.amount, fmt.Sprintf("bad amount %q", strings.Trim(tt.amount, "\"")))
		})
	}
}

func TestReadSkipsBadDate(t *testing.T) {
	tests := []struct {
		name string
		date string
	}{
		{"empty", ""},
		{"no such day", "2026-04-31"},
		{"not a leap year", "2026-02-29"},
		{"no such month", "2026-13-01"},
		{"day zero", "2026-01-00"},
		{"one-digit month", "2026-1-05"},
		{"one-digit day", "2026-01-5"},
		{"two-digit year", "26-01-05"},
		{"slashes", "2026/01/05"},
		{"day first", "05-01-2026"},
		{"with a time", "2026-01-05T10:00:00Z"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkSkippedRow(t, tt.date+",Corner Cafe,-4.50", fmt.Sprintf("bad date %q", tt.date))
		})
	}
}

func TestReadSkipsWrongColumns(t *testing.T) {
	tests := []struct {
		name string
		line string
		cols int
	}{
		{"one", "2026-01-05", 1},
		{"two", "2026-01-05,Corner Cafe", 2},
		{"four", "2026-01-05,Corner Cafe,-4.50,GBP", 4},
		{"comma not quoted", "2026-01-05,Lamp & Co, Riverside,-4.50", 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkSkippedRow(t, tt.line, fmt.Sprintf("expected 3 columns, found %d", tt.cols))
		})
	}
}

func TestReadReportsFailingReader(t *testing.T) {
	tests := []struct {
		name   string
		before string
	}{
		{"at the start", ""},
		{"after the header", header},
		{"after a row", header + "2026-01-03,Greenway Grocers,-54.20\n"},
		{"after a skipped row", header + "2026-01-03,Greenway Grocers,none\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := io.MultiReader(strings.NewReader(tt.before), iotest.ErrReader(errors.New("disk gone")))
			got, skipped, err := export.Read(r)
			if err == nil {
				t.Errorf("Read hid the failure and returned %+v and %+v", got, skipped)
			}
		})
	}
}

func TestReadAllRowsSkipped(t *testing.T) {
	in := header +
		"2026-02-30,Market,-5\n" +
		"2026-04-01,Market,none\n" +
		"2026-04-01,Market"
	got, skipped, err := export.Read(strings.NewReader(in))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	checkRows(t, got, nil)
	checkSkipped(t, skipped, []export.Skipped{
		{Line: 2, Reason: "bad date \"2026-02-30\""},
		{Line: 3, Reason: "bad amount \"none\""},
		{Line: 4, Reason: "expected 3 columns, found 2"},
	})
}

func TestReadSkipsEachRowWithTwoFaultsOnce(t *testing.T) {
	in := header +
		"2026-04-31,Market,+5\n" +
		"2026-04-31,Market,+5\n" +
		"2026-04-01,Market,-5\n"
	got, skipped, err := export.Read(strings.NewReader(in))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	checkRows(t, got, []row{{"2026-04-01", "Market", -500}})
	if len(skipped) != 2 {
		t.Fatalf("got %d skipped rows, want 2: %+v", len(skipped), skipped)
	}
	for i, s := range skipped {
		if s.Line != i+2 || (s.Reason != "bad date \"2026-04-31\"" && s.Reason != "bad amount \"+5\"") {
			t.Errorf("skipped row %d: got %+v, want line %d with a bad date or bad amount reason", i, s, i+2)
		}
	}
}

func TestReadSkipsSingleLineQuoteErrors(t *testing.T) {
	for _, tt := range []struct {
		name string
		line string
	}{
		{"bare quote", "2026-04-01,Mar\"ket,-5\n"},
		{"text after closing quote", "2026-04-01,\"Market\"x,-5\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			in := header + "\n" + tt.line + "2026-04-02,Book Stall,-3\n"
			got, skipped, err := export.Read(strings.NewReader(in))
			if err != nil {
				t.Fatalf("Read: %v", err)
			}
			checkRows(t, got, []row{{"2026-04-02", "Book Stall", -300}})
			if len(skipped) != 1 || skipped[0].Line != 3 || skipped[0].Reason == "" {
				t.Errorf("skipped = %+v, want line 3 with a reason", skipped)
			}
		})
	}
}

func TestReadRefusesMultilineQuoteErrors(t *testing.T) {
	for _, tt := range []struct {
		name string
		tail string
	}{
		{"missing closing quote", "2026-04-01,\"Market\n2026-04-02,Book Stall,-3\n"},
		{"bad closing quote on a later line", "2026-04-01,\"Market\nStall\"x,-5\n2026-04-02,Book Stall,-3\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			in := header + "2026-03-31,Book Stall,-2\n" + tt.tail
			if _, _, err := export.Read(strings.NewReader(in)); err == nil {
				t.Error("Read accepted a quote error spanning multiple lines")
			}
		})
	}
}

func TestReadRefusesUnreadableHeader(t *testing.T) {
	for _, tt := range []struct {
		name string
		in   string
	}{
		{"empty export", ""},
		{"only blank lines", "\n\n"},
		{"too few columns", "Date,Description\n2026-04-01,Market,-5\n"},
		{"too many columns", "Date,Description,Amount,Note\n2026-04-01,Market,-5\n"},
		{"broken quoting", "Date,Descrip\"tion,Amount\n2026-04-01,Market,-5\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if _, _, err := export.Read(strings.NewReader(tt.in)); err == nil {
				t.Error("Read accepted an unreadable header")
			}
		})
	}
}

// finalErrorReader returns its error together with the last bytes, then EOF.
type finalErrorReader struct {
	data *strings.Reader
	err  error
}

func (r *finalErrorReader) Read(p []byte) (int, error) {
	n, err := r.data.Read(p)
	if n > 0 && r.data.Len() == 0 {
		return n, r.err
	}
	return n, err
}

func TestReadReportsReaderErrorWithData(t *testing.T) {
	for _, tt := range []struct {
		name string
		tail string
		err  error
	}{
		{"complete final row with wrapped EOF", "2026-04-02,Market,-5", fmt.Errorf("read interrupted: %w", io.EOF)},
		{"bare quote with a read error", "2026-04-02,Mar\"ket,-5", errors.New("disk gone")},
		{"bad closing quote with a read error", "2026-04-02,\"Market\"x,-5", errors.New("disk gone")},
		{"buffer full with final row", "2026-04-02,Market,-5", bufio.ErrBufferFull},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := io.MultiReader(
				strings.NewReader(header+"2026-04-01,Book Stall,-3\n"),
				&finalErrorReader{data: strings.NewReader(tt.tail), err: tt.err},
			)
			if _, _, err := export.Read(r); err == nil {
				t.Error("Read hid the reader error")
			}
		})
	}
}

func TestReadAcceptsDataWithEOF(t *testing.T) {
	for _, tt := range []struct {
		name   string
		before string
		want   []export.Skipped
	}{
		{"clean export", "", nil},
		{"after a skipped row", "2026-04-01,Market,none\n", []export.Skipped{{Line: 2, Reason: "bad amount \"none\""}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			in := header + tt.before + "2026-04-02,Book Stall,-3"
			r := &finalErrorReader{data: strings.NewReader(in), err: io.EOF}
			got, skipped, err := export.Read(r)
			if err != nil {
				t.Fatalf("Read: %v", err)
			}
			checkRows(t, got, []row{{"2026-04-02", "Book Stall", -300}})
			checkSkipped(t, skipped, tt.want)
		})
	}
}
