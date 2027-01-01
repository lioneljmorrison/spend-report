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
			transactions, _, err := export.Read(exportFile)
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

func TestCategoryDistinctInvalidBytesDoNotMatch(t *testing.T) {
	tests := []struct {
		name        string
		rules       string
		description string
	}{
		{"inside a word", "m\xFCller,Work\n", "M\xF6ller"},
		{"nothing but the byte", "\xFC,Work\n", "\xF6"},
		{"only the second byte differs", "\xFC\xF6,Work\n", "\xFC\xE9"},
		{"cut off characters", "\xE2\x82,Work\n", "\xE2\x84"},
		{"upper and lower case in another encoding", "m\xDCller,Work\n", "m\xFCller"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkCategory(t, tt.rules, tt.description, "Other")
		})
	}
}

func TestCategoryInvalidByteIsNotACharacter(t *testing.T) {
	tests := []struct {
		name        string
		rules       string
		description string
	}{
		{"replacement character in the rule", "caf\uFFFD,Eating out\n", "Caf\xE9"},
		{"replacement character in the description", "caf\xE9,Eating out\n", "Caf\uFFFD"},
		// é is C3 A9 and É is C3 89.
		{"first byte of a character", "caf\xC3,Eating out\n", "Café"},
		{"last byte of the character's other case", "\x89,Eating out\n", "Café"},
		// U+03BC is CE BC and U+00B5, which differs from it only by case, is C2 B5.
		{"first byte of the character's other case", "\xC2,Eating out\n", "\u03BC"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkCategory(t, tt.rules, tt.description, "Other")
		})
	}
}

func TestCategorySameInvalidByteMatches(t *testing.T) {
	tests := []struct {
		name        string
		rules       string
		description string
		want        string
	}{
		{"after a rule with another byte", "m\xFCller,Work\nm\xF6ller,Home\n", "M\xF6ller", "Home"},
		{"after a rule with a replacement character", "m\uFFFDller,Work\nm\xF6ller,Home\n", "M\xF6ller", "Home"},
		{"other letters in another case", "m\xFCller,Work\n", "Shop M\xFCLLER 12", "Work"},
		{"next to an accented letter in another case", "café m\xFCller,Eating out\n", "CAFÉ M\xFCLLER", "Eating out"},
		{"nothing but the byte", "\xFC,Work\n", "M\xFCller", "Work"},
		{"replacement character in both", "caf\uFFFD,Eating out\n", "CAF\uFFFD 12", "Eating out"},
		{"two bytes in a row", "m\xFC\xF6ller,Work\n", "Shop M\xFC\xF6LLER 12", "Work"},
		{"the same byte twice in a row", "m\xFC\xFCller,Work\n", "M\xFC\xFCller", "Work"},
		{"cut off character", "\xE2\x82,Work\n", "Shop \xE2\x82 12", "Work"},
		{"two bytes after a rule with another second byte", "\xFC\xE9,Work\n\xFC\xF6,Home\n", "\xFC\xF6", "Home"},
		{"two bytes after a rule with them in another order", "\xF6\xFC,Work\n\xFC\xF6,Home\n", "M\xFC\xF6ller", "Home"},
		{"two bytes inside a longer run", "\xF6\xE9,Work\n", "\xFC\xF6\xE9\xE8", "Work"},
		{"one byte inside a longer run", "\xF6,Work\n", "\xFC\xF6\xE9", "Work"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkCategory(t, tt.rules, tt.description, tt.want)
		})
	}
}

func TestCategoryIgnoresCaseBesideInvalidBytes(t *testing.T) {
	tests := []struct {
		name        string
		rules       string
		description string
		want        string
	}{
		// Σ has two lower case letters: σ, and ς at the end of a word.
		{"final sigma in the rule", "καφές \xFC,Work\nκαφές \xF6,Eating out\n", "ΚΑΦΈΣ \xF6", "Eating out"},
		{"final sigma in the description", "ΚΑΦΈΣ \xFC,Work\nΚΑΦΈΣ \xF6,Eating out\n", "καφές \xF6", "Eating out"},
		{"invalid byte only in the description", "καφές \xFC,Work\nκαφές,Eating out\n", "ΚΑΦΈΣ \xF6", "Eating out"},
		{"no invalid byte", "καφές,Eating out\n", "ΚΑΦΈΣ", "Eating out"},
		// U+212A, the Kelvin sign, has the lower case k but is not the upper case of k.
		{"Kelvin sign in the description", "10k \xFC,Work\n10k \xF6,Home\n", "10\u212A \xF6", "Home"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkCategory(t, tt.rules, tt.description, tt.want)
		})
	}
}

func TestCategoryInvalidBytesFromExport(t *testing.T) {
	rules, err := category.Read(strings.NewReader(header + "m\xFCller,Work\nm\xF6ller,Home\n"))
	if err != nil {
		t.Fatalf("category.Read: %v", err)
	}
	transactions, _, err := export.Read(strings.NewReader("Date,Description,Amount\n" +
		"2026-01-05,M\xF6ller,-4.50\n" +
		"2026-01-06,\"Shop M\xFCLLER, Riverside\",-3.00\n" +
		"2026-01-07,M\xE9ller,-2.00\n"))
	if err != nil {
		t.Fatalf("export.Read: %v", err)
	}
	want := []string{"Home", "Work", "Other"}
	if len(transactions) != len(want) {
		t.Fatalf("got %d transactions, want %d", len(transactions), len(want))
	}
	for i, tr := range transactions {
		if got := rules.Category(tr); got != want[i] {
			t.Errorf("transaction %d, %q: category %q, want %q", i, tr.Description, got, want[i])
		}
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
