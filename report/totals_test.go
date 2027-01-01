package report_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/lioneljmorrison/spend-report/report"
	"github.com/lioneljmorrison/spend-report/spending"
)

func checkTotals(t *testing.T, months []spending.Month, want string) {
	t.Helper()
	var got bytes.Buffer
	if err := report.Totals(&got, months); err != nil {
		t.Fatalf("Totals: %v", err)
	}
	if got.String() != want {
		t.Errorf("totals:\n got %q\nwant %q", got.String(), want)
	}
}

func TestTotalsAddsUpMonths(t *testing.T) {
	january := month(2026, time.January, 1525, spent("Groceries", 1200), spent("Eating out", 325))
	march := month(2026, time.March, -5001, spent("Groceries", 999), spent("Home", -6000))

	tests := []struct {
		name   string
		months []spending.Month
		want   string
	}{
		{"two months", []spending.Month{january, march}, "\nAll months\n" +
			"  Groceries" + strings.Repeat(" ", 18) + "21.99\n" +
			"  Eating out" + strings.Repeat(" ", 18) + "3.25\n" +
			"  Home" + strings.Repeat(" ", 22) + "-60.00\n" +
			"  Total" + strings.Repeat(" ", 21) + "-34.76\n"},
		{"category at zero across months", []spending.Month{
			month(2026, time.May, 200, spent("Travel", 200)),
			month(2026, time.June, -200, spent("Travel", -200)),
			month(2026, time.July, 300, spent("Home", 300)),
		}, "\nAll months\n" +
			"  Home" + strings.Repeat(" ", 24) + "3.00\n" +
			"  Travel" + strings.Repeat(" ", 22) + "0.00\n" +
			"  Total" + strings.Repeat(" ", 23) + "3.00\n"},
		{"equal amounts go by name", []spending.Month{
			month(2026, time.May, 500, spent("Travel", 500)),
			month(2026, time.June, 500, spent("Home", 250), spent("Books", 250)),
		}, "\nAll months\n" +
			"  Travel" + strings.Repeat(" ", 22) + "5.00\n" +
			"  Books" + strings.Repeat(" ", 23) + "2.50\n" +
			"  Home" + strings.Repeat(" ", 24) + "2.50\n" +
			"  Total" + strings.Repeat(" ", 22) + "10.00\n"},
		{"months whose own totals are not the sums of their rows", []spending.Month{
			month(2026, time.May, 900, spent("Travel", 200)),
			month(2026, time.June, 700, spent("Home", 300)),
		}, "\nAll months\n" +
			"  Home" + strings.Repeat(" ", 24) + "3.00\n" +
			"  Travel" + strings.Repeat(" ", 22) + "2.00\n" +
			"  Total" + strings.Repeat(" ", 23) + "5.00\n"},
		{"name outside ASCII", []spending.Month{
			month(2026, time.May, 100, spent("Café", 100)),
			month(2026, time.June, 200, spent("Café", 200)),
		}, "\nAll months\n" +
			"  Café" + strings.Repeat(" ", 24) + "3.00\n" +
			"  Total" + strings.Repeat(" ", 23) + "3.00\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkTotals(t, tt.months, tt.want)
		})
	}
}

func TestTotalsWritesNothingForOneMonth(t *testing.T) {
	january := month(2026, time.January, 1525, spent("Groceries", 1200), spent("Eating out", 325))
	tests := []struct {
		name   string
		months []spending.Month
	}{
		{"one month", []spending.Month{january}},
		{"no month", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkTotals(t, tt.months, "")
		})
	}
}

func TestTotalsReturnsWriteError(t *testing.T) {
	full := errors.New("disk full")
	months := []spending.Month{
		month(2026, time.January, 1200, spent("Groceries", 1200)),
		month(2026, time.February, 300, spent("Eating out", 300)),
	}

	var whole bytes.Buffer
	if err := report.Totals(&whole, months); err != nil {
		t.Fatalf("Totals: %v", err)
	}
	if whole.Len() == 0 {
		t.Fatal("Totals wrote nothing")
	}
	for room := 0; room < whole.Len(); room++ {
		if err := report.Totals(&fullWriter{room: room, err: full}, months); !errors.Is(err, full) {
			t.Errorf("with room for %d of %d bytes: Totals error = %v, want %v", room, whole.Len(), err, full)
		}
	}
}
