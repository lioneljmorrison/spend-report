package main

import "testing"

func TestSpendMatchesFinalSigmaInEitherCase(t *testing.T) {
	cases := []struct {
		name       string
		categories string
		export     string
		want       string
	}{
		{
			"match in lower case",
			"Match,Category\nφούρνος,Groceries\n",
			"Date,Description,Amount\n2026-01-03,ΦΟΎΡΝΟΣ,-5.00\n",
			"month,category,amount\n2026-01,Groceries,5.00\n",
		},
		{
			"match in upper case",
			"Match,Category\nΦΟΎΡΝΟΣ,Groceries\n",
			"Date,Description,Amount\n2026-01-03,ο φούρνος 114,-5.00\n",
			"month,category,amount\n2026-01,Groceries,5.00\n",
		},
		{
			"income is left out",
			"Match,Category\nμισθός,Income\nφούρνος,Groceries\n",
			"Date,Description,Amount\n2026-01-02,ΜΙΣΘΌΣ,900.00\n2026-01-03,ΦΟΎΡΝΟΣ,-5.00\n",
			"month,category,amount\n2026-01,Groceries,5.00\n",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			checkReport(t, c.want,
				"-categories", writeInput(t, "rules.csv", c.categories), "-format", "csv", writeInput(t, "bank.csv", c.export))
		})
	}
}
