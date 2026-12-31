package category_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/lioneljmorrison/spend-report/bank"
	"github.com/lioneljmorrison/spend-report/category"
)

func TestReadRulesKeepsFileOrder(t *testing.T) {
	got := loadRules(t, "Match,Category\nzoo,Outings\n\"Lamp & Co, Riverside\",Home\ncafe,Eating out\nzoo,Travel\n")
	want := category.Rules{
		{Match: "zoo", Category: "Outings"},
		{Match: "Lamp & Co, Riverside", Category: "Home"},
		{Match: "cafe", Category: "Eating out"},
		{Match: "zoo", Category: "Travel"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("rules = %q, want %q", got, want)
	}
}

func TestCategoryMatchesAnywhereInAnyCase(t *testing.T) {
	tests := []struct {
		name        string
		rule        string
		description string
		want        string
	}{
		{"whole description", "greenway,Groceries", "greenway", "Groceries"},
		{"at the start", "greenway,Groceries", "greenway grocers 114", "Groceries"},
		{"in the middle", "greenway,Groceries", "the greenway grocers", "Groceries"},
		{"at the end", "cafe,Eating out", "corner cafe", "Eating out"},
		{"inside a word", "bus,Travel", "omnibuses", "Travel"},
		{"description in upper case", "cafe,Eating out", "CORNER CAFE", "Eating out"},
		{"rule in upper case", "CAFE,Eating out", "corner cafe", "Eating out"},
		{"both in mixed case", "cOrNeR,Eating out", "CoRnEr Cafe", "Eating out"},
		{"match with a comma", "\"Lamp & Co, Riverside\",Home", "LAMP & CO, RIVERSIDE 7", "Home"},
		{"match with punctuation", "shop.example (north),Home", "Shop.example (North) 12", "Home"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rules := loadRules(t, "Match,Category\n"+tt.rule+"\n")
			if got := rules.Category(bank.Transaction{Description: tt.description}); got != tt.want {
				t.Errorf("category of %q = %q, want %q", tt.description, got, tt.want)
			}
		})
	}
}

func TestCategoryUsesFirstMatchingRule(t *testing.T) {
	tests := []struct {
		name        string
		rules       string
		description string
		want        string
	}{
		{"shorter match first", "greenway,Groceries\ngreenway cafe,Eating out\n", "Greenway Cafe", "Groceries"},
		{"longer match first", "greenway cafe,Eating out\ngreenway,Groceries\n", "Greenway Cafe", "Eating out"},
		{"first rule matches later in the description", "cafe,Eating out\ngreenway,Groceries\n", "Greenway Cafe", "Eating out"},
		{"same match twice", "cafe,Eating out\ncafe,Travel\n", "Corner Cafe", "Eating out"},
		{"first rule does not match", "buses,Travel\ncafe,Eating out\ngreenway,Groceries\n", "Greenway Cafe", "Eating out"},
		{"only the last rule matches", "buses,Travel\ncafe,Eating out\ngreenway,Groceries\n", "Greenway Grocers", "Groceries"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rules := loadRules(t, "Match,Category\n"+tt.rules)
			if got := rules.Category(bank.Transaction{Description: tt.description}); got != tt.want {
				t.Errorf("category of %q = %q, want %q", tt.description, got, tt.want)
			}
		})
	}
}

func TestCategoryIsOtherWhenNoRuleMatches(t *testing.T) {
	tests := []struct {
		name        string
		rules       string
		description string
	}{
		{"unknown description", "cafe,Eating out\nbuses,Travel\n", "Harbour Books"},
		{"only part of the match appears", "greenway grocers,Groceries\n", "Greenway"},
		{"words of the match are apart", "greenway grocers,Groceries\n", "Greenway Town Grocers"},
		{"match is not a pattern", "shop.example,Home\n", "Shop-example"},
		{"description has the category name", "buses,Travel\n", "Travel Books"},
		{"description has the header text", "buses,Travel\n", "Match Day Tickets"},
		{"empty description", "buses,Travel\n", ""},
		{"no rules", "", "Corner Cafe"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rules := loadRules(t, "Match,Category\n"+tt.rules)
			if got := rules.Category(bank.Transaction{Description: tt.description}); got != "Other" {
				t.Errorf("category of %q = %q, want %q", tt.description, got, "Other")
			}
		})
	}
}

func TestReadRulesRejectsInvalidHeader(t *testing.T) {
	tests := []struct {
		name string
		data string
	}{
		{"empty file", ""},
		{"header missing before rules", "greenway,Groceries\ncafe,Eating out\n"},
		{"wrong first column name", "Text,Category\ngreenway,Groceries\n"},
		{"wrong second column name", "Match,Group\ngreenway,Groceries\n"},
		{"columns out of order", "Category,Match\nGroceries,greenway\n"},
		{"missing column", "Match\ngreenway\n"},
		{"extra column", "Match,Category,Notes\ngreenway,Groceries,weekly\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := category.ReadRules(writeRulesFile(t, tt.data)); err == nil {
				t.Fatal("accepted an invalid rules header")
			}
		})
	}
}

func TestReadRulesRejectsInvalidRows(t *testing.T) {
	tests := []struct {
		name string
		row  string
	}{
		{"too few columns", "cafe"},
		{"too many columns", "cafe,Eating out,extra"},
		{"comma in a match without quotes", "Lamp & Co, Riverside,Home"},
		{"unclosed quote", "cafe,\"Eating out"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := "Match,Category\ngreenway,Groceries\n" + tt.row + "\n"
			if _, err := category.ReadRules(writeRulesFile(t, data)); err == nil {
				t.Fatalf("accepted invalid row %q", tt.row)
			}
		})
	}
}

func TestReadRulesReturnsMissingFileError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.csv")
	if _, err := category.ReadRules(path); err == nil {
		t.Fatal("loaded a file that does not exist")
	}
}

func loadRules(t *testing.T, contents string) category.Rules {
	t.Helper()
	rules, err := category.ReadRules(writeRulesFile(t, contents))
	if err != nil {
		t.Fatal(err)
	}
	return rules
}

func writeRulesFile(t *testing.T, contents string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "categories.csv")
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}
