package category

import "testing"

func TestFindIgnoresCaseOfLettersWithSeveralForms(t *testing.T) {
	cases := []struct {
		name        string
		match       string
		description string
	}{
		{"final sigma in match", "φούρνος", "ΦΟΎΡΝΟΣ"},
		{"final sigma in match, inside description", "φούρνος", "ΑΓΟΡΆ ΦΟΎΡΝΟΣ 114"},
		{"final sigma in description", "ΦΟΎΡΝΟΣ", "ο φούρνος της γωνίας"},
		{"theta symbol in match", "\u03d1έατρο", "ΘΈΑΤΡΟ"},
		{"theta symbol in description", "ΘΈΑΤΡΟ", "\u03d1έατρο"},
		{"long s in match", "wach\u017ftube", "WACHSTUBE 12"},
		{"long s in description", "WACHSTUBE", "Alte Wach\u017ftube"},
		{"micro sign in match", "\u00b5brew", "\u039cBREW BAR"},
		{"dotless i in match", "\u0131şık", "IŞIK MARKET"},
		{"dotless i in description", "IŞIK", "\u0131ş\u0131k market"},
		// Only lower case brings these together.
		{"dotted capital i in description", "istanbul", "\u0130STANBUL KART"},
		{"dotted capital i in match", "\u0130STANBUL", "istanbul kart"},
		{"ohm sign in description", "ω shop", "\u2126 SHOP"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rules := []Rule{{Match: c.match, Category: "Shop"}}
			if got := Find(rules, c.description); got != "Shop" {
				t.Errorf("Find(%q) with rule %q = %q, want %q", c.description, c.match, got, "Shop")
			}
		})
	}
}

func TestFindUsesFirstMatchingRuleWithFinalSigma(t *testing.T) {
	rules := []Rule{
		{Match: "φούρνος", Category: "Groceries"},
		{Match: "φούρν", Category: "Eating out"},
	}
	reversed := []Rule{rules[1], rules[0]}
	cases := []struct {
		name        string
		rules       []Rule
		description string
		want        string
	}{
		{"both match", rules, "ΦΟΎΡΝΟΣ", "Groceries"},
		{"both match, other order", reversed, "ΦΟΎΡΝΟΣ", "Eating out"},
		{"last letter differs", rules, "ΦΟΎΡΝΟΙ", "Eating out"},
		{"no rule matches", rules[:1], "ΦΟΎΡΝΟΙ", "Other"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Find(c.rules, c.description); got != c.want {
				t.Errorf("Find(%q) = %q, want %q", c.description, got, c.want)
			}
		})
	}
}

func TestFindKeepsAccentedLettersApart(t *testing.T) {
	cases := []struct {
		name        string
		rules       []Rule
		description string
		want        string
	}{
		{"accent only in match", []Rule{{Match: "café", Category: "Food"}}, "CAFE", "Other"},
		{"accent only in description", []Rule{{Match: "cafe", Category: "Food"}}, "CAFÉ", "Other"},
		{"different accents", []Rule{{Match: "café", Category: "Food"}}, "CAFÈ", "Other"},
		{"umlaut only in match", []Rule{{Match: "müller", Category: "Food"}}, "MULLER", "Other"},
		{"tilde only in description", []Rule{{Match: "pina", Category: "Food"}}, "PIÑA BAR", "Other"},
		{"greek accent only in match", []Rule{{Match: "φούρνος", Category: "Groceries"}}, "ΦΟΥΡΝΟΣ", "Other"},
		{"greek accent only in description", []Rule{{Match: "φουρνος", Category: "Groceries"}}, "ΦΟΎΡΝΟΣ", "Other"},
		{
			"earlier rule without the accent",
			[]Rule{{Match: "φουρνος", Category: "Eating out"}, {Match: "φούρνος", Category: "Groceries"}},
			"ΦΟΎΡΝΟΣ",
			"Groceries",
		},
		{
			"earlier rule with the accent",
			[]Rule{{Match: "φούρνος", Category: "Groceries"}, {Match: "φουρνος", Category: "Eating out"}},
			"ΦΟΥΡΝΟΣ",
			"Eating out",
		},
		{
			"earlier latin rule without the accent",
			[]Rule{{Match: "cafe", Category: "Eating out"}, {Match: "café", Category: "Food"}},
			"CAFÉ LUNA",
			"Food",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Find(c.rules, c.description); got != c.want {
				t.Errorf("Find(%q) = %q, want %q", c.description, got, c.want)
			}
		})
	}
}
