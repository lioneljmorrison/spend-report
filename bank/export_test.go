package bank

import (
	"errors"
	"io"
	"maps"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

func TestReadExportDecodesTransactions(t *testing.T) {
	data := "Date,Description,Amount\n" +
		" 2028-02-29 , Archive  Books , -12.3 \n" +
		"2028-01-02, \"Studio, East\", 20\n" +
		"2028-01-03,\"Studio, West\" ,21\n" +
		" \"2028-01-04\" , \"Studio, South\" , \"-2.05\" \n" +
		"2028-01-05,\"Studio, \"\"North\"\" , Annex\",22\n" +
		"\n" +
		"2028-03-01,Transfer,90071992547409.93\n" +
		"2028-03-01,Adjustment,0.00\n" +
		"2028-01-02,Fee,-0.01\n" +
		"2028-01-02,Fee,-0.01\n"
	type transaction struct {
		date        string
		description string
		cents       string
	}
	expected := []transaction{
		{"2028-02-29", "Archive  Books", "-1230"},
		{"2028-01-02", "Studio, East", "2000"},
		{"2028-01-03", "Studio, West", "2100"},
		{"2028-01-04", "Studio, South", "-205"},
		{"2028-01-05", "Studio, \"North\" , Annex", "2200"},
		{"2028-03-01", "Transfer", "9007199254740993"},
		{"2028-03-01", "Adjustment", "0"},
		{"2028-01-02", "Fee", "-1"},
		{"2028-01-02", "Fee", "-1"},
	}
	want := make(map[transaction]int)
	for _, tx := range expected {
		want[tx]++
	}

	got, err := readExport(strings.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	counts := make(map[transaction]int)
	for i, tx := range got {
		if tx.AmountCents == nil {
			t.Fatalf("transaction %d has no amount", i)
		}
		actual := transaction{tx.Date.Format(time.DateOnly), tx.Description, tx.AmountCents.String()}
		counts[actual]++
	}
	if !maps.Equal(counts, want) {
		t.Errorf("transaction counts = %v, want %v", counts, want)
	}
}

func TestReadExportKeepsQuotedText(t *testing.T) {
	tests := []struct {
		name  string
		field string
		want  string
	}{
		{"quotes around a middle word", "\"Joe \"\"The\"\" Cafe\"", "Joe \"The\" Cafe"},
		{"quotes at the start", "\"\"\"North\"\" Studio\"", "\"North\" Studio"},
		{"quotes at the end with outer spaces", " \"Studio \"\"North\"\"\" ", "Studio \"North\""},
		{"spaces and commas beside quotes", "\"Studio ,  \"\"North\"\"  , Annex\"", "Studio ,  \"North\"  , Annex"},
		{"line break", "\"Studio,\nNorth\"", "Studio,\nNorth"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := "Date,Description,Amount\n2028-01-05," + tt.field + ",22\n2028-01-06,Fare,-2\n"
			got, err := readExport(strings.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 2 {
				t.Fatalf("got %d transactions, want 2", len(got))
			}
			descriptions := map[string]bool{got[0].Description: true, got[1].Description: true}
			if !descriptions[tt.want] || !descriptions["Fare"] {
				t.Errorf("descriptions = %q and %q, want %q and %q", got[0].Description, got[1].Description, tt.want, "Fare")
			}
		})
	}
}

func TestReadExportAcceptsLastRecordWithoutNewline(t *testing.T) {
	tests := []struct {
		name string
		row  string
	}{
		{"quoted value", "2028-01-06,Fee,\"-3.00\""},
		{"quoted value and a space", "2028-01-06,Fee,\"-3.00\" "},
		{"quoted value and several spaces", "2028-01-06,Fee, \"-3.00\"   "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := readExport(strings.NewReader("Date,Description,Amount\n" + tt.row))
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 {
				t.Fatalf("got %d transactions, want 1", len(got))
			}
			if got[0].AmountCents == nil {
				t.Fatal("transaction has no amount")
			}
			if cents := got[0].AmountCents.String(); got[0].Description != "Fee" || cents != "-300" {
				t.Errorf("got (%q, %s cents), want (%q, -300 cents)", got[0].Description, cents, "Fee")
			}
		})
	}
}

func TestReadExportAcceptsHeaderOnly(t *testing.T) {
	got, err := readExport(strings.NewReader("Date,Description,Amount\n"))
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v, want zero transactions and no error", got, err)
	}
}

func TestReadExportRejectsInvalidHeader(t *testing.T) {
	tests := []struct {
		name string
		data string
	}{
		{"empty file", ""},
		{"header missing before transaction", "2028-01-01,Fare,-2.00\n"},
		{"wrong column name", "Date,Memo,Amount\n"},
		{"columns out of order", "Date,Amount,Description\n"},
		{"extra column", "Date,Description,Amount,Notes\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := readExport(strings.NewReader(tt.data)); err == nil {
				t.Fatal("accepted an invalid export header")
			}
		})
	}
}

func TestReadExportRejectsInvalidRows(t *testing.T) {
	tests := []struct {
		name string
		row  string
	}{
		{"impossible date", "2028-04-31,Fare,-2.00"},
		{"unpadded date", "2028-04-1,Fare,-2.00"},
		{"too few columns", "2028-04-01,Fare"},
		{"too many columns", "2028-04-01,Fare,-2.00,extra"},
		{"unclosed quote", "2028-04-01,\"Fare,-2.00"},
		{"text after closing quote", "2028-04-01, \"Fare, East\" extra ,-2.00"},
		{"text after last closing quote", "2028-04-01,Fare,\"-2.00\" extra"},
		{"grouped digits", "2028-04-01,Fare,\"1,204.50\""},
		{"plus sign", "2028-04-01,Fare,+2.00"},
		{"missing whole digits", "2028-04-01,Fare,-.25"},
		{"missing fractional digits", "2028-04-01,Fare,2."},
		{"excess fractional digits", "2028-04-01,Fare,2.001"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := "Date,Description,Amount\n2028-03-01,Valid row,1.00\n" + tt.row + "\n"
			if _, err := readExport(strings.NewReader(data)); err == nil {
				t.Fatalf("accepted invalid row %q", tt.row)
			}
		})
	}
}

func TestReadExportReturnsReadError(t *testing.T) {
	tests := []struct {
		name string
		data string
	}{
		{"before the header", ""},
		{"after a complete row", "Date,Description,Amount\n2028-03-01,Valid row,1.00\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := io.MultiReader(strings.NewReader(tt.data), iotest.ErrReader(errors.New("read failed")))
			if _, err := readExport(r); err == nil {
				t.Fatal("returned no error for a failed read")
			}
		})
	}
}
