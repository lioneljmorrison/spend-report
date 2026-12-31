package bank

import (
	"maps"
	"strings"
	"testing"
	"time"
)

func TestReadExportIgnoresSpacesAroundQuotedFirstValue(t *testing.T) {
	tests := []struct {
		name string
		data string
		want []string
	}{
		{
			"space before, CRLF",
			"Date,Description,Amount\r\n \"2028-01-04\",Fee,-2.05\r\n",
			[]string{"2028-01-04|Fee|-205"},
		},
		{
			"space after, CRLF",
			"Date,Description,Amount\r\n\"2028-01-04\" ,Fee,-2.05\r\n",
			[]string{"2028-01-04|Fee|-205"},
		},
		{
			"several rows, CRLF",
			"Date,Description,Amount\r\n  \"2028-01-04\"  ,Fee,-2.05\r\n2028-01-05,Fare,-3\r\n \"2028-01-06\" , \"Studio, East\" ,20\r\n",
			[]string{"2028-01-04|Fee|-205", "2028-01-05|Fare|-300", "2028-01-06|Studio, East|2000"},
		},
		{
			"after a quoted last value, CRLF",
			"Date,Description,Amount\r\n2028-01-03,Fare,\"-3.00\" \r\n \"2028-01-04\",Fee,-2.05\r\n",
			[]string{"2028-01-03|Fare|-300", "2028-01-04|Fee|-205"},
		},
		{
			"no line ending after the last row, CRLF",
			"Date,Description,Amount\r\n \"2028-01-04\",Fee,-2.05",
			[]string{"2028-01-04|Fee|-205"},
		},
		{
			"after a blank line, CRLF",
			"Date,Description,Amount\r\n\r\n \"2028-01-04\",Fee,-2.05\r\n",
			[]string{"2028-01-04|Fee|-205"},
		},
		{
			"after a blank line, LF",
			"Date,Description,Amount\n\n \"2028-01-04\" ,Fee,-2.05\n",
			[]string{"2028-01-04|Fee|-205"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkTransactions(t, tt.data, tt.want)
		})
	}
}

func TestReadExportIgnoresSpacesAroundQuotedValueAfterEmptyField(t *testing.T) {
	tests := []struct {
		name string
		row  string
	}{
		{"space before", "2028-01-04,, \"-2.05\""},
		{"space after", "2028-01-04,,\"-2.05\" "},
		{"empty field written as spaces", "2028-01-04,  , \"-2.05\" "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want := []string{"2028-01-04||-205", "2028-01-05|Fare|-300"}
			checkTransactions(t, "Date,Description,Amount\n"+tt.row+"\n2028-01-05,Fare,-3\n", want)
			checkTransactions(t, "Date,Description,Amount\r\n"+tt.row+"\r\n2028-01-05,Fare,-3\r\n", want)
		})
	}
}

func TestReadExportRejectsInvalidRowStart(t *testing.T) {
	tests := []struct {
		name string
		data string
	}{
		{"text after a quoted first value, CRLF", "Date,Description,Amount\r\n \"2028-01-04\" extra,Fee,-2.05\r\n"},
		{"line of only spaces, CRLF", "Date,Description,Amount\r\n   \r\n2028-01-04,Fee,-2.05\r\n"},
		{"line of only spaces, LF", "Date,Description,Amount\n   \n2028-01-04,Fee,-2.05\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := readExport(strings.NewReader(tt.data)); err == nil {
				t.Fatalf("accepted invalid export %q", tt.data)
			}
		})
	}
}

// checkTransactions reads data and compares its transactions, in any order,
// with want, where each is written as date|description|cents.
func checkTransactions(t *testing.T, data string, want []string) {
	t.Helper()
	got, err := readExport(strings.NewReader(data))
	if err != nil {
		t.Fatalf("reading %q: %v", data, err)
	}
	counts := make(map[string]int)
	for i, tx := range got {
		if tx.AmountCents == nil {
			t.Fatalf("transaction %d has no amount", i)
		}
		counts[tx.Date.Format(time.DateOnly)+"|"+tx.Description+"|"+tx.AmountCents.String()]++
	}
	wantCounts := make(map[string]int)
	for _, tx := range want {
		wantCounts[tx]++
	}
	if !maps.Equal(counts, wantCounts) {
		t.Errorf("reading %q: transaction counts = %v, want %v", data, counts, wantCounts)
	}
}
