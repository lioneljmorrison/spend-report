package report_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/lioneljmorrison/spend-report/internal/bankexport"
	"github.com/lioneljmorrison/spend-report/internal/report"
	"github.com/lioneljmorrison/spend-report/internal/spending"
)

type decodedCategory struct {
	Category string
	Amount   string
}

type decodedMonth struct {
	Month      string
	Categories []decodedCategory
	Total      string
}

type decodedSkipped struct {
	Line   int
	Reason string
}

type decodedReport struct {
	Months  []decodedMonth
	Skipped []decodedSkipped
}

// decodedJSON makes the JSON report and reads it back.
func decodedJSON(t *testing.T, months []spending.Month, skipped []bankexport.Skipped) decodedReport {
	t.Helper()
	text, err := report.JSON(months, skipped)
	if err != nil {
		t.Fatal(err)
	}
	var decoded decodedReport
	if err := json.Unmarshal([]byte(text), &decoded); err != nil {
		t.Fatalf("read the JSON report: %v\n%s", err, text)
	}
	return decoded
}

func TestJSONLayout(t *testing.T) {
	april := month(t, "2026-04", "1525", amount{"Groceries", "1200"}, amount{"Eating out", "325"})
	june := month(t, "2026-06", "-6000", amount{"Fun", "0"}, amount{"Home", "-6000"})
	skipped := []bankexport.Skipped{
		{Line: 3, Reason: `bad date "2026-04-31"`},
		{Line: 6, Reason: "expected 3 columns, found 2"},
	}
	const aprilJSON = `    {
      "month": "2026-04",
      "categories": [
        {
          "category": "Groceries",
          "amount": "12.00"
        },
        {
          "category": "Eating out",
          "amount": "3.25"
        }
      ],
      "total": "15.25"
    }`
	const juneJSON = `    {
      "month": "2026-06",
      "categories": [
        {
          "category": "Fun",
          "amount": "0.00"
        },
        {
          "category": "Home",
          "amount": "-60.00"
        }
      ],
      "total": "-60.00"
    }`
	const skippedJSON = `[
    {
      "line": 3,
      "reason": "bad date \"2026-04-31\""
    },
    {
      "line": 6,
      "reason": "expected 3 columns, found 2"
    }
  ]`
	const start = "{\n  \"months\": [\n"
	const middle = "\n  ],\n  \"skipped\": "
	const end = "\n}\n"

	tests := []struct {
		name    string
		months  []spending.Month
		skipped []bankexport.Skipped
		want    string
	}{
		{"nil skipped rows", []spending.Month{april}, nil, start + aprilJSON + middle + "[]" + end},
		{"empty skipped rows", []spending.Month{june}, []bankexport.Skipped{}, start + juneJSON + middle + "[]" + end},
		{"two months and skipped rows", []spending.Month{april, june}, skipped, start + aprilJSON + ",\n" + juneJSON + middle + skippedJSON + end},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := report.JSON(tt.months, tt.skipped)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("JSON returned\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

func TestJSONWithOnlySkippedRows(t *testing.T) {
	got := decodedJSON(t, nil, []bankexport.Skipped{{Line: 2, Reason: `bad date "yesterday"`}})
	if len(got.Months) != 0 {
		t.Errorf("months are %v, want none", got.Months)
	}
	want := []decodedSkipped{{Line: 2, Reason: `bad date "yesterday"`}}
	if !reflect.DeepEqual(got.Skipped, want) {
		t.Errorf("skipped rows are %v, want %v", got.Skipped, want)
	}
}

func TestJSONAmountsAreExactAndNotPadded(t *testing.T) {
	for _, tt := range plainAmounts {
		t.Run(tt.cents, func(t *testing.T) {
			m := month(t, "2026-05", tt.cents, amount{"Home", tt.cents})
			got := decodedJSON(t, []spending.Month{m}, nil).Months
			want := []decodedMonth{{
				Month:      "2026-05",
				Categories: []decodedCategory{{"Home", tt.want}},
				Total:      tt.want,
			}}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("months are %v, want %v", got, want)
			}
		})
	}
}

func TestJSONKeepsCategoryNames(t *testing.T) {
	categories := []string{
		`Food, drink`,
		`The "big" shop`,
		`Lamps & <shades>`,
		`Back\slash\n`,
		`100% cotton`,
		`Épicerie fine`,
		`Household, garden and everything else`,
	}
	for _, category := range categories {
		t.Run(category, func(t *testing.T) {
			m := month(t, "2026-05", "1200", amount{category, "1200"})
			got := decodedJSON(t, []spending.Month{m}, nil).Months
			want := []decodedMonth{{
				Month:      "2026-05",
				Categories: []decodedCategory{{category, "12.00"}},
				Total:      "12.00",
			}}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("months are %q, want %q", got, want)
			}
		})
	}
}

func TestJSONKeepsSkipReasons(t *testing.T) {
	reasons := []string{
		`bad amount "1,204.50"`,
		`bad amount "5" off"`,
		`bad amount "50%d"`,
		`bad date "2026\04\n1"`,
		"bad date \"2026-04\n\t01\"",
		`bad amount "£3.25 & <more>"`,
	}
	for _, reason := range reasons {
		t.Run(reason, func(t *testing.T) {
			m := month(t, "2026-05", "1200", amount{"Home", "1200"})
			got := decodedJSON(t, []spending.Month{m}, []bankexport.Skipped{{Line: 14, Reason: reason}}).Skipped
			want := []decodedSkipped{{Line: 14, Reason: reason}}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("skipped rows are %q, want %q", got, want)
			}
		})
	}
}
