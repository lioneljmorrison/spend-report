package categories_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lioneljmorrison/spend-report/internal/bankexport"
	"github.com/lioneljmorrison/spend-report/internal/categories"
)

func readRules(t *testing.T, input string) []categories.Rule {
	t.Helper()
	rules, err := categories.Read(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	return rules
}

func TestReadReturnsRulesInFileOrder(t *testing.T) {
	const input = "Match,Category\n" +
		"tram,Travel\n" +
		"\"Nori Books, West\",Reading\n" +
		"BAKERY,Eating out\n" +
		"tram,Work\n"

	got := readRules(t, input)
	want := []categories.Rule{
		{Match: "tram", Category: "Travel"},
		{Match: "Nori Books, West", Category: "Reading"},
		{Match: "BAKERY", Category: "Eating out"},
		{Match: "tram", Category: "Work"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Read returned %+v, want %+v", got, want)
	}
}

func TestReadHeaderOnlyPutsEverythingInOther(t *testing.T) {
	rules := readRules(t, "Match,Category\n")
	if len(rules) != 0 {
		t.Fatalf("Read returned %d rules for a header-only file: %+v", len(rules), rules)
	}
	if got := categories.Find(rules, "Map Shop"); got != "Other" {
		t.Errorf("Find returned %q with no rules, want %q", got, "Other")
	}
}

func TestReadRejectsInvalidHeader(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{"empty file", ""},
		{"rules without header", "tram,Travel\nbakery,Eating out\n"},
		{"different column name", "Match,Group\ntram,Travel\n"},
		{"reordered columns", "Category,Match\nTravel,tram\n"},
		{"missing column", "Match\ntram\n"},
		{"extra column", "Match,Category,Note\ntram,Travel,daily\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if rules, err := categories.Read(strings.NewReader(tt.input)); err == nil {
				t.Errorf("Read accepted an invalid header and returned %+v", rules)
			}
		})
	}
}

func TestReadRejectsInvalidRows(t *testing.T) {
	tests := []struct {
		name string
		row  string
	}{
		{"one column", "bakery"},
		{"three columns", "bakery,Eating out,extra"},
		{"unquoted comma in match", "Nori Books, West,Reading"},
		{"unclosed quote", "\"bakery,Eating out"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := "Match,Category\ntram,Travel\n" + tt.row + "\n"
			if rules, err := categories.Read(strings.NewReader(input)); err == nil {
				t.Errorf("Read accepted an invalid row and returned %+v", rules)
			}
		})
	}
}

func TestFindFirstRuleInFileWins(t *testing.T) {
	tests := []struct {
		name        string
		rules       string
		description string
		want        string
	}{
		{"shorter match first", "market,Shopping\nmarket cafe,Eating out\n", "Market Cafe", "Shopping"},
		{"longer match first", "market cafe,Eating out\nmarket,Shopping\n", "Market Cafe", "Eating out"},
		{"later rule when the first does not match", "market cafe,Eating out\nmarket,Shopping\n", "Market Hall", "Shopping"},
		{"file order over place in description", "market,Shopping\nstation,Travel\n", "Station Market", "Shopping"},
		{"same match twice", "tram,Travel\ntram,Work\n", "City Tram", "Travel"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rules := readRules(t, "Match,Category\n"+tt.rules)
			if got := categories.Find(rules, tt.description); got != tt.want {
				t.Errorf("Find(%q) = %q, want %q", tt.description, got, tt.want)
			}
		})
	}
}

func TestFindMatchesAnywhereInAnyCase(t *testing.T) {
	rules := []categories.Rule{
		{Match: "bakery", Category: "Eating out"},
		{Match: "TRAM", Category: "Travel"},
		{Match: "Nori Books", Category: "Reading"},
	}
	tests := []struct {
		name        string
		description string
		want        string
	}{
		{"whole description", "bakery", "Eating out"},
		{"at the start", "bakery 114", "Eating out"},
		{"in the middle", "The Bakery West", "Eating out"},
		{"at the end", "Lake Bakery", "Eating out"},
		{"inside a word", "Minibakeryshop", "Eating out"},
		{"lower case rule, upper case description", "LAKE BAKERY 7", "Eating out"},
		{"upper case rule, lower case description", "city tram", "Travel"},
		{"mixed case on both sides", "nORI bOOKS west", "Reading"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := categories.Find(rules, tt.description); got != tt.want {
				t.Errorf("Find(%q) = %q, want %q", tt.description, got, tt.want)
			}
		})
	}
}

func TestFindReturnsOtherWhenNoRuleMatches(t *testing.T) {
	if categories.Other != "Other" {
		t.Errorf("Other is %q, want %q", categories.Other, "Other")
	}
	rules := []categories.Rule{
		{Match: "bakery", Category: "Eating out"},
		{Match: "Nori Books", Category: "Reading"},
		{Match: "m.p", Category: "Maps"},
	}
	tests := []struct {
		name        string
		description string
	}{
		{"nothing in common", "Harbour Lights"},
		{"only part of a match", "Bake Sale"},
		{"words of a match apart", "Nori Used Books"},
		{"category name is not a match", "Reading Room"},
		{"match is not a pattern", "Map Shop"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := categories.Find(rules, tt.description); got != "Other" {
				t.Errorf("Find(%q) = %q, want %q", tt.description, got, "Other")
			}
		})
	}
}

func TestFindCategoriesOfSamples(t *testing.T) {
	tests := []struct {
		sample string
		want   []string
	}{
		{"one-month", []string{"Groceries", "Eating out", "Groceries", "Travel", "Other", "Income"}},
		{"bad-rows", []string{"Groceries", "Eating out"}},
		{"refunds", []string{"Home", "Groceries", "Groceries", "Home", "Groceries", "Home"}},
	}
	for _, tt := range tests {
		t.Run(tt.sample, func(t *testing.T) {
			dir := filepath.Join("..", "..", "samples", tt.sample)

			rulesFile, err := os.Open(filepath.Join(dir, "categories.csv"))
			if err != nil {
				t.Fatal(err)
			}
			defer rulesFile.Close()
			rules, err := categories.Read(rulesFile)
			if err != nil {
				t.Fatal(err)
			}

			exportFile, err := os.Open(filepath.Join(dir, "export.csv"))
			if err != nil {
				t.Fatal(err)
			}
			defer exportFile.Close()
			transactions, _, err := bankexport.Read(exportFile)
			if err != nil {
				t.Fatal(err)
			}

			var got []string
			for _, tx := range transactions {
				got = append(got, categories.Find(rules, tx.Description))
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("categories are %q, want %q", got, tt.want)
			}
		})
	}
}
