package category_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/lioneljmorrison/spend-report/internal/category"
	"github.com/lioneljmorrison/spend-report/internal/export"
)

const header = "Match,Category\n"

func read(t *testing.T, input string) category.Rules {
	t.Helper()
	rules, err := category.Read(strings.NewReader(input))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	return rules
}

// refused reads input, which must give an error and no rules.
func refused(t *testing.T, input io.Reader) error {
	t.Helper()
	rules, err := category.Read(input)
	if err == nil {
		t.Fatalf("no error; got %+v", rules)
	}
	if rules != nil {
		t.Errorf("with an error, got %+v, want nil", rules)
	}
	return err
}

func open(t *testing.T, sample, name string) *os.File {
	t.Helper()
	f, err := os.Open(filepath.Join("..", "..", "samples", sample, name))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

// Every transaction of a sample gets the category its rules file gives it.
func TestCategoryOfSampleTransactions(t *testing.T) {
	tests := []struct {
		name string
		want []string
	}{
		{"one-month", []string{"Groceries", "Eating out", "Groceries", "Travel", "Other", "Income"}},
		{"refunds", []string{"Home", "Groceries", "Groceries", "Home", "Groceries", "Home"}},
		{"bad-rows", []string{"Groceries", "Eating out"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rules, err := category.Read(open(t, tt.name, "categories.csv"))
			if err != nil {
				t.Fatalf("reading the rules: %v", err)
			}
			txs, _, err := export.Read(open(t, tt.name, "export.csv"))
			if err != nil {
				t.Fatalf("reading the export: %v", err)
			}
			var got []string
			for _, tx := range txs {
				got = append(got, rules.Category(tx.Description))
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("categories:\n got %q\nwant %q", got, tt.want)
			}
		})
	}
}

func TestCategoryMatches(t *testing.T) {
	tests := []struct {
		name, rules, description, want string
	}{
		{"whole description", "corner cafe,Eating out\n", "Corner Cafe", "Eating out"},
		{"at the start", "corner,Eating out\n", "Corner Cafe", "Eating out"},
		{"at the end", "cafe,Eating out\n", "Corner Cafe", "Eating out"},
		{"inside a word", "bus,Travel\n", "Omnibus Tours", "Travel"},
		{"upper case in the rule", "CAFE,Eating out\n", "corner cafe", "Eating out"},
		{"upper case in the description", "cafe,Eating out\n", "CORNER CAFE", "Eating out"},
		{"upper case of other letters in the rule", "CAF\u00c9,Eating out\n", "Caf\u00e9 Riverside", "Eating out"},
		{"upper case of other letters in the description", "caf\u00e9,Eating out\n", "CAF\u00c9 RIVERSIDE", "Eating out"},
		{"spaces in a quoted match", "\" bus \",Travel\n", "City Bus 12", "Travel"},
		{"category as written", "cafe,eating OUT\n", "Corner Cafe", "eating OUT"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := read(t, header+tt.rules).Category(tt.description); got != tt.want {
				t.Errorf("category of %q is %q, want %q", tt.description, got, tt.want)
			}
		})
	}
}

func TestCategoryFirstRuleWins(t *testing.T) {
	tests := []struct {
		name, rules, want string
	}{
		{"shorter match first", "cafe,Eating out\ncorner cafe,Treats\n", "Eating out"},
		{"longer match first", "corner cafe,Treats\ncafe,Eating out\n", "Treats"},
		{"first in the file is later in the description", "cafe,Eating out\ncorner,Treats\n", "Eating out"},
		{"same match twice", "cafe,Eating out\ncafe,Treats\n", "Eating out"},
		{"same match in another case", "CAFE,Treats\ncafe,Eating out\n", "Treats"},
		{"rules before it do not match", "buses,Travel\npayroll,Income\ncafe,Eating out\n", "Eating out"},
		{"rule that names Other", "corner,Other\ncafe,Eating out\n", "Other"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := read(t, header+tt.rules).Category("Corner Cafe"); got != tt.want {
				t.Errorf("category is %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCategoryOther(t *testing.T) {
	tests := []struct {
		name, rules, description string
	}{
		{"no rules", "", "Corner Cafe"},
		{"no rule matches", "cafe,Eating out\nbuses,Travel\n", "Harbour Books"},
		{"empty description", "cafe,Eating out\n", ""},
		{"description is part of the match", "corner cafe,Eating out\n", "Cafe"},
		{"words of the match are apart", "corner cafe,Eating out\n", "Corner Street Cafe"},
		{"spaces in a quoted match", "\" bus \",Travel\n", "City Buses"},
		{"point is not a pattern", "c.fe,Eating out\n", "Corner Cafe"},
		{"star is not a pattern", "corner*,Eating out\n", "Corner Cafe"},
		{"category is not a match", "cafe,Books\n", "Harbour Books"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := read(t, header+tt.rules).Category(tt.description); got != "Other" {
				t.Errorf("category of %q is %q, want Other", tt.description, got)
			}
		})
	}

	t.Run("nil rules", func(t *testing.T) {
		var rules category.Rules
		if got := rules.Category("Corner Cafe"); got != category.Other {
			t.Errorf("category is %q, want %q", got, category.Other)
		}
	})
}

func TestReadRules(t *testing.T) {
	two := category.Rules{{"greenway", "Groceries"}, {"cafe", "Eating out"}}
	tests := []struct {
		name, input string
		want        category.Rules
	}{
		{"LF", header + "greenway,Groceries\ncafe,Eating out\n", two},
		{"none at the end", header + "greenway,Groceries\ncafe,Eating out", two},
		{"CRLF", "Match,Category\r\ngreenway,Groceries\r\ncafe,Eating out\r\n", two},
		{"blank lines", header + "\ngreenway,Groceries\n  \n\r\ncafe,Eating out\n\n", two},
		{"spaces around", header + "  greenway , Groceries\ncafe  ,  Eating out  \n", two},
		{"quotes and spaces in the header", " \"Match\" , Category \ngreenway,Groceries\ncafe,Eating out\n", two},
		{"header only", header, nil},
		{"header only, no line ending", "Match,Category", nil},
		{"comma in quotes", header + "\"Lamp & Co, Riverside\",\"Home, garden\"\n", category.Rules{{"Lamp & Co, Riverside", "Home, garden"}}},
		{"doubled quotes", header + "\"the \"\"corner\"\"\",Eating out\n", category.Rules{{`the "corner"`, "Eating out"}}},
		{"spaces in a quoted match", header + "\" Bus \",Travel\n", category.Rules{{" Bus ", "Travel"}}},
		{"same match twice", header + "cafe,Treats\ncafe,Eating out\n", category.Rules{{"cafe", "Treats"}, {"cafe", "Eating out"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := read(t, tt.input); !slices.Equal(got, tt.want) {
				t.Errorf("rules:\n got %+v\nwant %+v", got, tt.want)
			}
		})
	}
}

// One bad row refuses the file: leaving the rule out would put transactions
// in the wrong category.
func TestReadRefusesBadRow(t *testing.T) {
	tests := []struct {
		name, row, reason string
	}{
		{"one column", "buses", "expected 2 columns, found 1"},
		{"extra column", "buses,Travel,2", "expected 2 columns, found 3"},
		{"comma at the end", "buses,Travel,", "expected 2 columns, found 3"},
		{"extra carriage return", "\r\r", "expected 2 columns, found 1"},
		{"empty match", ",Travel", "empty match"},
		{"empty match in quotes", `"",Travel`, "empty match"},
		{"only spaces in the match", `"  ",Travel`, "empty match"},
		{"empty category", "buses,", "empty category"},
		{"only spaces in the category", `buses,"  "`, "empty category"},
		{"quote never closed", `"buses,Travel`, "bad quoting"},
		{"text after the closing quote", `"city" buses,Travel`, "bad quoting"},
		{"quoting before columns", `"city" buses`, "bad quoting"},
		{"columns before empty match", ",,", "expected 2 columns, found 3"},
		{"match before category", ",", "empty match"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := header + "greenway,Groceries\n" + tt.row + "\ncafe,Eating out\n"
			err := refused(t, strings.NewReader(input))
			if want := "line 3: " + tt.reason; !strings.Contains(err.Error(), want) {
				t.Errorf("error is %q, want it to say %q", err, want)
			}
		})
	}
}

func TestReadNamesLineOfFirstBadRow(t *testing.T) {
	tests := []struct {
		name, rows, want string
	}{
		{"two bad rows", "cafe,Eating out\nbuses\n,Travel\n", "line 3: expected 2 columns, found 1"},
		{"after blank lines", "\n  \nbuses,\n", "line 4: empty category"},
		{"after a line break in quotes", "\"lamp\nriverside\",Home\n,Travel\n", "line 4: empty match"},
		{"last line with no line ending", "cafe,Eating out\nbuses", "line 3: expected 2 columns, found 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := refused(t, strings.NewReader(header+tt.rows))
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error is %q, want it to say %q", err, tt.want)
			}
		})
	}
}

func TestReadRefusesFileWithoutHeader(t *testing.T) {
	row := "greenway,Groceries\n"
	tests := []struct {
		name, input string
	}{
		{"empty", ""},
		{"only a blank line", "\n"},
		{"starts with a rule", row + row},
		{"blank line before the header", "\n" + header + row},
		{"column missing", "Match\n" + row},
		{"extra column", "Match,Category,Note\n" + row},
		{"other order", "Category,Match\n" + row},
		{"broken quoting", "\"Match,Category\n" + row},
		{"another file", "Date,Description,Amount\n2026-01-02,Corner Cafe,-4.50\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			refused(t, strings.NewReader(tt.input))
		})
	}
}

func TestReadReportsFailedRead(t *testing.T) {
	broken := errors.New("disk unplugged")
	tests := []struct {
		name, before string
	}{
		{"at the start", ""},
		{"after the header", header},
		{"between rules", header + "greenway,Groceries\n"},
		{"inside a category", header + "greenway,Groceries\ncafe,Eat"},
		{"after a bad row", header + "buses\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := refused(t, io.MultiReader(strings.NewReader(tt.before), iotest.ErrReader(broken)))
			if !errors.Is(err, broken) {
				t.Errorf("error is %v, want one that wraps %q", err, broken)
			}
		})
	}
}
