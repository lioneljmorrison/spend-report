package report_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/lioneljmorrison/spend-report/internal/export"
	"github.com/lioneljmorrison/spend-report/internal/report"
)

func TestWriteJSONMonths(t *testing.T) {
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
			Categories: []report.CategorySpend{{Category: "Maps", Amount: -201}},
			Total:      -201,
		},
	}
	const want = "{\n" +
		"  \"months\": [\n" +
		"    {\n" +
		"      \"month\": \"2026-05\",\n" +
		"      \"categories\": [\n" +
		"        {\n" +
		"          \"category\": \"Studio\",\n" +
		"          \"amount\": \"1.50\"\n" +
		"        },\n" +
		"        {\n" +
		"          \"category\": \"Transit\",\n" +
		"          \"amount\": \"0.00\"\n" +
		"        },\n" +
		"        {\n" +
		"          \"category\": \"Books\",\n" +
		"          \"amount\": \"-0.05\"\n" +
		"        }\n" +
		"      ],\n" +
		"      \"total\": \"1.45\"\n" +
		"    },\n" +
		"    {\n" +
		"      \"month\": \"2026-07\",\n" +
		"      \"categories\": [\n" +
		"        {\n" +
		"          \"category\": \"Maps\",\n" +
		"          \"amount\": \"-2.01\"\n" +
		"        }\n" +
		"      ],\n" +
		"      \"total\": \"-2.01\"\n" +
		"    }\n" +
		"  ],\n" +
		"  \"skipped\": []\n" +
		"}\n"
	var got bytes.Buffer
	if err := report.WriteJSON(&got, months, nil); err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}
	if got.String() != want {
		t.Errorf("report = %q, want %q", got.String(), want)
	}
}

func TestWriteJSONWithoutMonths(t *testing.T) {
	tests := []struct {
		name    string
		skipped []export.Skipped
		want    string
	}{
		{"empty report", nil, "{\n  \"months\": [],\n  \"skipped\": []\n}\n"},
		{
			name: "all rows skipped",
			skipped: []export.Skipped{
				{Line: 3, Reason: "bad amount \"none\""},
				{Line: 7, Reason: "expected 3 columns, found 2"},
			},
			want: "{\n  \"months\": [],\n  \"skipped\": [\n" +
				"    {\n      \"line\": 3,\n      \"reason\": \"bad amount \\\"none\\\"\"\n    },\n" +
				"    {\n      \"line\": 7,\n      \"reason\": \"expected 3 columns, found 2\"\n    }\n" +
				"  ]\n}\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got bytes.Buffer
			if err := report.WriteJSON(&got, nil, tt.skipped); err != nil {
				t.Fatalf("WriteJSON: %v", err)
			}
			if got.String() != tt.want {
				t.Errorf("report = %q, want %q", got.String(), tt.want)
			}
		})
	}
}

func TestWriteJSONKeepsHundredths(t *testing.T) {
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
			if err := report.WriteJSON(&got, months, nil); err != nil {
				t.Fatalf("WriteJSON: %v", err)
			}
			var compact bytes.Buffer
			if err := json.Compact(&compact, got.Bytes()); err != nil {
				t.Fatalf("read report: %v", err)
			}
			want := fmt.Sprintf("{\"months\":[{\"month\":\"2026-05\",\"categories\":[{\"category\":\"Studio\",\"amount\":%q}],\"total\":%q}],\"skipped\":[]}", tt.want, tt.want)
			if compact.String() != want {
				t.Errorf("report = %q, want %q", compact.String(), want)
			}
		})
	}
}

func TestWriteJSONReportsWriteFailure(t *testing.T) {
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
		{"after the opening line", len("{\n")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := &failingTextWriter{remaining: tt.remaining, err: want}
			if err := report.WriteJSON(w, months, nil); !errors.Is(err, want) {
				t.Errorf("WriteJSON error = %v, want %v", err, want)
			}
		})
	}
}
