package report_test

import "testing"

func TestReportOmitsZeroOnlyMonths(t *testing.T) {
	const emptyJSON = "{\n  \"months\": [],\n  \"skipped\": []\n}\n"
	const skippedJSON = `{
  "months": [],
  "skipped": [
    {
      "line": 2,
      "reason": "bad date \"soon\""
    }
  ]
}
`
	const skippedText = "Spending report\n\nSkipped rows\n  line 2: bad date \"soon\"\n"

	tests := []struct {
		name, rows, text, csv, json string
	}{
		{
			name: "single zero row",
			rows: "2026-05-01,Corner Cafe,0.00\n",
			text: "Spending report\n",
			csv:  csvHeader,
			json: emptyJSON,
		},
		{
			name: "multiple zero rows in one month",
			rows: "2026-05-01,Corner Cafe,0.00\n2026-05-02,City Buses,-0.00\n",
			text: "Spending report\n",
			csv:  csvHeader,
			json: emptyJSON,
		},
		{
			name: "zero row with income in the same month",
			rows: "2026-05-01,City Buses,0.00\n2026-05-28,Acme Payroll,2100.00\n",
			text: "Spending report\n",
			csv:  csvHeader,
			json: emptyJSON,
		},
		{
			name: "zero row with a skipped row",
			rows: "soon,Corner Cafe,-1.00\n2026-05-01,City Buses,0.00\n",
			text: skippedText,
			csv:  csvHeader,
			json: skippedJSON,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rep := build(t, header+tt.rows, rules)
			checkOutput(t, "text", rep.WriteText, tt.text)
			checkOutput(t, "csv", rep.WriteCSV, tt.csv)
			checkOutput(t, "json", rep.WriteJSON, tt.json)
		})
	}
}

func TestReportZeroOnlyMonthDoesNotTriggerAllMonths(t *testing.T) {
	t.Run("one active month beside a zero-only month", func(t *testing.T) {
		rep := build(t, header+
			"2026-01-01,City Buses,0.00\n"+
			"2026-02-02,Corner Cafe,-4.50\n", rules)
		wantText := "Spending report\n\n2026-02\n" +
			amountLine("Eating out", "4.50") +
			amountLine("Total", "4.50")
		wantCSV := csvHeader + "2026-02,Eating out,4.50\n"
		wantJSON := `{
  "months": [
    {
      "month": "2026-02",
      "categories": [
        {
          "category": "Eating out",
          "amount": "4.50"
        }
      ],
      "total": "4.50"
    }
  ],
  "skipped": []
}
`
		checkOutput(t, "text", rep.WriteText, wantText)
		checkOutput(t, "csv", rep.WriteCSV, wantCSV)
		checkOutput(t, "json", rep.WriteJSON, wantJSON)
	})

	t.Run("two active months beside a zero-only month do not include its category in All months", func(t *testing.T) {
		rep := build(t, header+
			"2026-01-01,City Buses,0.00\n"+
			"2026-02-02,Corner Cafe,-4.50\n"+
			"2026-03-02,Greenway Grocers,-10.00\n", rules)
		wantText := "Spending report\n" +
			"\n2026-02\n" + amountLine("Eating out", "4.50") + amountLine("Total", "4.50") +
			"\n2026-03\n" + amountLine("Groceries", "10.00") + amountLine("Total", "10.00") +
			"\nAll months\n" + amountLine("Groceries", "10.00") + amountLine("Eating out", "4.50") + amountLine("Total", "14.50")
		wantCSV := csvHeader +
			"2026-02,Eating out,4.50\n" +
			"2026-03,Groceries,10.00\n"
		checkOutput(t, "text", rep.WriteText, wantText)
		checkOutput(t, "csv", rep.WriteCSV, wantCSV)
	})
}

func TestReportKeepsZeroCategoryWithOtherActivity(t *testing.T) {
	t.Run("zero row before spending in another category", func(t *testing.T) {
		rep := build(t, header+
			"2026-01-01,City Buses,0.00\n"+
			"2026-01-02,Corner Cafe,-4.50\n", rules)
		checkOutput(t, "csv", rep.WriteCSV, csvHeader+
			"2026-01,Eating out,4.50\n"+
			"2026-01,Travel,0.00\n")
	})

	t.Run("zero row after a refund in another category", func(t *testing.T) {
		rep := build(t, header+
			"2026-01-01,Greenway Grocers,6.00\n"+
			"2026-01-02,City Buses,0.00\n", rules)
		checkOutput(t, "csv", rep.WriteCSV, csvHeader+
			"2026-01,Travel,0.00\n"+
			"2026-01,Groceries,-6.00\n")
	})
}

func TestReportKeepsZeroTotalWithNonZeroRows(t *testing.T) {
	t.Run("full refund in same category", func(t *testing.T) {
		rep := build(t, header+
			"2026-01-01,Greenway Grocers,-6.00\n"+
			"2026-01-09,Greenway Grocers,6.00\n", rules)
		checkOutput(t, "text", rep.WriteText, "Spending report\n\n2026-01\n"+
			amountLine("Groceries", "0.00")+
			amountLine("Total", "0.00"))
		checkOutput(t, "csv", rep.WriteCSV, csvHeader+"2026-01,Groceries,0.00\n")
	})

	t.Run("categories that cancel out", func(t *testing.T) {
		rep := build(t, header+
			"2026-01-01,Greenway Grocers,4.50\n"+
			"2026-01-02,Corner Cafe,-4.50\n", rules)
		checkOutput(t, "text", rep.WriteText, "Spending report\n\n2026-01\n"+
			amountLine("Eating out", "4.50")+
			amountLine("Groceries", "-4.50")+
			amountLine("Total", "0.00"))
		checkOutput(t, "csv", rep.WriteCSV, csvHeader+
			"2026-01,Eating out,4.50\n"+
			"2026-01,Groceries,-4.50\n")
	})
}
