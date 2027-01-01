package export_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/lioneljmorrison/spend-report/export"
)

const ruleHeader = "Match,Category\n"

func checkRules(t *testing.T, got, want export.Rules) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d rules, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		g := got[i]
		if g.Match != w.Match || g.Category != w.Category {
			t.Errorf("rule %d: got %+v, want %+v", i, g, w)
		}
	}
}

func checkCategories(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d categories, want %d: %v", len(got), len(want), got)
	}
	for i, w := range want {
		if got[i] != w {
			t.Errorf("transaction %d: got category %q, want %q", i, got[i], w)
		}
	}
}

func TestReadRulesSamples(t *testing.T) {
	tests := []struct {
		sample string
		want   export.Rules
	}{
		{"one-month", export.Rules{
			{"greenway", "Groceries"},
			{"cafe", "Eating out"},
			{"buses", "Travel"},
			{"payroll", "Income"},
		}},
		{"refunds", export.Rules{
			{"Lamp & Co, Riverside", "Home"},
			{"greenway", "Groceries"},
		}},
		{"bad-rows", export.Rules{
			{"greenway", "Groceries"},
			{"cafe", "Eating out"},
			{"buses", "Travel"},
			{"payroll", "Income"},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.sample, func(t *testing.T) {
			f, err := os.Open(filepath.Join("..", "samples", tt.sample, "categories.csv"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			got, err := export.ReadRules(f)
			if err != nil {
				t.Fatal(err)
			}
			checkRules(t, got, tt.want)
		})
	}
}

func TestReadRulesHeaderOnly(t *testing.T) {
	got, err := export.ReadRules(strings.NewReader(ruleHeader))
	if err != nil {
		t.Fatal(err)
	}
	checkRules(t, got, nil)
	if c := got.CategoryOf("Greenway Grocers"); c != "Other" {
		t.Errorf("category with no rules: got %q, want Other", c)
	}
}

func TestReadRulesQuotesAndSpaces(t *testing.T) {
	in := ruleHeader +
		"  greenway  ,  Groceries  \n" +
		"  \"Lamp & Co, Riverside\" , Home \n" +
		"\"say \"\"hi\"\"\",Greeting\n"
	got, err := export.ReadRules(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	checkRules(t, got, export.Rules{
		{"greenway", "Groceries"},
		{"Lamp & Co, Riverside", "Home"},
		{`say "hi"`, "Greeting"},
	})
}

func TestReadRulesRefusesBadHeader(t *testing.T) {
	for _, headerLine := range []string{
		"Category,Match",
		"Match,Category,Extra",
		"Match",
		"Name,Category",
		"match,category",
	} {
		t.Run(headerLine, func(t *testing.T) {
			in := headerLine + "\ngreenway,Groceries\n"
			if got, err := export.ReadRules(strings.NewReader(in)); err == nil {
				t.Errorf("header %q: got %+v and no error, want an error", headerLine, got)
			}
		})
	}
}

func TestReadRulesRefusesMissingHeader(t *testing.T) {
	for _, in := range []string{"", "\n", "   \n"} {
		if got, err := export.ReadRules(strings.NewReader(in)); err == nil {
			t.Errorf("input %q: got %+v and no error, want an error", in, got)
		}
	}
}

func TestReadRulesRefusesWrongNumberOfColumns(t *testing.T) {
	for _, row := range []string{
		"greenway",
		"greenway,Groceries,Extra",
		"greenway,Groceries,Extra,More",
	} {
		in := ruleHeader + row + "\n"
		if got, err := export.ReadRules(strings.NewReader(in)); err == nil {
			t.Errorf("row %q: got %+v and no error, want an error", row, got)
		}
	}
}

func TestReadRulesReportsFailedReader(t *testing.T) {
	for _, before := range []string{
		"",
		ruleHeader,
		ruleHeader + "greenway,Groceries\n",
	} {
		r := io.MultiReader(strings.NewReader(before), iotest.ErrReader(errors.New("disk gone")))
		if got, err := export.ReadRules(r); err == nil {
			t.Errorf("reader failing after %q: got %+v and no error, want an error", before, got)
		}
	}
}

func TestRulesCategoryOfFirstMatchWins(t *testing.T) {
	tests := []struct {
		name        string
		rules       export.Rules
		description string
		want        string
	}{
		{"first of two overlapping", export.Rules{{"green", "Groceries"}, {"greenway", "Organic"}}, "Greenway Grocers", "Groceries"},
		{"reversed order", export.Rules{{"greenway", "Organic"}, {"green", "Groceries"}}, "Greenway Grocers", "Organic"},
		{"earlier non-match skipped", export.Rules{{"cafe", "Eating out"}, {"green", "Groceries"}, {"grocer", "Markets"}}, "Greenway Grocers", "Groceries"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.rules.CategoryOf(tt.description); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRulesCategoryOfCaseInsensitiveAnywhere(t *testing.T) {
	rules := export.Rules{
		{"GREENWAY", "Groceries"},
		{"cafe", "Eating out"},
		{"Pay", "Income"},
	}
	tests := []struct {
		description string
		want        string
	}{
		{"greenway market", "Groceries"},
		{"MY GREENWAY 114", "Groceries"},
		{"Corner CAFE", "Eating out"},
		{"Acme Payroll", "Income"},
		{"Harbour Books", "Other"},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			if got := rules.CategoryOf(tt.description); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRulesCategoryOfOther(t *testing.T) {
	for _, rules := range []export.Rules{nil, {}, {{"greenway", "Groceries"}}} {
		if got := rules.CategoryOf("Harbour Books"); got != "Other" {
			t.Errorf("rules %+v: got %q, want Other", rules, got)
		}
	}
}

func TestRulesCategoryOfSampleTransactions(t *testing.T) {
	tests := []struct {
		sample string
		want   []string
	}{
		{"one-month", []string{"Groceries", "Eating out", "Groceries", "Travel", "Other", "Income"}},
		{"refunds", []string{"Home", "Groceries", "Groceries", "Home", "Groceries", "Home"}},
	}
	for _, tt := range tests {
		t.Run(tt.sample, func(t *testing.T) {
			ef, err := os.Open(filepath.Join("..", "samples", tt.sample, "export.csv"))
			if err != nil {
				t.Fatal(err)
			}
			defer ef.Close()
			transactions, err := export.Read(ef)
			if err != nil {
				t.Fatal(err)
			}
			cf, err := os.Open(filepath.Join("..", "samples", tt.sample, "categories.csv"))
			if err != nil {
				t.Fatal(err)
			}
			defer cf.Close()
			rules, err := export.ReadRules(cf)
			if err != nil {
				t.Fatal(err)
			}
			got := make([]string, 0, len(transactions))
			for _, tx := range transactions {
				got = append(got, rules.CategoryOf(tx.Description))
			}
			checkCategories(t, got, tt.want)
		})
	}
}
