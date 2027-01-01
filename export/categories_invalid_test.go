package export_test

import (
	"strings"
	"testing"

	"github.com/lioneljmorrison/spend-report/export"
)

func TestRulesCategoryOfInvalidUTF8Distinct(t *testing.T) {
	tests := []struct {
		name        string
		rules       export.Rules
		description string
		want        string
	}{
		{"later rule wins for f6", export.Rules{{"B\xe4r", "Early"}, {"B\xf6r", "Later"}}, "Shop B\xf6r", "Later"},
		{"later rule wins for e4", export.Rules{{"B\xf6r", "Early"}, {"B\xe4r", "Later"}}, "Shop B\xe4r", "Later"},
		{"different invalid byte is Other", export.Rules{{"B\xe4r", "Groceries"}}, "B\xf6r", "Other"},
		{"identical invalid byte matches ignoring case", export.Rules{{"b\xe4r", "Exact"}}, "XB\xe4RY", "Exact"},
		{"match is a single invalid byte", export.Rules{{"\xe4", "Early"}, {"\xf6", "Later"}}, "a\xf6b", "Later"},
		{"invalid ff is not a valid replacement character", export.Rules{{"B\uFFFDr", "ValidReplacement"}, {"B\xffr", "InvalidFF"}}, "B\xffr", "InvalidFF"},
		{"valid replacement character matches itself", export.Rules{{"B\xffr", "InvalidFF"}, {"B\uFFFDr", "ValidReplacement"}}, "b\uFFFDR", "ValidReplacement"},
		{"invalid byte at start of match", export.Rules{{"\xe4MARK", "Early"}, {"\xf6MARK", "Later"}}, "pay \xf6mark now", "Later"},
		{"invalid byte at end of match", export.Rules{{"MARK\xe4", "Early"}, {"MARK\xf6", "Later"}}, "mark\xf6 shop", "Later"},
		{"invalid byte at end of description", export.Rules{{"End\xe4", "Early"}, {"End\xf6", "Later"}}, "End\xf6", "Later"},
		{"consecutive invalid bytes in different order", export.Rules{{"B\xe4\xf6r", "Pair"}, {"B\xf6\xe4r", "Swapped"}}, "B\xf6\xe4r", "Swapped"},
		{"identical consecutive invalid bytes match", export.Rules{{"b\xff\xfer", "Pair"}}, "B\xff\xfeR", "Pair"},
		{"invalid byte before accented letter", export.Rules{{"B\xe4\u00e9", "Early"}, {"B\xf6\u00e9", "Later"}}, "b\xf6\u00c9", "Later"},
		{"different continuation bytes", export.Rules{{"B\x80r", "Early"}, {"B\x81r", "Later"}}, "B\x81r", "Later"},
		{"different invalid byte count is Other", export.Rules{{"B\xe4\xb8r", "TwoBytes"}, {"B\xf6r", "WrongByte"}}, "B\xe4r", "Other"},
		{"identical incomplete sequence matches ignoring case", export.Rules{{"b\xe4\xb8r", "TwoBytes"}}, "B\xe4\xb8R", "TwoBytes"},
		{"invalid c4 is not a valid capital A diaeresis", export.Rules{{"B\u00c4r", "Valid"}, {"B\xc4r", "Invalid"}}, "B\xc4r", "Invalid"},
		{"valid A diaeresis matches itself ignoring case", export.Rules{{"B\xc4r", "Invalid"}, {"B\u00c4r", "Valid"}}, "B\u00e4r", "Valid"},
		{"Greek sigma variants with an invalid byte", export.Rules{{"\u039f\u03a3\xe4", "Early"}, {"\u039f\u03a3\xf6", "Later"}}, "\u03bf\u03c2\xf6 MARKET", "Later"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.rules.CategoryOf(tt.description); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCategoryOfInvalidUTF8FromCSV(t *testing.T) {
	rules, err := export.ReadRules(strings.NewReader(
		"Match,Category\n" +
			"B\xe4r,Early\n" +
			"\"B\xf6r\",Correct\n"))
	if err != nil {
		t.Fatal(err)
	}
	checkRules(t, rules, export.Rules{{"B\xe4r", "Early"}, {"B\xf6r", "Correct"}})

	transactions, err := export.Read(strings.NewReader(
		"Date,Description,Amount\n" +
			"2026-04-01,\"Shop B\xf6r\",-1.00\n" +
			"2026-04-02,Shop B\xe4r,-2.00\n" +
			"2026-04-03,Shop B\xfer,-3.00\n"))
	if err != nil {
		t.Fatal(err)
	}
	wantDescriptions := []string{"Shop B\xf6r", "Shop B\xe4r", "Shop B\xfer"}
	if len(transactions) != len(wantDescriptions) {
		t.Fatalf("got %d transactions, want %d: %+v", len(transactions), len(wantDescriptions), transactions)
	}
	for i, want := range wantDescriptions {
		if transactions[i].Description != want {
			t.Errorf("transaction %d: got description %q, want %q", i, transactions[i].Description, want)
		}
	}
	got := make([]string, 0, len(transactions))
	for _, tx := range transactions {
		got = append(got, rules.CategoryOf(tx.Description))
	}
	checkCategories(t, got, []string{"Correct", "Early", "Other"})
}
