package export

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestReadSpacedQuotedFields(t *testing.T) {
	cases := []struct {
		name        string
		row         string
		description string
		amount      int64
	}{
		{"both sides", "2026-02-02, \"Lamp & Co, Riverside\" ,-60.00\n", "Lamp & Co, Riverside", -6000},
		{"leading only", "2026-02-02, \"Cedar Books\",-8\n", "Cedar Books", -800},
		{"trailing only", "2026-02-02,\"Paper Shop\" ,-4.5\n", "Paper Shop", -450},
		{"escaped quotes and tabs", "2026-02-02,\t\"Moss  \"\"Studio\"\" , Annex\"\t,-7\n", `Moss  "Studio" , Annex`, -700},
		{"all columns at EOF", " \" 2026-02-02 \" , \"Tile \"\"Depot\"\"\" , \" -2.05 \" ", `Tile "Depot"`, -205},
		{"empty description and CRLF", "2026-02-02, \"\" , \"0\" \r\n", "", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, skipped, err := Read(strings.NewReader("Date,Description,Amount\n" + c.row))
			if err != nil {
				t.Fatal(err)
			}
			if len(skipped) != 0 {
				t.Errorf("got skipped rows %+v, want none", skipped)
			}
			checkTransactions(t, got, []Transaction{
				{Date: day(2026, time.February, 2), Description: c.description, Amount: c.amount},
			})
		})
	}
}

func TestReadSpacedQuotedHeader(t *testing.T) {
	cases := []struct {
		name   string
		header string
	}{
		{"all columns", " \"Date\" , \"Description\" , \"Amount\" \n"},
		{"first column leading space", " \"Date\",Description,Amount\n"},
		{"last column trailing space", "Date,Description,\"Amount\" \n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, skipped, err := Read(strings.NewReader(c.header + "2026-02-02,Market,-4\n"))
			if err != nil {
				t.Fatal(err)
			}
			if len(skipped) != 0 {
				t.Errorf("got skipped rows %+v, want none", skipped)
			}
			checkTransactions(t, got, []Transaction{
				{Date: day(2026, time.February, 2), Description: "Market", Amount: -400},
			})
		})
	}
}

func TestReadRejectsInvalidSpacedQuotedHeaders(t *testing.T) {
	cases := []struct {
		name   string
		header string
		want   string
	}{
		{"short header", " \"Date\" , \"Amount\" \n", "expected 3 columns in header, found 2"},
		{"long header", " \"Date\" , \"Description\" , \"Amount\" , \"Extra\" \n", "expected 3 columns in header, found 4"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, _, err := Read(strings.NewReader(c.header + "2026-02-02,Market,-4\n"))
			if err == nil || err.Error() != c.want {
				t.Errorf("Read returned %v, want %q", err, c.want)
			}
		})
	}

	t.Run("text after a closing quote", func(t *testing.T) {
		input := "Date,Description, \"Amount\" extra\n2026-02-02,Market,-4\n"
		if _, _, err := Read(strings.NewReader(input)); !errors.Is(err, csv.ErrQuote) {
			t.Errorf("Read returned %v, want %v", err, csv.ErrQuote)
		}
	})
}

func TestReadSpacedQuotedMultilineFields(t *testing.T) {
	input := "Date,Description,Amount\n" +
		"2026-02-02, \"Lamp, Riverside\n\n  South entrance\" ,-60.00\n" +
		"\n" +
		"2026-02-03, \"Floor \"\"B\"\"\r\n  West wing\" , \"-2\" \r\n" +
		"2026-02-04, \"North\n  landing\" , \"1.234\" \n" +
		" \"2026-02-30\" ,Desk,-4\n"
	got, skipped, err := Read(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	want := []SkippedRow{
		{Line: 8, Reason: `bad amount "1.234"`},
		{Line: 10, Reason: `bad date "2026-02-30"`},
	}
	if !slices.Equal(skipped, want) {
		t.Errorf("got skipped rows %+v, want %+v", skipped, want)
	}
	checkTransactions(t, got, []Transaction{
		{Date: day(2026, time.February, 2), Description: "Lamp, Riverside\n\n  South entrance", Amount: -6000},
		{Date: day(2026, time.February, 3), Description: "Floor \"B\"\n  West wing", Amount: -200},
	})
}

func TestReadSkipsInvalidSpacedQuotedRows(t *testing.T) {
	input := "Date,Description,Amount\n" +
		"2026-02-02, \"Cedar\" extra,-2\n" +
		"2026-02-03, \"Maple\" \"Annex\",-2\n" +
		"2026-02-04, \"Birch\" \n" +
		"2026-02-05, \"Oak\" , \"-4\" ,extra\n" +
		"2026-02-06, \"Pine\" ,-2\n" +
		"2026-02-07, \"Elm\nAnnex,-2"
	got, skipped, err := Read(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	want := []SkippedRow{
		{Line: 2, Reason: `bad CSV: extraneous or missing " in quoted-field`},
		{Line: 3, Reason: `bad CSV: extraneous or missing " in quoted-field`},
		{Line: 4, Reason: "expected 3 columns, found 2"},
		{Line: 5, Reason: "expected 3 columns, found 4"},
		{Line: 7, Reason: `bad CSV: extraneous or missing " in quoted-field`},
	}
	if !slices.Equal(skipped, want) {
		t.Errorf("got skipped rows %+v, want %+v", skipped, want)
	}
	checkTransactions(t, got, []Transaction{
		{Date: day(2026, time.February, 6), Description: "Pine", Amount: -200},
	})
}

func TestReadPropagatesWrappedCSVReaderErrors(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"after a complete record", "2026-02-02, \"Cedar\" ,-2\n"},
		{"inside a quoted record", "2026-02-02, \"Cedar\n  Annex"},
	}
	parseErr := &csv.ParseError{
		StartLine: 42, Line: 42, Column: 1, Err: csv.ErrBareQuote,
	}
	sourceErrors := []struct {
		name string
		err  error
	}{
		{"wrapped", fmt.Errorf("export source: %w", parseErr)},
		{"unwrapped", parseErr},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			input := " \"Date\" , \"Description\" , \"Amount\" \n" + c.body
			for _, source := range sourceErrors {
				t.Run(source.name, func(t *testing.T) {
					r := io.MultiReader(strings.NewReader(input), &quotedCSVErrorOnce{err: source.err})
					if _, _, err := Read(r); !errors.Is(err, source.err) {
						t.Errorf("Read returned %v, want source error %v", err, source.err)
					}
				})
			}
		})
	}
}

type quotedCSVErrorOnce struct {
	err error
}

func (r *quotedCSVErrorOnce) Read([]byte) (int, error) {
	if r.err == nil {
		return 0, io.EOF
	}
	err := r.err
	r.err = nil
	return 0, err
}
