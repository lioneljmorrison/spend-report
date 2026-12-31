package report_test

import (
	"errors"
	"testing"
)

func TestWriteMonthlyText(t *testing.T) {
	const jan = "\n2027-01\n"
	const feb = "\n2027-02\n"
	const title = "Spending report\n"
	const skipped = "\nSkipped rows\n  line 3: bad date \"soon\"\n"
	janLines := amountLine("Eating out", "3.40") + amountLine("Total", "3.40")
	febLines := amountLine("Travel", "-1.20") + amountLine("Total", "-1.20")
	tests := []struct {
		name, rows, want string
	}{
		{
			"two months",
			"2027-02-03,City Buses,1.20\n2027-01-02,Corner Cafe,-3.40\n",
			title + jan + janLines + feb + febLines,
		},
		{
			"two months and a skipped row",
			"2027-02-03,City Buses,1.20\nsoon,Corner Cafe,-4.00\n2027-01-02,Corner Cafe,-3.40\n",
			title + jan + janLines + feb + febLines + skipped,
		},
		{
			"one month",
			"2027-01-02,Corner Cafe,-3.40\n",
			title + jan + janLines,
		},
		{
			"only skipped rows",
			"soon,Corner Cafe,-4.00\n",
			title + "\nSkipped rows\n  line 2: bad date \"soon\"\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rep := build(t, header+tt.rows, rules)
			full := render(t, rep.WriteText)
			checkOutput(t, "monthly text", rep.WriteMonthlyText, tt.want)
			checkOutput(t, "full text after monthly text", rep.WriteText, full)
			checkOutput(t, "monthly text after full text", rep.WriteMonthlyText, tt.want)
		})
	}
}

func TestWriteMonthlyTextReportsFailedWrite(t *testing.T) {
	rep := build(t, header+
		"2027-01-02,Corner Cafe,-3.40\n"+
		"2027-02-03,City Buses,1.20\n"+
		"soon,Corner Cafe,-4.00\n", rules)
	size := len(render(t, rep.WriteMonthlyText))
	for room := range size {
		if err := rep.WriteMonthlyText(&fullWriter{left: room}); !errors.Is(err, errFull) {
			t.Fatalf("with room for %d of %d bytes, error is %v, want one that wraps %q", room, size, err, errFull)
		}
	}
}
