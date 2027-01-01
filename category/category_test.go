package category

import (
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/lioneljmorrison/spend-report/export"
)

func readRulesFile(t *testing.T, path string) []Rule {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rules, err := ReadRules(f)
	if err != nil {
		t.Fatalf("ReadRules(%s): %v", path, err)
	}
	return rules
}

func readTransactionsFile(t *testing.T, path string) []export.Transaction {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	transactions, _, err := export.Read(f)
	if err != nil {
		t.Fatalf("export.Read(%s): %v", path, err)
	}
	return transactions
}

func TestReadRulesKeepsEachRule(t *testing.T) {
	input := "Match,Category\ngreenway,Groceries\n\"Lamp & Co, Riverside\",Home\ncafe,Eating out\n"
	got, err := ReadRules(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	want := []Rule{
		{Match: "greenway", Category: "Groceries"},
		{Match: "Lamp & Co, Riverside", Category: "Home"},
		{Match: "cafe", Category: "Eating out"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got rules %+v, want %+v", got, want)
	}
}

type failingReader struct {
	data string
	err  error
}

func (r *failingReader) Read(p []byte) (int, error) {
	if r.data == "" {
		return 0, r.err
	}
	n := copy(p, r.data)
	r.data = r.data[n:]
	return n, nil
}

func TestReadRulesRejectsMalformedCSV(t *testing.T) {
	cases := []struct {
		name  string
		input string
	}{
		{"bare quote in header", "Ma\"tch,Category\n"},
		{"bare quote in rule", "Match,Category\ngreenway,Gro\"ceries\n"},
		{"bare quote in later rule", "Match,Category\ngreenway,Groceries\ncafe,Eat\"ing out\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rules, err := ReadRules(strings.NewReader(c.input))
			if err == nil {
				t.Errorf("ReadRules(%q) = %+v, nil error; want an error", c.input, rules)
			}
		})
	}
}

func TestReadRulesRejectsWrongHeader(t *testing.T) {
	cases := []struct {
		name  string
		input string
	}{
		{"columns reversed", "Category,Match\ngreenway,Groceries\n"},
		{"other names", "Shop,Category\ngreenway,Groceries\n"},
		{"lower case names", "match,category\ngreenway,Groceries\n"},
		{"one column", "Match\ngreenway\n"},
		{"three columns", "Match,Category,Amount\ngreenway,Groceries,-5\n"},
		{"second name other", "Match,Other\ngreenway,Groceries\n"},
		{"first name padded", " Match,Category\ngreenway,Groceries\n"},
		{"second name padded", "Match, Category\ngreenway,Groceries\n"},
		{"trailing space in name", "Match,Category \ngreenway,Groceries\n"},
		{"quoted names reversed", "\"Category\",\"Match\"\ngreenway,Groceries\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rules, err := ReadRules(strings.NewReader(c.input))
			if err == nil {
				t.Errorf("ReadRules(%q) = %+v, nil error; want an error", c.input, rules)
			}
		})
	}
}

func TestReadRulesAcceptsQuotedHeader(t *testing.T) {
	got, err := ReadRules(strings.NewReader("\"Match\",\"Category\"\ngreenway,Groceries\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := []Rule{{Match: "greenway", Category: "Groceries"}}
	if !slices.Equal(got, want) {
		t.Errorf("got rules %+v, want %+v", got, want)
	}
}

func TestReadRulesReturnsUnderlyingReadError(t *testing.T) {
	ioErr := errors.New("disk gone")
	cases := []struct {
		name   string
		reader io.Reader
	}{
		{"error before header", &failingReader{err: ioErr}},
		{"error after header", &failingReader{data: "Match,Category\n", err: ioErr}},
		{"error after a rule", &failingReader{data: "Match,Category\ngreenway,Groceries\n", err: ioErr}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := ReadRules(c.reader)
			if !errors.Is(err, ioErr) {
				t.Errorf("ReadRules error = %v, want %v", err, ioErr)
			}
		})
	}
}

func TestFindUsesFirstMatchingRule(t *testing.T) {
	rules := []Rule{
		{Match: "greenway", Category: "Groceries"},
		{Match: "grocers", Category: "Shopping"},
	}
	reversed := []Rule{rules[1], rules[0]}
	cases := []struct {
		description string
		rules       []Rule
		want        string
	}{
		{"Greenway Grocers", rules, "Groceries"},
		{"Greenway Grocers", reversed, "Shopping"},
		{"Best Grocers", rules, "Shopping"},
	}
	for _, c := range cases {
		if got := Find(c.rules, c.description); got != c.want {
			t.Errorf("Find(%q) = %q, want %q", c.description, got, c.want)
		}
	}
}

func TestFindMatchesAnywhereInDescription(t *testing.T) {
	rules := []Rule{{Match: "cafe", Category: "Eating out"}}
	cases := []struct {
		description string
		want        string
	}{
		{"Cafe", "Eating out"},
		{"Cafe Nero", "Eating out"},
		{"Corner Cafe", "Eating out"},
		{"The Cafe Nero Ltd", "Eating out"},
		{"Harbour Books", "Other"},
	}
	for _, c := range cases {
		if got := Find(rules, c.description); got != c.want {
			t.Errorf("Find(%q) = %q, want %q", c.description, got, c.want)
		}
	}
}

func TestFindIgnoresCase(t *testing.T) {
	cases := []struct {
		match       string
		description string
	}{
		{"greenway", "GREENWAY GROCERS 114"},
		{"greenway", "Greenway Grocers"},
		{"GREENWAY", "greenway grocers"},
		{"Lamp & Co, Riverside", "LAMP & CO, RIVERSIDE"},
	}
	for _, c := range cases {
		rules := []Rule{{Match: c.match, Category: "Shop"}}
		if got := Find(rules, c.description); got != "Shop" {
			t.Errorf("Find(%q) with rule %q = %q, want %q", c.description, c.match, got, "Shop")
		}
	}
}

func TestFindNoMatchIsOther(t *testing.T) {
	rules := []Rule{{Match: "greenway", Category: "Groceries"}}
	cases := []struct {
		name        string
		rules       []Rule
		description string
	}{
		{"no rule matches", rules, "Harbour Books"},
		{"part of a match", rules, "Green Way Grocers"},
		{"no rules", nil, "Greenway Grocers"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Find(c.rules, c.description); got != "Other" {
				t.Errorf("Find(%q) = %q, want %q", c.description, got, "Other")
			}
		})
	}
}

func TestFindSampleCategories(t *testing.T) {
	cases := []struct {
		name   string
		rules  string
		export string
		want   []string
	}{
		{"one month", "../samples/one-month/categories.csv", "../samples/one-month/export.csv", []string{"Groceries", "Eating out", "Groceries", "Travel", "Other", "Income"}},
		{"refunds", "../samples/refunds/categories.csv", "../samples/refunds/export.csv", []string{"Home", "Groceries", "Groceries", "Home", "Groceries", "Home"}},
		{"bad rows", "../samples/bad-rows/categories.csv", "../samples/bad-rows/export.csv", []string{"Groceries", "Eating out"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rules := readRulesFile(t, c.rules)
			transactions := readTransactionsFile(t, c.export)
			if len(transactions) != len(c.want) {
				t.Fatalf("got %d transactions, want %d", len(transactions), len(c.want))
			}
			for i, tx := range transactions {
				if got := Find(rules, tx.Description); got != c.want[i] {
					t.Errorf("Find(%q) = %q, want %q", tx.Description, got, c.want[i])
				}
			}
		})
	}
}
