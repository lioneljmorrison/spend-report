package report_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/lioneljmorrison/spend-report/bank"
	"github.com/lioneljmorrison/spend-report/report"
	"github.com/lioneljmorrison/spend-report/spending"
)

func TestJSONPrintsWholeReport(t *testing.T) {
	january := month(t, "2028-01", "450", line{"Eating out", "450"}, line{"Travel", "0"})
	march := month(t, "2028-03", "-6000", line{"Home", "-6000"})
	const nothing = `{
  "months": [],
  "skipped": []
}
`

	tests := []struct {
		name    string
		months  []spending.Month
		skipped []bank.SkippedRow
		want    string
	}{
		{"nil lists", nil, nil, nothing},
		{"empty lists", []spending.Month{}, []bank.SkippedRow{}, nothing},
		{
			"months and no skipped rows",
			[]spending.Month{january, march},
			nil,
			`{
  "months": [
    {
      "month": "2028-01",
      "categories": [
        {
          "category": "Eating out",
          "amount": "4.50"
        },
        {
          "category": "Travel",
          "amount": "0.00"
        }
      ],
      "total": "4.50"
    },
    {
      "month": "2028-03",
      "categories": [
        {
          "category": "Home",
          "amount": "-60.00"
        }
      ],
      "total": "-60.00"
    }
  ],
  "skipped": []
}
`,
		},
		{
			"skipped rows and no months",
			nil,
			[]bank.SkippedRow{
				{Line: 2, Reason: "expected 3 columns, found 4"},
				{Line: 12345, Reason: `bad date "2028-04-31"`},
			},
			`{
  "months": [],
  "skipped": [
    {
      "line": 2,
      "reason": "expected 3 columns, found 4"
    },
    {
      "line": 12345,
      "reason": "bad date \"2028-04-31\""
    }
  ]
}
`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := report.JSON(tt.months, tt.skipped)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("report is\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

// The months, categories and skipped rows here are in no sorted order, so a
// report that sorts them itself is found out.
func TestJSONKeepsGivenOrder(t *testing.T) {
	skipped := []bank.SkippedRow{
		{Line: 7, Reason: "expected 3 columns, found 2"},
		{Line: 12, Reason: `bad amount "four"`},
		{Line: 3, Reason: `bad date "2028-04-31"`},
	}
	got := readJSON(t, []spending.Month{
		month(t, "2028-03", "8975", line{"Travel", "450"}, line{"Eating out", "8525"}, line{"Groceries", "0"}),
		month(t, "2028-01", "300", line{"Home", "100"}, line{"Books", "100"}, line{"Pets", "100"}),
		month(t, "2028-02", "700", line{"Groceries", "700"}),
	}, skipped)

	var rows []string
	for _, m := range got.Months {
		for _, c := range m.Categories {
			rows = append(rows, m.Month+" "+c.Category+" "+c.Amount)
		}
		rows = append(rows, m.Month+" total "+m.Total)
	}
	want := []string{
		"2028-03 Travel 4.50",
		"2028-03 Eating out 85.25",
		"2028-03 Groceries 0.00",
		"2028-03 total 89.75",
		"2028-01 Home 1.00",
		"2028-01 Books 1.00",
		"2028-01 Pets 1.00",
		"2028-01 total 3.00",
		"2028-02 Groceries 7.00",
		"2028-02 total 7.00",
	}
	if !slices.Equal(rows, want) {
		t.Errorf("months hold\n%q\nwant\n%q", rows, want)
	}
	if !slices.Equal(got.Skipped, skipped) {
		t.Errorf("skipped rows are %+v, want %+v", got.Skipped, skipped)
	}
}

func TestJSONWritesExactAmounts(t *testing.T) {
	for _, tt := range plainAmounts {
		t.Run(tt.cents, func(t *testing.T) {
			got := readJSON(t, []spending.Month{month(t, "2028-01", tt.cents, line{"Travel", tt.cents})}, nil)
			if len(got.Months) != 1 || len(got.Months[0].Categories) != 1 {
				t.Fatalf("report holds %+v, want one month with one category", got)
			}
			if amount := got.Months[0].Categories[0].Amount; amount != tt.want {
				t.Errorf("amount is %q, want %q", amount, tt.want)
			}
			if total := got.Months[0].Total; total != tt.want {
				t.Errorf("total is %q, want %q", total, tt.want)
			}
		})
	}
}

func TestJSONKeepsCategoryNames(t *testing.T) {
	for _, name := range []string{
		`The "good" stuff`,
		`Rent\bills`,
		"Books & magazines",
		"Cafés",
	} {
		t.Run(name, func(t *testing.T) {
			got := readJSON(t, []spending.Month{month(t, "2028-01", "450", line{name, "450"})}, nil)
			if len(got.Months) != 1 || len(got.Months[0].Categories) != 1 {
				t.Fatalf("report holds %+v, want one month with one category", got)
			}
			if category := got.Months[0].Categories[0].Category; category != name {
				t.Errorf("category is %q, want %q", category, name)
			}
		})
	}
}

func TestJSONKeepsReasonsOfSkippedRows(t *testing.T) {
	skipped := []bank.SkippedRow{
		{Line: 2, Reason: `bad amount "1,204.50"`},
		{Line: 3, Reason: `bad date "2028\04\01"`},
		{Line: 5, Reason: "bad amount \"5\t0\""},
		{Line: 8, Reason: `bad amount "£5"`},
		{Line: 9, Reason: `bad amount "<5 & 6>"`},
		{Line: 10, Reason: `bad amount "5%d"`},
	}
	got := readJSON(t, nil, skipped)
	if !slices.Equal(got.Skipped, skipped) {
		t.Errorf("skipped rows are %+v, want %+v", got.Skipped, skipped)
	}
}

// jsonReport is what a program that reads the JSON report gets from it.
type jsonReport struct {
	Months  []jsonMonth
	Skipped []bank.SkippedRow
}

type jsonMonth struct {
	Month      string
	Categories []jsonCategory
	Total      string
}

type jsonCategory struct {
	Category string
	Amount   string
}

// readJSON writes a JSON report and reads it back.
func readJSON(t *testing.T, months []spending.Month, skipped []bank.SkippedRow) jsonReport {
	t.Helper()
	text, err := report.JSON(months, skipped)
	if err != nil {
		t.Fatal(err)
	}
	var got jsonReport
	if err := json.Unmarshal([]byte(text), &got); err != nil {
		t.Fatalf("reading the report back: %v\n%s", err, text)
	}
	return got
}
