package report

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"

	"github.com/lioneljmorrison/spend-report/export"
)

// decodedReport is a JSON report read back by someone who uses the numbers.
type decodedReport struct {
	Months []struct {
		Month      string
		Categories []struct{ Category, Amount string }
		Total      string
	}
	Skipped []struct {
		Line   int
		Reason string
	}
}

func jsonOutput(t *testing.T, months []Month, skipped []export.SkippedRow) string {
	t.Helper()
	var out bytes.Buffer
	if err := WriteJSON(&out, months, skipped); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// decodeReport writes a report with one month, one category and one skipped
// row, and reads it back.
func decodeReport(t *testing.T, entry Entry, reason string) decodedReport {
	t.Helper()
	got := jsonOutput(t,
		[]Month{{Month: "2026-05", Categories: []Entry{entry}, Total: entry.Amount}},
		[]export.SkippedRow{{Line: 4, Reason: reason}})
	var report decodedReport
	if err := json.Unmarshal([]byte(got), &report); err != nil {
		t.Fatalf("cannot read the report back: %v\n%s", err, got)
	}
	if len(report.Months) != 1 || len(report.Months[0].Categories) != 1 || len(report.Skipped) != 1 {
		t.Fatalf("got:\n%s\nwant one month with one category, and one skipped row", got)
	}
	return report
}

func TestWriteJSONLayout(t *testing.T) {
	may := Month{
		Month:      "2026-05",
		Categories: []Entry{{Category: "Travel", Amount: 2000}, {Category: "Home", Amount: 0}},
		Total:      2000,
	}
	july := Month{
		Month:      "2026-07",
		Categories: []Entry{{Category: "Home", Amount: -6000}},
		Total:      -6000,
	}
	skipped := []export.SkippedRow{
		{Line: 3, Reason: `bad date "2026-05-32"`},
		{Line: 12, Reason: "expected 3 columns, found 2"},
	}

	cases := []struct {
		name    string
		months  []Month
		skipped []export.SkippedRow
		want    string
	}{
		{"two months", []Month{may, july}, nil, `{
  "months": [
    {
      "month": "2026-05",
      "categories": [
        {
          "category": "Travel",
          "amount": "20.00"
        },
        {
          "category": "Home",
          "amount": "0.00"
        }
      ],
      "total": "20.00"
    },
    {
      "month": "2026-07",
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
`},
		{"month and skipped rows", []Month{july}, skipped, `{
  "months": [
    {
      "month": "2026-07",
      "categories": [
        {
          "category": "Home",
          "amount": "-60.00"
        }
      ],
      "total": "-60.00"
    }
  ],
  "skipped": [
    {
      "line": 3,
      "reason": "bad date \"2026-05-32\""
    },
    {
      "line": 12,
      "reason": "expected 3 columns, found 2"
    }
  ]
}
`},
		{"month with nil categories", []Month{{Month: "2026-05", Categories: nil}}, nil, `{
  "months": [
    {
      "month": "2026-05",
      "categories": [],
      "total": "0.00"
    }
  ],
  "skipped": []
}
`},
		{"month with empty categories", []Month{{Month: "2026-05", Categories: []Entry{}}}, nil, `{
  "months": [
    {
      "month": "2026-05",
      "categories": [],
      "total": "0.00"
    }
  ],
  "skipped": []
}
`},
		{"empty months and skipped rows", []Month{}, []export.SkippedRow{}, `{
  "months": [],
  "skipped": []
}
`},
		{"nothing to report", nil, nil, `{
  "months": [],
  "skipped": []
}
`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := jsonOutput(t, c.months, c.skipped); got != c.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, c.want)
			}
		})
	}
}

func TestWriteJSONTextReadsBack(t *testing.T) {
	texts := []string{
		"Home, garden",
		`The "good" shop`,
		`In \ out`,
		"Cafés & crêpes",
	}
	for _, text := range texts {
		report := decodeReport(t, Entry{Category: text, Amount: 325}, text)
		if got := report.Months[0].Categories[0].Category; got != text {
			t.Errorf("category reads back as %q, want %q", got, text)
		}
		if got := report.Skipped[0].Reason; got != text {
			t.Errorf("reason reads back as %q, want %q", got, text)
		}
	}
}

func TestWriteJSONKeepsAmountsExact(t *testing.T) {
	for _, c := range amountCases {
		report := decodeReport(t, Entry{Category: "Home", Amount: c.cents}, "bad row")
		if got := report.Months[0].Categories[0].Amount; got != c.want {
			t.Errorf("%d cents: amount is %q, want %q", c.cents, got, c.want)
		}
		if got := report.Months[0].Total; got != c.want {
			t.Errorf("%d cents: total is %q, want %q", c.cents, got, c.want)
		}
	}
}

func TestWriteJSONReturnsWriteError(t *testing.T) {
	months := []Month{{
		Month:      "2026-05",
		Categories: []Entry{{Category: "Home", Amount: 325}},
		Total:      325,
	}}
	skipped := []export.SkippedRow{{Line: 4, Reason: `bad amount "x"`}}

	size := len(jsonOutput(t, months, skipped))
	if size == 0 {
		t.Fatal("WriteJSON wrote nothing")
	}
	for left := range size {
		if err := WriteJSON(&fullWriter{left: left}, months, skipped); !errors.Is(err, errWriterFull) {
			t.Errorf("writer full after %d of %d bytes: got error %v, want %v", left, size, err, errWriterFull)
		}
	}
}
