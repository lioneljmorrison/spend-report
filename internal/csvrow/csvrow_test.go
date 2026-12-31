package csvrow_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/lioneljmorrison/spend-report/internal/csvrow"
	"github.com/lioneljmorrison/spend-report/internal/export"
)

func row(line int, fields ...string) csvrow.Row {
	return csvrow.Row{Line: line, Fields: fields}
}

func badQuoting(line int) csvrow.Row {
	return csvrow.Row{Line: line, BadQuoting: true}
}

// check goes through every row of input and compares them all.
func check(t *testing.T, input string, want []csvrow.Row) {
	t.Helper()
	r := csvrow.NewReader([]byte(input))
	var got []csvrow.Row
	for {
		next, ok := r.Next()
		if !ok {
			break
		}
		got = append(got, next)
		if len(got) > len(input)+1 {
			t.Fatalf("Next does not come to an end; first rows %+v", got[:1])
		}
	}
	same := slices.EqualFunc(got, want, func(a, b csvrow.Row) bool {
		return a.Line == b.Line && a.BadQuoting == b.BadQuoting && slices.Equal(a.Fields, b.Fields)
	})
	if !same {
		t.Errorf("rows of %q:\n got %+v\nwant %+v", input, got, want)
	}
	if again, ok := r.Next(); ok {
		t.Errorf("after the last row, Next returned %+v", again)
	}
}

func TestNextValues(t *testing.T) {
	tests := []struct {
		name, input string
		want        []csvrow.Row
	}{
		{"no data", "", nil},
		{"one column", "a\n", []csvrow.Row{row(1, "a")}},
		{"rows of different lengths", "a,b,c\nd\n", []csvrow.Row{row(1, "a", "b", "c"), row(2, "d")}},
		{"empty columns", ",\n", []csvrow.Row{row(1, "", "")}},
		{"empty in quotes is not a blank line", "\"\"\n", []csvrow.Row{row(1, "")}},
		{"spaces around", "  a b , c  \n", []csvrow.Row{row(1, "a b", "c")}},
		{"spaces and comma in quotes", " \" a, b \" ,c\n", []csvrow.Row{row(1, " a, b ", "c")}},
		{"doubled quotes", "\"a \"\"b\"\"\",c\n", []csvrow.Row{row(1, `a "b"`, "c")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			check(t, tt.input, tt.want)
		})
	}
}

func TestNextLines(t *testing.T) {
	tests := []struct {
		name, input string
		want        []csvrow.Row
	}{
		{"none at the end", "a\nb", []csvrow.Row{row(1, "a"), row(2, "b")}},
		{"CRLF", "a,b\r\n\"c\"\r\n", []csvrow.Row{row(1, "a", "b"), row(2, "c")}},
		{"blank lines count", "\na\n\n   \n\r\nb\n\n", []csvrow.Row{row(2, "a"), row(6, "b")}},
		{"only blank lines", "\n  \n\r\n ", nil},
		{"line breaks in quotes count", "\"a\nb\nc\",d\ne\n", []csvrow.Row{row(1, "a\nb\nc", "d"), row(4, "e")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			check(t, tt.input, tt.want)
		})
	}
}

// Only the one '\r' directly before a '\n' belongs to the line ending.
func TestNextKeepsOtherCarriageReturns(t *testing.T) {
	tests := []struct {
		name, input string
		want        []csvrow.Row
	}{
		{"line of its own", "a\n\r\r\nb\n", []csvrow.Row{row(1, "a"), row(2, "\r"), row(3, "b")}},
		{"alone at the end of the file", "a\n\r", []csvrow.Row{row(1, "a"), row(2, "\r")}},
		{"after a value", "a\r\r\nb\n", []csvrow.Row{row(1, "a\r"), row(2, "b")}},
		{"after the last value", "a\nb\r", []csvrow.Row{row(1, "a"), row(2, "b\r")}},
		{"after a closing quote", "\"a\"\r\r\nb\n", []csvrow.Row{badQuoting(1), row(2, "b")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			check(t, tt.input, tt.want)
		})
	}
}

func TestNextGoesOnAfterBadQuoting(t *testing.T) {
	tests := []struct {
		name, input string
		want        []csvrow.Row
	}{
		{"never closed", "\"a,b\nc\n", []csvrow.Row{badQuoting(1), row(2, "c")}},
		{"never closed on the last line", "a\n\"b", []csvrow.Row{row(1, "a"), badQuoting(2)}},
		{"closed by a later row", "\"a,b\n\"c, d\",e\nf\n", []csvrow.Row{badQuoting(1), row(2, "c, d", "e"), row(3, "f")}},
		{"text after the closing quote", "\"a\" b\nc\n", []csvrow.Row{badQuoting(1), row(2, "c")}},
		{"quote in a plain value", "a \"b\"\nc\n", []csvrow.Row{badQuoting(1), row(2, "c")}},
		{"broken on a later line", "a,\"b\nc\" d\ne\n", []csvrow.Row{badQuoting(1), badQuoting(2), row(3, "e")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			check(t, tt.input, tt.want)
		})
	}
}

// The export reads its rows through this package and must not lose any of them.
func TestExportListsRowsWithCarriageReturns(t *testing.T) {
	const start = "Date,Description,Amount\n2026-01-02,City Buses,-2.00\n"
	tests := []struct {
		name, end, reason string
	}{
		{"line of its own", "\r\r\n", "expected 3 columns, found 1"},
		{"alone at the end of the file", "\r", "expected 3 columns, found 1"},
		{"after the last amount", "2026-01-03,City Buses,-2.00\r", `bad amount "-2.00\r"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, skipped, err := export.Read(strings.NewReader(start + tt.end))
			if err != nil {
				t.Fatalf("Read: %v", err)
			}
			if len(got) != 1 {
				t.Errorf("got transactions %+v, want only the first row", got)
			}
			want := []export.Skipped{{Line: 3, Reason: tt.reason}}
			if !slices.Equal(skipped, want) {
				t.Errorf("skipped:\n got %+v\nwant %+v", skipped, want)
			}
		})
	}
}

func TestExportRefusesBlankLineBeforeHeader(t *testing.T) {
	for _, blank := range []string{"\n", "  \n", "\r\n"} {
		input := blank + "Date,Description,Amount\n2026-01-02,City Buses,-2.00\n"
		got, skipped, err := export.Read(strings.NewReader(input))
		if err == nil {
			t.Errorf("%q before the header: no error; got %+v, skipped %+v", blank, got, skipped)
		}
	}
}
