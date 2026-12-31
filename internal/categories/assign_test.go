package categories_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/lioneljmorrison/spend-report/internal/categories"
	"github.com/lioneljmorrison/spend-report/internal/export"
)

// assignCase gives one transaction with description desc the category that rules assign it.
type assignCase struct {
	name  string
	rules []categories.Rule
	desc  string
	want  string
}

func checkAssignCases(t *testing.T, tests []assignCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx := []export.Transaction{{Description: tt.desc}}
			categories.Assign(tt.rules, tx)
			if tx[0].Category != tt.want {
				t.Errorf("category of %q = %q, want %q", tt.desc, tx[0].Category, tt.want)
			}
		})
	}
}

func openSample(t *testing.T, sample, name string) *os.File {
	t.Helper()
	f, err := os.Open(filepath.Join("..", "..", "samples", sample, name))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func TestAssignSamples(t *testing.T) {
	tests := []struct {
		sample string
		want   []string
	}{
		{"one-month", []string{"Groceries", "Eating out", "Groceries", "Travel", "Other", "Income"}},
		{"refunds", []string{"Home", "Groceries", "Groceries", "Home", "Groceries", "Home"}},
	}
	for _, tt := range tests {
		t.Run(tt.sample, func(t *testing.T) {
			rules, err := categories.ReadRules(openSample(t, tt.sample, "categories.csv"))
			if err != nil {
				t.Fatalf("ReadRules: %v", err)
			}
			tx, err := export.Read(openSample(t, tt.sample, "export.csv"))
			if err != nil {
				t.Fatalf("Read: %v", err)
			}
			categories.Assign(rules, tx)
			if len(tx) != len(tt.want) {
				t.Fatalf("got %d transactions, want %d", len(tx), len(tt.want))
			}
			for i, got := range tx {
				if got.Category != tt.want[i] {
					t.Errorf("transaction %d (%q): category = %q, want %q", i, got.Description, got.Category, tt.want[i])
				}
			}
		})
	}
}

func TestAssignFirstRuleWins(t *testing.T) {
	checkAssignCases(t, []assignCase{
		{"earlier rule wins", []categories.Rule{{Match: "cafe", Category: "Eating out"}, {Match: "corner", Category: "Pubs"}}, "Corner Cafe", "Eating out"},
		{"earlier rule wins in the other order", []categories.Rule{{Match: "corner", Category: "Pubs"}, {Match: "cafe", Category: "Eating out"}}, "Corner Cafe", "Pubs"},
		{"later rule used when earlier does not match", []categories.Rule{{Match: "buses", Category: "Travel"}, {Match: "cafe", Category: "Eating out"}}, "Corner Cafe", "Eating out"},
	})
}

func TestAssignIgnoresCase(t *testing.T) {
	checkAssignCases(t, []assignCase{
		{"upper case rule, lower case description", []categories.Rule{{Match: "GREENWAY", Category: "Groceries"}}, "greenway grocers", "Groceries"},
		{"lower case rule, upper case description", []categories.Rule{{Match: "cafe", Category: "Eating out"}}, "CORNER CAFE", "Eating out"},
		{"mixed case on both sides", []categories.Rule{{Match: "GrEeNwAy", Category: "Groceries"}}, "Greenway Grocers", "Groceries"},
	})
}

func TestAssignMatchesAnywhere(t *testing.T) {
	checkAssignCases(t, []assignCase{
		{"at the start", []categories.Rule{{Match: "Lamp", Category: "Home"}}, "Lamp & Co, Riverside", "Home"},
		{"in the middle", []categories.Rule{{Match: "& Co", Category: "Home"}}, "Lamp & Co, Riverside", "Home"},
		{"at the end", []categories.Rule{{Match: "Riverside", Category: "Home"}}, "Lamp & Co, Riverside", "Home"},
		{"the whole description", []categories.Rule{{Match: "Corner Cafe", Category: "Eating out"}}, "Corner Cafe", "Eating out"},
	})
}

func TestAssignOther(t *testing.T) {
	checkAssignCases(t, []assignCase{
		{"no rules", nil, "Harbour Books", "Other"},
		{"no rule matches", []categories.Rule{{Match: "greenway", Category: "Groceries"}}, "Harbour Books", "Other"},
		{"only part of a match", []categories.Rule{{Match: "greenway grocers", Category: "Groceries"}}, "Greenway Shop", "Other"},
	})
}

func TestAssignReplacesOldCategory(t *testing.T) {
	tx := []export.Transaction{
		{Description: "Corner Cafe", Category: "Groceries"},
		{Description: "Harbour Books", Category: "Travel"},
	}
	categories.Assign([]categories.Rule{{Match: "cafe", Category: "Eating out"}}, tx)
	want := []string{"Eating out", "Other"}
	for i, got := range tx {
		if got.Category != want[i] {
			t.Errorf("transaction %d (%q): category = %q, want %q", i, got.Description, got.Category, want[i])
		}
	}
}
