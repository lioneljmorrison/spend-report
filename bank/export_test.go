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

	got, skipped, err := readExport(strings.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(skipped) != 0 {
		t.Errorf("skipped %v, want no skipped rows", skipped)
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
			checkTransactions(t, data, []string{"2028-01-05|" + tt.want + "|2200", "2028-01-06|Fare|-200"})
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
			checkTransactions(t, "Date,Description,Amount\n"+tt.row, []string{"2028-01-06|Fee|-300"})
		})
	}
}

func TestReadExportAcceptsHeaderOnly(t *testing.T) {
	checkTransactions(t, "Date,Description,Amount\n", nil)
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
		{"missing column", "Date,Description\n2028-01-01,Fare,-2.00\n"},
		{"extra column", "Date,Description,Amount,Notes\n"},
		{"unclosed quote", "Date,Description,\"Amount\n2028-01-01,Fare,-2.00\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, _, err := readExport(strings.NewReader(tt.data)); err == nil {
				t.Fatal("accepted an invalid export header")
			}
		})
	}
}

func TestReadExportSkipsInvalidRows(t *testing.T) {
	tests := []struct {
		name   string
		row    string
		reason string
	}{
		{"impossible date", `2028-04-31,Fare,-2.00`, `bad date "2028-04-31"`},
		{"unpadded date", `2028-04-1,Fare,-2.00`, `bad date "2028-04-1"`},
		{"empty date", `,Fare,-2.00`, `bad date ""`},
		{"date with spaces around it", `  2028-04-31 ,Fare,-2.00`, `bad date "2028-04-31"`},
		{"quoted date with spaces around it", ` "2028-04-31" ,Fare,-2.00`, `bad date "2028-04-31"`},
		{"date with backslashes", `2028\04\01,Fare,-2.00`, `bad date "2028\04\01"`},
		{"grouped digits", `2028-04-01,Fare,"1,204.50"`, `bad amount "1,204.50"`},
		{"plus sign", `2028-04-01,Fare,+2.00`, `bad amount "+2.00"`},
		{"missing whole digits", `2028-04-01,Fare,-.25`, `bad amount "-.25"`},
		{"missing fractional digits", `2028-04-01,Fare,2.`, `bad amount "2."`},
		{"excess fractional digits", `2028-04-01,Fare, 2.001 `, `bad amount "2.001"`},
		{"empty amount", `2028-04-01,Fare,`, `bad amount ""`},
		{"amount with a tab", "2028-04-01,Fare,-2\t00", "bad amount \"-2\t00\""},
		{"one column", `2028-04-01`, `expected 3 columns, found 1`},
		{"line of only spaces", `   `, `expected 3 columns, found 1`},
		{"two columns", `2028-04-01,Fare`, `expected 3 columns, found 2`},
		{"two columns with a quoted comma", `2028-04-01,"Fare, East"`, `expected 3 columns, found 2`},
		{"four columns", `2028-04-01,Fare,-2.00,extra`, `expected 3 columns, found 4`},
		{"grouped digits without quotes", `2028-04-01,Fare,1,204.50`, `expected 3 columns, found 4`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := "Date,Description,Amount\n2028-03-01,Before,1.00\n" + tt.row + "\n \"2028-03-02\" , \"After, East\" ,-2\n"
			want := []string{"2028-03-01|Before|100", "2028-03-02|After, East|-200"}
			skipped := []SkippedRow{{Line: 3, Reason: tt.reason}}
			checkExport(t, data, want, skipped)
			checkExport(t, strings.ReplaceAll(data, "\n", "\r\n"), want, skipped)
		})
	}
}

func TestReadExportSkipsOnlyTheRowWithBrokenQuotes(t *testing.T) {
	tests := []struct {
		name string
		row  string
	}{
		{"unclosed first value", `"2028-04-01,Fare,-2.00`},
		{"unclosed middle value", `2028-04-01,"Fare,-2.00`},
		{"unclosed last value", `2028-04-01,Fare,"-2.00`},
		{"unclosed value with doubled quotes", `2028-04-01,"Fare ""East"",-2.00`},
		{"text after a quoted first value", ` "2028-04-01" extra,Fare,-2.00`},
		{"text after a quoted middle value", `2028-04-01, "Fare, East" extra ,-2.00`},
		{"text after a quoted last value", `2028-04-01,Fare,"-2.00" extra`},
		{"second quoted text after a closing quote", `2028-04-01,"Fare" "East,-2.00`},
		{"one quote inside a value", `2028-04-01,Fa"re,-2.00`},
		{"quoted word inside a value", `2028-04-01,Joe "The" Cafe,-2.00`},
		{"carriage return before a quote inside a value", "2028-04-01,Fa\r\"re,-2.00"},
		{"carriage return after a closing quote", "2028-04-01,\"Fare\"\r\",-2.00"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := "Date,Description,Amount\n2028-03-01,Before,1.00\n" + tt.row + "\n \"2028-03-02\" , \"After, East\" ,-2\n2028-03-03,Last,-3\n"
			want := []string{"2028-03-01|Before|100", "2028-03-02|After, East|-200", "2028-03-03|Last|-300"}
			skipped := []SkippedRow{{Line: 3, Reason: brokenQuotes}}
			checkExport(t, data, want, skipped)
			checkExport(t, strings.ReplaceAll(data, "\n", "\r\n"), want, skipped)
		})
	}
}

func TestReadExportReadsOnAfterUnclosedQuote(t *testing.T) {
	tests := []struct {
		name    string
		rows    string
		want    []string
		skipped []SkippedRow
	}{
		{
			"no other quote in the file",
			"2028-03-01,Before,1.00\n2028-04-01,\"Fare,-2.00\n2028-03-02,After,-2.00\n2028-03-03,Last,-3.00\n",
			[]string{"2028-03-01|Before|100", "2028-03-02|After|-200", "2028-03-03|Last|-300"},
			[]SkippedRow{{Line: 3, Reason: brokenQuotes}},
		},
		{
			"more bad rows later",
			"2028-04-01,\"Fare,-2.00\n2028-03-02,After,-2.00\n2028-04-31,Fare,-2.00\n\n2028-03-03,Later,-3.00\n2028-04-02,\"Fee,-1.00\n2028-03-04,Last,-4.00\n2028-04-03,Fee\n",
			[]string{"2028-03-02|After|-200", "2028-03-03|Later|-300", "2028-03-04|Last|-400"},
			[]SkippedRow{
				{Line: 2, Reason: brokenQuotes},
				{Line: 4, Reason: `bad date "2028-04-31"`},
				{Line: 7, Reason: brokenQuotes},
				{Line: 9, Reason: "expected 3 columns, found 2"},
			},
		},
		{
			"two unclosed rows in a row",
			"2028-04-01,\"Fare,-2.00\n2028-04-02,\"Fee,-1.00\n2028-03-02,After,-2.00\n",
			[]string{"2028-03-02|After|-200"},
			[]SkippedRow{{Line: 2, Reason: brokenQuotes}, {Line: 3, Reason: brokenQuotes}},
		},
		{
			"value with a line break in the next row",
			"2028-04-01,\"Fare,-2.00\n2028-03-02,\"Studio,\nNorth\",-2.00\n2028-04-02,Fee,x\n",
			[]string{"2028-03-02|Studio,\nNorth|-200"},
			[]SkippedRow{{Line: 2, Reason: brokenQuotes}, {Line: 5, Reason: `bad amount "x"`}},
		},
		{
			"last row without a line ending",
			"2028-03-01,Before,1.00\n2028-04-01,\"Fare,-2.00",
			[]string{"2028-03-01|Before|100"},
			[]SkippedRow{{Line: 3, Reason: brokenQuotes}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := "Date,Description,Amount\n" + tt.rows
			checkExport(t, data, tt.want, tt.skipped)
			checkExport(t, strings.ReplaceAll(data, "\n", "\r\n"), tt.want, tt.skipped)
		})
	}
}

func TestReadExportCountsLinesOfTheFile(t *testing.T) {
	data := "Date,Description,Amount\n" + // line 1
		"\n" +
		"2028-03-01,\"Studio,\nNorth\",-1.00\n" + // lines 3 and 4
		"2028-04-31,Fare,-2.00\n" + // line 5
		"2028-02-30,\"Studio,\nSouth\",-2.00\n" + // lines 6 and 7
		"\n" +
		"2028-04-01,\"Fare,\nEast\"\n" + // lines 9 and 10
		"2028-03-02,After,-2.00\n" + // line 11
		"2028-04-01,Fare,2.001" // line 12
	want := []string{"2028-03-01|Studio,\nNorth|-100", "2028-03-02|After|-200"}
	skipped := []SkippedRow{
		{Line: 5, Reason: `bad date "2028-04-31"`},
		{Line: 6, Reason: `bad date "2028-02-30"`},
		{Line: 9, Reason: "expected 3 columns, found 2"},
		{Line: 12, Reason: `bad amount "2.001"`},
	}
	checkExport(t, data, want, skipped)
	checkExport(t, strings.ReplaceAll(data, "\n", "\r\n"), want, skipped)
}

func TestReadExportReportsEveryRowWhenNoneCanBeRead(t *testing.T) {
	data := "Date,Description,Amount\n2028-04-31,Fare,-2.00\n2028-04-01,Fare\n2028-04-01,Fare,two\n"
	checkExport(t, data, nil, []SkippedRow{
		{Line: 2, Reason: `bad date "2028-04-31"`},
		{Line: 3, Reason: "expected 3 columns, found 2"},
		{Line: 4, Reason: `bad amount "two"`},
	})
}

func TestReadExportReturnsReadError(t *testing.T) {
	tests := []struct {
		name string
		data string
	}{
		{"before the header", ""},
		{"after a complete row", "Date,Description,Amount\n2028-03-01,Valid row,1.00\n"},
		{"partway through a row", "Date,Description,Amount\n2028-03-01,Valid row,1.00\n2028-03-02,Fa"},
		{"partway through an amount", "Date,Description,Amount\n2028-03-01,Valid row,1.00\n2028-03-02,Fare,-2"},
		{"inside an open quote", "Date,Description,Amount\n2028-03-01,Valid row,1.00\n2028-03-02,\"Fare"},
		{"after a quote inside a value", "Date,Description,Amount\n2028-03-01,Valid row,1.00\n2028-03-02,Fa\"re"},
		{"after a skipped row", "Date,Description,Amount\n2028-04-31,Fare,-2.00\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := io.MultiReader(strings.NewReader(tt.data), iotest.ErrReader(errors.New("read failed")))
			if _, _, err := readExport(r); err == nil {
				t.Error("returned no error for a failed read")
			}
			// This reader gives the data, fails once and then reports the end.
			if _, _, err := readExport(iotest.TimeoutReader(strings.NewReader(tt.data))); err == nil {
				t.Error("returned no error for a read that failed once")
			}
		})
	}
}
