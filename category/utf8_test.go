package category

import (
	"slices"
	"strings"
	"testing"
)

func TestReadRulesRequiresUTF8(t *testing.T) {
	invalid := []struct {
		name  string
		input string
	}{
		{"latin-1 in category", "Match,Category\ntile,Caf\xe9\n"},
		{"invalid byte in category", "Match,Category\ntile,Home\xff\n"},
		{"invalid byte in match", "Match,Category\n\xfftile,Home\n"},
		{"lone continuation byte", "Match,Category\ntile,Home\x80\n"},
		{"truncated sequence at end", "Match,Category\ntile,Home\xe2\x82"},
		{"invalid byte in later rule", "Match,Category\ntile,Home\npayroll,Inc\xe9ome\n"},
		{"invalid byte in quoted category", "Match,Category\ntile,\"Home\nShop\xff\"\n"},
		{"invalid byte in header", "Match,Cat\xe9gory\ntile,Home\n"},
		{"invalid byte in extra data column", "Match,Category\ntile,Home,\xff\n"},
		{"invalid byte in short data row", "Match,Category\n\xfftile\n"},
		{"invalid byte in extra header column", "Match,Category,\xff\ntile,Home\n"},
	}
	for _, c := range invalid {
		t.Run(c.name, func(t *testing.T) {
			rules, err := ReadRules(strings.NewReader(c.input))
			if err == nil {
				t.Fatalf("ReadRules(%q) = %+v, nil error; want an error", c.input, rules)
			}
			if !strings.Contains(err.Error(), "invalid UTF-8") {
				t.Errorf("ReadRules(%q) error = %v, want it to contain %q", c.input, err, "invalid UTF-8")
			}
		})
	}

	got, err := ReadRules(strings.NewReader("Match,Category\ncafé,Café\nトウキョウ,東京\nαθήνα,Ελλάδα\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := []Rule{
		{Match: "café", Category: "Café"},
		{Match: "トウキョウ", Category: "東京"},
		{Match: "αθήνα", Category: "Ελλάδα"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got rules %+v, want %+v", got, want)
	}
}
