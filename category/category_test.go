package category_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lioneljmorrison/spend-report/category"
	"github.com/lioneljmorrison/spend-report/export"
)

const header = "Match,Category\n"

// checkCategory reads the rules under a header and checks the category they
// give a transaction with the description.
func checkCategory(t *testing.T, rules, description, want string) {
	t.Helper()
	r, err := category.Read(strings.NewReader(header + rules))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if got := r.Category(export.Transaction{Description: description, Amount: -450}); got != want {
		t.Errorf("category of %q = %q, want %q", description, got, want)
	}
}

func TestCategorySamples(t *testing.T) {
	tests := []struct {
		sample string
		want   []string // in the order of the export
	}{
		{"one-month", []string{"Groceries", "Eating out", "Groceries", "Travel", "Other", "Income"}},
		{"refunds", []string{"Home", "Groceries", "Groceries", "Home", "Groceries", "Home"}},
	}
	for _, tt := range tests {
		t.Run(tt.sample, func(t *testing.T) {
			dir := filepath.Join("..", "samples", tt.sample)
			rulesFile, err := os.Open(filepath.Join(dir, "categories.csv"))
			if err != nil {
				t.Fatal(err)
			}
			defer rulesFile.Close()
			rules, err := category.Read(rulesFile)
			if err != nil {
				t.Fatalf("category.Read: %v", err)
			}

			exportFile, err := os.Open(filepath.Join(dir, "export.csv"))
			if err != nil {
				t.Fatal(err)
			}
			defer exportFile.Close()
			transactions, err := export.Read(exportFile)
			if err != nil {
				t.Fatalf("export.Read: %v", err)
			}

			if len(transactions) != len(tt.want) {
				t.Fatalf("got %d transactions, want %d", len(transactions), len(tt.want))
			}
			for i, tr := range transactions {
				if got := rules.Category(tr); got != tt.want[i] {
					t.Errorf("transaction %d, %q: category %q, want %q", i, tr.Description, got, tt.want[i])
				}
			}
		})
	}
}

func TestCategoryFirstMatchingRuleWins(t *testing.T) {
	tests := []struct {
		name        string
		rules       string
		description string
		want        string
	}{
		{"longer match first", "greenway cafe,Eating out\ngreenway,Groceries\n", "Greenway Cafe", "Eating out"},
		{"shorter match first", "greenway,Groceries\ngreenway cafe,Eating out\n", "Greenway Cafe", "Groceries"},
		{"first rule matches later in the description", "cafe,Eating out\ngreenway,Groceries\n", "Greenway Cafe", "Eating out"},
		{"same match twice", "cafe,Eating out\ncafe,Work\n", "Corner Cafe", "Eating out"},
		{"empty match alone", ",Misc\n", "Coffee", "Misc"},
		{"empty match first", ",Misc\ncafe,Eating out\n", "Corner Cafe", "Misc"},
		{"empty match after a rule that matches", "cafe,Eating out\n,Misc\n", "Corner Cafe", "Eating out"},
		{"empty match after a rule that does not match", "cafe,Eating out\n,Misc\n", "Harbour Books", "Misc"},
		{"empty category first", "cafe,\ncorner,Work\n", "Corner Cafe", ""},
		{"later rule has the same letter case", "CAFE,Eating out\nCafe,Work\n", "Corner Cafe", "Eating out"},
		{"only the last rule matches", "greenway,Groceries\nbuses,Travel\ncafe,Eating out", "Corner Cafe", "Eating out"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkCategory(t, tt.rules, tt.description, tt.want)
		})
	}
}

func TestCategoryMatchesAnywhereInAnyCase(t *testing.T) {
	tests := []struct {
		name        string
		rules       string
		description string
		want        string
	}{
		{"whole description", "corner cafe,Eating out\n", "Corner Cafe", "Eating out"},
		{"at the start", "corner,Eating out\n", "Corner Cafe 12", "Eating out"},
		{"at the end", "cafe 12,Eating out\n", "Corner Cafe 12", "Eating out"},
		{"inside a word", "way,Groceries\n", "Greenways Grocers", "Groceries"},
		{"upper case in the rule", "GREENWAY,Groceries\n", "greenway grocers", "Groceries"},
		{"upper case in the description", "greenway,Groceries\n", "GREENWAY GROCERS 114", "Groceries"},
		{"accented letter in the description", "café,Eating out\n", "CAFÉ DU PORT", "Eating out"},
		{"accented letter in the rule", "CAFÉ,Eating out\n", "Petit café", "Eating out"},
		{"comma and quotes in the rule", "\"The \"\"Old\"\" Mill, Riverside\",Home\n", `The "Old" Mill, Riverside 7`, "Home"},
		{"empty category", "cafe,\n", "Corner Cafe", ""},
		{"category as written", "cafe,eating OUT\n", "Corner Cafe", "eating OUT"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkCategory(t, tt.rules, tt.description, tt.want)
		})
	}
}

func TestCategoryOther(t *testing.T) {
	if category.Other != "Other" {
		t.Errorf("Other = %q, want %q", category.Other, "Other")
	}
	tests := []struct {
		name        string
		rules       string
		description string
	}{
		{"no rule matches", "greenway,Groceries\ncafe,Eating out\n", "Harbour Books"},
		{"no rules", "", "Corner Cafe"},
		{"header is not a rule", "cafe,Eating out\n", "Match Day Tickets"},
		{"only part of the match", "corner cafe,Eating out\n", "Cafe"},
		{"only the category's name", "buses,Travel\n", "Travel Agent"},
		{"match is not a pattern", "co.op,Groceries\n", "Coxop"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkCategory(t, tt.rules, tt.description, "Other")
		})
	}
}
