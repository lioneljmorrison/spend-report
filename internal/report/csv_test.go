package report_test

import (
	"bytes"
	"encoding/csv"
	"errors"
	"reflect"
	"testing"

	"github.com/lioneljmorrison/spend-report/internal/report"
)

func TestWriteCSVRows(t *testing.T) {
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
			Month: "2026-07",
			Categories: []report.CategorySpend{
				{Category: "Prints", Amount: 9223372036854775807},
				{Category: "Maps", Amount: -9223372036854775808},
			},
			Total: -1,
		},
	}
	const want = "month,category,amount\n" +
		"2026-05,Studio,1.50\n" +
		"2026-05,Transit,0.00\n" +
		"2026-05,Books,-0.05\n" +
		"2026-07,Prints,92233720368547758.07\n" +
		"2026-07,Maps,-92233720368547758.08\n"
	var got bytes.Buffer
	if err := report.WriteCSV(&got, months); err != nil {
		t.Fatalf("WriteCSV: %v", err)
	}
	if got.String() != want {
		t.Errorf("report = %q, want %q", got.String(), want)
	}
}

func TestWriteCSVEmpty(t *testing.T) {
	var got bytes.Buffer
	if err := report.WriteCSV(&got, nil); err != nil {
		t.Fatalf("WriteCSV: %v", err)
	}
	const want = "month,category,amount\n"
	if got.String() != want {
		t.Errorf("report = %q, want %q", got.String(), want)
	}
}

func TestWriteCSVPreservesCategoryFields(t *testing.T) {
	months := []report.MonthSpend{{
		Month: "2026-05",
		Categories: []report.CategorySpend{
			{Category: "Maps, Charts", Amount: 150},
			{Category: "Rare \"Books\"", Amount: 100},
		},
		Total: 250,
	}}
	var got bytes.Buffer
	if err := report.WriteCSV(&got, months); err != nil {
		t.Fatalf("WriteCSV: %v", err)
	}
	records, err := csv.NewReader(&got).ReadAll()
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	want := [][]string{
		{"month", "category", "amount"},
		{"2026-05", "Maps, Charts", "1.50"},
		{"2026-05", "Rare \"Books\"", "1.00"},
	}
	if !reflect.DeepEqual(records, want) {
		t.Errorf("records = %q, want %q", records, want)
	}
}

func TestWriteCSVReportsWriteFailure(t *testing.T) {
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
		{"after the header", len("month,category,amount\n")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := &failingTextWriter{remaining: tt.remaining, err: want}
			if err := report.WriteCSV(w, months); !errors.Is(err, want) {
				t.Errorf("WriteCSV error = %v, want %v", err, want)
			}
		})
	}
}
