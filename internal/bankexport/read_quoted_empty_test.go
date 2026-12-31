package bankexport_test

import (
	"strings"
	"testing"

	"github.com/lioneljmorrison/spend-report/internal/bankexport"
)

func TestReadReportsQuotedEmptyRow(t *testing.T) {
	const reason = "expected 3 columns, found 1"
	shop := transaction{"2026-04-01", "Map Shop", "-325"}
	credit := transaction{"2026-04-02", "Map Credit", "150"}
	tests := []struct {
		name         string
		input        string
		transactions []transaction
		skipped      []skip
	}{
		{
			"between valid rows",
			"Date,Description,Amount\n2026-04-01,Map Shop,-3.25\n\"\"\n2026-04-02,Map Credit,1.50\n",
			[]transaction{shop, credit},
			[]skip{{3, reason}},
		},
		{
			"windows line endings",
			"Date,Description,Amount\r\n2026-04-01,Map Shop,-3.25\r\n\"\"\r\n2026-04-02,Map Credit,1.50\r\n",
			[]transaction{shop, credit},
			[]skip{{3, reason}},
		},
		{
			"last line without a newline",
			"Date,Description,Amount\n2026-04-01,Map Shop,-3.25\n\"\"",
			[]transaction{shop},
			[]skip{{3, reason}},
		},
		{
			"only row",
			"Date,Description,Amount\n\"\"\n",
			nil,
			[]skip{{2, reason}},
		},
		{
			"two in a row",
			"Date,Description,Amount\n\"\"\n\"\"\n2026-04-02,Map Credit,1.50\n",
			[]transaction{credit},
			[]skip{{2, reason}, {3, reason}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, skipped, err := bankexport.Read(strings.NewReader(tt.input))
			if err != nil {
				t.Fatal(err)
			}
			assertTransactions(t, got, tt.transactions)
			assertSkipped(t, skipped, tt.skipped)
		})
	}
}

func TestReadTellsQuotedEmptyRowsFromBlankLines(t *testing.T) {
	const input = "Date,Description,Amount\n" +
		"2026-04-01,Map Shop,-3.25\n" +
		"\n" +
		"\"\"\n" +
		"   \n" +
		"\t\n" +
		"\"\"\n" +
		"\n" +
		"2026-04-02,Map Credit,1.50\n"

	got, skipped, err := bankexport.Read(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	assertTransactions(t, got, []transaction{
		{"2026-04-01", "Map Shop", "-325"},
		{"2026-04-02", "Map Credit", "150"},
	})
	assertSkipped(t, skipped, []skip{
		{4, "expected 3 columns, found 1"},
		{7, "expected 3 columns, found 1"},
	})
}

func TestReadKeepsQuotedEmptyRowInSkippedOrder(t *testing.T) {
	const input = "Date,Description,Amount\n" +
		"2026-04-31,Map Shop,-3.25\n" +
		"\"\"\n" +
		"2026-04-10,Corner Cafe\n" +
		"2026-04-02,Map Credit,1.50\n"

	got, skipped, err := bankexport.Read(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	assertTransactions(t, got, []transaction{{"2026-04-02", "Map Credit", "150"}})
	assertSkipped(t, skipped, []skip{
		{2, `bad date "2026-04-31"`},
		{3, "expected 3 columns, found 1"},
		{4, "expected 3 columns, found 2"},
	})
}
