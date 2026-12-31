package report_test

import (
	"bytes"
	"errors"
	"fmt"
	"testing"

	"github.com/lioneljmorrison/spend-report/internal/export"
	"github.com/lioneljmorrison/spend-report/internal/report"
)

func TestWriteTextMonthSections(t *testing.T) {
	months := []report.MonthSpend{
		{
			Month: "2026-05",
			Categories: []report.CategorySpend{
				{Category: "Studio", Amount: 150},
				{Category: "Transit", Amount: 0},
				{Category: "Books", Amount: -5},
			},
			Total: 145,
		},
		{
			Month:      "2026-07",
			Categories: []report.CategorySpend{{Category: "ABCDEFGHIJKLMNOPQRST", Amount: 99900}},
			Total:      99900,
		},
	}
	const want = "Spending report\n\n" +
		"2026-05\n" +
		"  Studio                      1.50\n" +
		"  Transit                     0.00\n" +
		"  Books                      -0.05\n" +
		"  Total                       1.45\n\n" +
		"2026-07\n" +
		"  ABCDEFGHIJKLMNOPQRST      999.00\n" +
		"  Total                     999.00\n"
	var got bytes.Buffer
	if err := report.WriteText(&got, months, nil); err != nil {
		t.Fatalf("WriteText: %v", err)
	}
	if got.String() != want {
		t.Errorf("report = %q, want %q", got.String(), want)
	}
}

func TestWriteTextSkippedRows(t *testing.T) {
	skipped := []export.Skipped{
		{Line: 3, Reason: "bad amount \"none\""},
		{Line: 7, Reason: "expected 3 columns, found 2"},
	}
	const skippedText = "\nSkipped rows\n" +
		"  line 3: bad amount \"none\"\n" +
		"  line 7: expected 3 columns, found 2\n"
	month := report.MonthSpend{
		Month:      "2026-05",
		Categories: []report.CategorySpend{{Category: "Other", Amount: 35}},
		Total:      35,
	}
	tests := []struct {
		name   string
		months []report.MonthSpend
		body   string
	}{
		{"with a month", []report.MonthSpend{month}, "\n2026-05\n  Other                       0.35\n  Total                       0.35\n"},
		{"all rows skipped", nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got bytes.Buffer
			if err := report.WriteText(&got, tt.months, skipped); err != nil {
				t.Fatalf("WriteText: %v", err)
			}
			want := "Spending report\n" + tt.body + skippedText
			if got.String() != want {
				t.Errorf("report = %q, want %q", got.String(), want)
			}
		})
	}
}

func TestWriteTextKeepsHundredths(t *testing.T) {
	tests := []struct {
		name   string
		amount int64
		want   string
	}{
		{"beyond float precision", 9007199254740993, "90071992547409.93"},
		{"largest balance", 9223372036854775807, "92233720368547758.07"},
		{"smallest balance", -9223372036854775808, "-92233720368547758.08"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			months := []report.MonthSpend{{
				Month:      "2026-05",
				Categories: []report.CategorySpend{{Category: "Studio", Amount: tt.amount}},
				Total:      tt.amount,
			}}
			var got bytes.Buffer
			if err := report.WriteText(&got, months, nil); err != nil {
				t.Fatalf("WriteText: %v", err)
			}
			want := fmt.Sprintf("Spending report\n\n2026-05\n  %-20s%s\n  %-20s%s\n", "Studio", tt.want, "Total", tt.want)
			if got.String() != want {
				t.Errorf("report = %q, want %q", got.String(), want)
			}
		})
	}
}

type failingTextWriter struct {
	remaining int
	err       error
}

func (w *failingTextWriter) Write(p []byte) (int, error) {
	if len(p) <= w.remaining {
		w.remaining -= len(p)
		return len(p), nil
	}
	n := w.remaining
	w.remaining = 0
	return n, w.err
}

func TestWriteTextReportsWriteFailure(t *testing.T) {
	want := errors.New("output interrupted")
	months := []report.MonthSpend{{
		Month:      "2026-05",
		Categories: []report.CategorySpend{{Category: "Studio", Amount: 150}},
		Total:      150,
	}}
	tests := []struct {
		name      string
		remaining int
	}{
		{"before any output", 0},
		{"after the title", len("Spending report\n")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := &failingTextWriter{remaining: tt.remaining, err: want}
			if err := report.WriteText(w, months, nil); !errors.Is(err, want) {
				t.Errorf("WriteText error = %v, want %v", err, want)
			}
		})
	}
}
