package export_test

import (
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/lioneljmorrison/spend-report/internal/export"
)

// checkRefused reads an export with line between two good rows.
func checkRefused(t *testing.T, line string) {
	t.Helper()
	in := "Date,Description,Amount\n" +
		"2026-01-03,Greenway Grocers,-54.20\n" +
		line + "\n" +
		"2026-01-12,City Buses,-20\n"
	got, err := export.Read(strings.NewReader(in))
	if err == nil {
		t.Errorf("Read accepted the row %q: %+v", line, got)
	}
}

func TestReadRefusesBadAmount(t *testing.T) {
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
			checkRefused(t, "2026-01-05,Corner Cafe,"+tt.amount)
		})
	}
}

func TestReadRefusesBadDate(t *testing.T) {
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
			checkRefused(t, tt.date+",Corner Cafe,-4.50")
		})
	}
}

func TestReadRefusesWrongColumns(t *testing.T) {
	tests := []struct {
		name string
		line string
	}{
		{"one", "2026-01-05"},
		{"two", "2026-01-05,Corner Cafe"},
		{"four", "2026-01-05,Corner Cafe,-4.50,GBP"},
		{"comma not quoted", "2026-01-05,Lamp & Co, Riverside,-4.50"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkRefused(t, tt.line)
		})
	}
}

func TestReadReportsFailingReader(t *testing.T) {
	tests := []struct {
		name   string
		before string
	}{
		{"at the start", ""},
		{"after the header", "Date,Description,Amount\n"},
		{"after a row", "Date,Description,Amount\n2026-01-03,Greenway Grocers,-54.20\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := io.MultiReader(strings.NewReader(tt.before), iotest.ErrReader(errors.New("disk gone")))
			got, err := export.Read(r)
			if err == nil {
				t.Errorf("Read hid the failure and returned %+v", got)
			}
		})
	}
}
