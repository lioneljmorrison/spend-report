package bankexport_test

import (
	"strings"
	"testing"
	"testing/iotest"

	"github.com/lioneljmorrison/spend-report/internal/bankexport"
)

// byteOrderMark is what some spreadsheet tools put at the start of a CSV file.
const byteOrderMark = "\ufeff"

func TestReadIgnoresLeadingByteOrderMark(t *testing.T) {
	const rows = "2026-04-01,Map Shop,-3.25\n2026-04-02,Map Credit,1.50\n"
	both := []transaction{
		{"2026-04-01", "Map Shop", "-325"},
		{"2026-04-02", "Map Credit", "150"},
	}
	tests := []struct {
		name  string
		input string
		want  []transaction
	}{
		{"plain header", "Date,Description,Amount\n" + rows, both},
		{"quoted header", "\"Date\",\"Description\",\"Amount\"\n" + rows, both},
		{"spaces around the column names", " Date , Description , Amount \n" + rows, both},
		{"header only", "Date,Description,Amount\n", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, skipped, err := bankexport.Read(strings.NewReader(byteOrderMark + tt.input))
			if err != nil {
				t.Fatal(err)
			}
			assertTransactions(t, got, tt.want)
			assertSkipped(t, skipped, nil)
		})
	}
}

// TestReadIgnoresByteOrderMarkInSmallReads reads from a source that gives one
// byte at a time, so the mark never arrives whole.
func TestReadIgnoresByteOrderMarkInSmallReads(t *testing.T) {
	const input = "Date,Description,Amount\n2026-04-01,Map Shop,-3.25\n"
	tests := []struct {
		name  string
		input string
	}{
		{"with a mark", byteOrderMark + input},
		{"without a mark", input},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, skipped, err := bankexport.Read(iotest.OneByteReader(strings.NewReader(tt.input)))
			if err != nil {
				t.Fatal(err)
			}
			assertTransactions(t, got, []transaction{{"2026-04-01", "Map Shop", "-325"}})
			assertSkipped(t, skipped, nil)
		})
	}
}

func TestReadKeepsLaterByteOrderMarksAndLineNumbers(t *testing.T) {
	const input = byteOrderMark + "Date,Description,Amount\n" +
		"2026-04-01,Map Shop,-3.25\n" +
		"2026-04-31,Map Shop,-7.00\n" +
		"\n" +
		byteOrderMark + "2026-04-03,Map Shop,-1.00\n" +
		"2026-04-04," + byteOrderMark + "Map Credit,1.50\n" +
		"2026-04-05,Map Shop\n"

	got, skipped, err := bankexport.Read(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	assertTransactions(t, got, []transaction{
		{"2026-04-01", "Map Shop", "-325"},
		{"2026-04-04", byteOrderMark + "Map Credit", "150"},
	})
	assertSkipped(t, skipped, []skip{
		{3, `bad date "2026-04-31"`},
		{5, `bad date "` + byteOrderMark + `2026-04-03"`},
		{7, "expected 3 columns, found 2"},
	})
}

func TestReadRejectsInvalidHeaderWithByteOrderMark(t *testing.T) {
	// The mark is no reason to refuse an export with the right header.
	if _, _, err := bankexport.Read(strings.NewReader(byteOrderMark + "Date,Description,Amount\n")); err != nil {
		t.Fatalf("Read refused the right header after a byte-order mark: %v", err)
	}

	tests := []struct {
		name  string
		input string
	}{
		{"mark alone", byteOrderMark},
		{"data without header", byteOrderMark + "2026-04-01,Map Shop,-3.25\n"},
		{"different first column", byteOrderMark + "Day,Description,Amount\n2026-04-01,Map Shop,-3.25\n"},
		{"reordered columns", byteOrderMark + "Date,Amount,Description\n2026-04-01,-3.25,Map Shop\n"},
		{"missing column", byteOrderMark + "Date,Description\n2026-04-01,Map Shop\n"},
		{"mark at a later column", "Date," + byteOrderMark + "Description,Amount\n2026-04-01,Map Shop,-3.25\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, _, err := bankexport.Read(strings.NewReader(tt.input)); err == nil {
				t.Error("Read accepted an invalid export header")
			}
		})
	}
}
