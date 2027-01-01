package main

import (
	"strings"
	"testing"
)

func TestSpendRefusesCategoryNamesThatAreNotUTF8(t *testing.T) {
	exportFile := writeInput(t, "bank.csv", goodExport)
	checkReport(t, `{
  "months": [
    {
      "month": "2026-06",
      "categories": [
        {
          "category": "Café",
          "amount": "7.05"
        }
      ],
      "total": "7.05"
    }
  ],
  "skipped": []
}
`,
		"-categories", writeInput(t, "rules.csv", "Match,Category\ntile,Café\npayroll,Income\n"), "-format", "json", exportFile)

	cases := []struct {
		name  string
		rules string
	}{
		{"latin-1 category", "Match,Category\ntile,Caf\xe9\npayroll,Income\n"},
		{"invalid byte in category", "Match,Category\ntile,Home\xff\npayroll,Income\n"},
		{"invalid byte in match", "Match,Category\n\xfftile,Home\npayroll,Income\n"},
	}
	for _, c := range cases {
		for _, format := range []string{"text", "csv", "json"} {
			t.Run(c.name+" as "+format, func(t *testing.T) {
				categories := writeInput(t, "rules.csv", c.rules)
				stdout, stderr, status := runSpend(t, "-categories", categories, "-format", format, exportFile)
				if status != 1 {
					t.Errorf("exited with status %d, want 1; stderr: %s", status, stderr)
				}
				if stdout != "" {
					t.Errorf("printed on standard output:\n%s\nwant nothing", stdout)
				}
				if !strings.HasPrefix(stderr, "spend: ") || !strings.Contains(stderr, "invalid UTF-8") {
					t.Errorf("standard error is %q, want a message starting with %q and containing %q", stderr, "spend: ", "invalid UTF-8")
				}
			})
		}
	}
}
