package spending_test

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lioneljmorrison/spend-report/internal/category"
	"github.com/lioneljmorrison/spend-report/internal/export"
	"github.com/lioneljmorrison/spend-report/internal/spending"
)

// rules are the rules of most tests. A description that none of them matches,
// such as Harbour Books, is in Other.
var rules = category.Rules{
	{Match: "greenway", Category: "Groceries"},
	{Match: "cafe", Category: "Eating out"},
	{Match: "buses", Category: "Travel"},
	{Match: "lamp", Category: "Home"},
	{Match: "payroll", Category: category.Income},
}

func tx(year int, month time.Month, day int, description string, cents int64) export.Transaction {
	return export.Transaction{
		Date:        time.Date(year, month, day, 0, 0, 0, 0, time.UTC),
		Description: description,
		Amount:      cents,
	}
}

// lines writes each month as one line: the month, its total, then its
// categories in order, with all amounts in cents.
func lines(months []spending.Month) []string {
	var out []string
	for _, m := range months {
		line := fmt.Sprintf("%s total %v", m.Month, m.Total)
		for _, c := range m.Categories {
			line += fmt.Sprintf("; %s %v", c.Name, c.Amount)
		}
		out = append(out, line)
	}
	return out
}

// check adds up txs and compares every month that comes back.
func check(t *testing.T, txs []export.Transaction, rules category.Rules, want []string) []spending.Month {
	t.Helper()
	months := spending.ByMonth(txs, rules)
	if got := lines(months); !slices.Equal(got, want) {
		t.Fatalf("months:\n got %q\nwant %q", got, want)
	}
	return months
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

// The samples' files, read and added up, give the amounts and the order of
// the samples' reports.
func TestByMonthSamples(t *testing.T) {
	tests := []struct {
		name string
		want []string
	}{
		{"one-month", []string{
			"2026-01 total 12525; Groceries 8525; Travel 2000; Other 1550; Eating out 450",
		}},
		{"refunds", []string{
			"2026-01 total 3750; Groceries 1875; Home 1875",
			"2026-02 total 10210; Home 6000; Groceries 4210",
			"2026-03 total -5001; Groceries 999; Home -6000",
		}},
		{"bad-rows", []string{
			"2026-04 total 1525; Groceries 1200; Eating out 325",
		}},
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
			check(t, txs, rules, tt.want)
		})
	}
}

func TestByMonthOrdersMonths(t *testing.T) {
	tests := []struct {
		name string
		txs  []export.Transaction
		want []string
	}{
		{"newest first in the export", []export.Transaction{
			tx(2026, 3, 1, "Corner Cafe", -300),
			tx(2026, 2, 1, "Corner Cafe", -200),
			tx(2026, 1, 1, "Corner Cafe", -100),
		}, []string{
			"2026-01 total 100; Eating out 100",
			"2026-02 total 200; Eating out 200",
			"2026-03 total 300; Eating out 300",
		}},
		{"year before month", []export.Transaction{
			tx(2026, 10, 1, "Corner Cafe", -400),
			tx(2026, 2, 1, "Corner Cafe", -300),
			tx(2025, 12, 1, "Corner Cafe", -200),
			tx(2025, 9, 1, "Corner Cafe", -100),
		}, []string{
			"2025-09 total 100; Eating out 100",
			"2025-12 total 200; Eating out 200",
			"2026-02 total 300; Eating out 300",
			"2026-10 total 400; Eating out 400",
		}},
		{"same month of two years", []export.Transaction{
			tx(2026, 1, 5, "Corner Cafe", -200),
			tx(2025, 1, 5, "Corner Cafe", -100),
		}, []string{
			"2025-01 total 100; Eating out 100",
			"2026-01 total 200; Eating out 200",
		}},
		{"first and last days", []export.Transaction{
			tx(2026, 1, 1, "Corner Cafe", -1),
			tx(2026, 1, 31, "Corner Cafe", -20),
			tx(2026, 2, 1, "Corner Cafe", -300),
			tx(2026, 2, 28, "Corner Cafe", -4000),
		}, []string{
			"2026-01 total 21; Eating out 21",
			"2026-02 total 4300; Eating out 4300",
		}},
		{"months mixed in the export", []export.Transaction{
			tx(2026, 2, 1, "Corner Cafe", -1),
			tx(2026, 1, 9, "Corner Cafe", -20),
			tx(2026, 2, 8, "Corner Cafe", -300),
			tx(2026, 1, 2, "Corner Cafe", -4000),
		}, []string{
			"2026-01 total 4020; Eating out 4020",
			"2026-02 total 301; Eating out 301",
		}},
		{"month between with nothing", []export.Transaction{
			tx(2026, 3, 1, "Corner Cafe", -300),
			tx(2026, 1, 1, "Corner Cafe", -100),
		}, []string{
			"2026-01 total 100; Eating out 100",
			"2026-03 total 300; Eating out 300",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			check(t, tt.txs, rules, tt.want)
		})
	}
}

func TestByMonthOrdersCategories(t *testing.T) {
	tests := []struct {
		name string
		txs  []export.Transaction
		want string
	}{
		{"largest first", []export.Transaction{
			tx(2026, 1, 1, "Corner Cafe", -900),
			tx(2026, 1, 2, "City Buses", -10000),
			tx(2026, 1, 3, "Greenway Grocers", -2000),
		}, "2026-01 total 12900; Travel 10000; Groceries 2000; Eating out 900"},
		{"by the sum, not one transaction", []export.Transaction{
			tx(2026, 1, 1, "City Buses", -500),
			tx(2026, 1, 2, "Corner Cafe", -300),
			tx(2026, 1, 3, "Corner Cafe", -300),
		}, "2026-01 total 1100; Eating out 600; Travel 500"},
		{"equal amounts by name", []export.Transaction{
			tx(2026, 1, 1, "City Buses", -500),
			tx(2026, 1, 2, "Harbour Books", -500),
			tx(2026, 1, 3, "Corner Cafe", -500),
			tx(2026, 1, 4, "Greenway Grocers", -700),
		}, "2026-01 total 2200; Groceries 700; Eating out 500; Other 500; Travel 500"},
		{"zero and below come last", []export.Transaction{
			tx(2026, 1, 1, "City Buses", 9000),
			tx(2026, 1, 2, "Corner Cafe", 100),
			tx(2026, 1, 3, "Greenway Grocers", 0),
			tx(2026, 1, 4, "Harbour Books", -1),
		}, "2026-01 total -9099; Other 1; Groceries 0; Eating out -100; Travel -9000"},
		{"equal amounts below zero by name", []export.Transaction{
			tx(2026, 1, 1, "City Buses", 250),
			tx(2026, 1, 2, "Corner Cafe", 250),
		}, "2026-01 total -500; Eating out -250; Travel -250"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			check(t, tt.txs, rules, []string{tt.want})
		})
	}
}

// The order never depends on chance: many equal amounts give the same order
// every time.
func TestByMonthGivesSameOrderEveryTime(t *testing.T) {
	names := []string{"Art", "Books", "Clothes", "Dentist", "Eating out", "Fuel", "Garden", "Home", "Internet", "Jewellery", "Kitchen", "Laundry"}
	var many category.Rules
	var txs []export.Transaction
	january, february := "2026-01 total 1200", "2026-02 total 1200"
	for _, name := range names {
		many = append(many, category.Rule{Match: name, Category: name})
		txs = append(txs, tx(2026, 2, 1, name, -100), tx(2026, 1, 1, name, -100))
		january += "; " + name + " 100"
		february += "; " + name + " 100"
	}
	slices.Reverse(txs)
	for range 20 {
		check(t, txs, many, []string{january, february})
	}
}

// Equal amounts are ordered by their names as Go strings, so capitals come
// before small letters: Zebra comes before apple, and Banana before Eating Out.
func TestByMonthEqualAmountsCompareNamesAsStrings(t *testing.T) {
	named := category.Rules{
		{Match: "apple", Category: "apple"},
		{Match: "banana", Category: "Banana"},
		{Match: "zebra", Category: "Zebra"},
		{Match: "pie", Category: "Eating Out"},
		{Match: "cafe", Category: "Eating out"},
	}
	txs := []export.Transaction{
		tx(2026, 1, 1, "Apple Shop", -500),
		tx(2026, 1, 2, "Zebra Shop", -500),
		tx(2026, 1, 3, "Banana Shop", -500),
		tx(2026, 1, 4, "Pie Shop", -500),
		tx(2026, 1, 5, "Corner Cafe", -500),
	}
	want := []string{"2026-01 total 2500; Banana 500; Eating Out 500; Eating out 500; Zebra 500; apple 500"}
	check(t, txs, named, want)
	slices.Reverse(txs)
	check(t, txs, named, want)
}

func TestByMonthRefunds(t *testing.T) {
	tests := []struct {
		name string
		txs  []export.Transaction
		want []string
	}{
		{"part of a purchase", []export.Transaction{
			tx(2026, 1, 1, "Lamp & Co", -6000),
			tx(2026, 1, 9, "Lamp & Co", 1500),
		}, []string{"2026-01 total 4500; Home 4500"}},
		{"before the purchase in the export", []export.Transaction{
			tx(2026, 1, 9, "Lamp & Co", 1500),
			tx(2026, 1, 1, "Lamp & Co", -6000),
		}, []string{"2026-01 total 4500; Home 4500"}},
		{"category down to zero", []export.Transaction{
			tx(2026, 1, 1, "Lamp & Co", -6000),
			tx(2026, 1, 2, "Corner Cafe", -450),
			tx(2026, 1, 9, "Lamp & Co", 6000),
		}, []string{"2026-01 total 450; Eating out 450; Home 0"}},
		{"whole month down to zero", []export.Transaction{
			tx(2026, 1, 1, "Lamp & Co", -6000),
			tx(2026, 1, 9, "Lamp & Co", 6000),
		}, []string{"2026-01 total 0; Home 0"}},
		{"categories that cancel out", []export.Transaction{
			tx(2026, 1, 1, "Lamp & Co", 450),
			tx(2026, 1, 2, "Corner Cafe", -450),
		}, []string{"2026-01 total 0; Eating out 450; Home -450"}},
		{"in a later month", []export.Transaction{
			tx(2026, 1, 31, "Lamp & Co", -6000),
			tx(2026, 2, 1, "Lamp & Co", 6000),
		}, []string{"2026-01 total 6000; Home 6000", "2026-02 total -6000; Home -6000"}},
		{"no rule matches", []export.Transaction{
			tx(2026, 1, 1, "Harbour Books", 700),
		}, []string{"2026-01 total -700; Other -700"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			check(t, tt.txs, rules, tt.want)
		})
	}
}

func TestByMonthLeavesOutIncome(t *testing.T) {
	tests := []struct {
		name string
		txs  []export.Transaction
		want []string
	}{
		{"in a month with spending", []export.Transaction{
			tx(2026, 1, 28, "Acme Payroll", 210000),
			tx(2026, 1, 5, "Corner Cafe", -450),
		}, []string{"2026-01 total 450; Eating out 450"}},
		{"negative amount", []export.Transaction{
			tx(2026, 1, 28, "Acme Payroll", -5000),
			tx(2026, 1, 5, "Corner Cafe", -450),
		}, []string{"2026-01 total 450; Eating out 450"}},
		{"month with nothing else", []export.Transaction{
			tx(2026, 1, 5, "Corner Cafe", -450),
			tx(2026, 2, 28, "Acme Payroll", 210000),
			tx(2026, 3, 28, "Acme Payroll", -5000),
		}, []string{"2026-01 total 450; Eating out 450"}},
		{"only in the description", []export.Transaction{
			tx(2026, 1, 28, "Income", -5000),
		}, []string{"2026-01 total 5000; Other 5000"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			check(t, tt.txs, rules, tt.want)
		})
	}
}

// An amount of 0.00 is neither spending nor a refund: it lists its category
// in a month that has one of those, and does not keep a month by itself.
func TestByMonthZeroAmounts(t *testing.T) {
	tests := []struct {
		name string
		txs  []export.Transaction
		want []string
	}{
		{"before spending in another category", []export.Transaction{
			tx(2026, 1, 1, "City Buses", 0),
			tx(2026, 1, 2, "Corner Cafe", -450),
		}, []string{"2026-01 total 450; Eating out 450; Travel 0"}},
		{"after a refund in another category", []export.Transaction{
			tx(2026, 1, 1, "Lamp & Co", 6000),
			tx(2026, 1, 2, "City Buses", 0),
		}, []string{"2026-01 total -6000; Travel 0; Home -6000"}},
		{"nothing else in the month", []export.Transaction{
			tx(2026, 1, 1, "City Buses", 0),
			tx(2026, 1, 2, "Corner Cafe", 0),
			tx(2026, 2, 2, "Corner Cafe", -450),
		}, []string{"2026-02 total 450; Eating out 450"}},
		{"only income beside it", []export.Transaction{
			tx(2026, 1, 1, "City Buses", 0),
			tx(2026, 1, 28, "Acme Payroll", 210000),
			tx(2026, 2, 2, "Corner Cafe", -450),
		}, []string{"2026-02 total 450; Eating out 450"}},
		{"income of zero is not listed", []export.Transaction{
			tx(2026, 1, 28, "Acme Payroll", 0),
			tx(2026, 1, 2, "Corner Cafe", -450),
		}, []string{"2026-01 total 450; Eating out 450"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			check(t, tt.txs, rules, tt.want)
		})
	}
}

func TestByMonthNothingToReport(t *testing.T) {
	tests := []struct {
		name string
		txs  []export.Transaction
	}{
		{"nil", nil},
		{"empty", []export.Transaction{}},
		{"only income", []export.Transaction{tx(2026, 1, 28, "Acme Payroll", 210000)}},
		{"only zero", []export.Transaction{tx(2026, 1, 1, "Corner Cafe", 0)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			check(t, tt.txs, rules, nil)
		})
	}
}

func TestByMonthNilRules(t *testing.T) {
	txs := []export.Transaction{
		tx(2026, 1, 5, "Corner Cafe", -450),
		tx(2026, 1, 28, "Acme Payroll", 100),
	}
	check(t, txs, nil, []string{"2026-01 total 350; Other 350"})
}

// A category's name is what the rules say, down to its spaces and case.
func TestByMonthKeepsCategoryNamesAsWritten(t *testing.T) {
	tests := []struct {
		name          string
		first, second string // the categories of the two rules
		want          string
	}{
		{"same name in two rules", "Home", "Home", "2026-01 total 300; Home 300"},
		{"another case", "home", "Home", "2026-01 total 300; home 200; Home 100"},
		{"spaces around", " Home ", "Home", "2026-01 total 300;  Home  200; Home 100"},
		{"only a tab", "\t", "Home", "2026-01 total 300; \t 200; Home 100"},
		{"income in another case", "income", "Home", "2026-01 total 300; income 200; Home 100"},
		{"longer than income", "Income tax", "Home", "2026-01 total 300; Income tax 200; Home 100"},
		{"a rule that names Other", "Other", "Home", "2026-01 total 300; Other 200; Home 100"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			named := category.Rules{
				{Match: "cafe", Category: tt.first},
				{Match: "buses", Category: tt.second},
			}
			txs := []export.Transaction{
				tx(2026, 1, 1, "City Buses", -100),
				tx(2026, 1, 2, "Corner Cafe", -200),
			}
			check(t, txs, named, []string{tt.want})
		})
	}
}

// Every amount an export can hold is added up exactly, however large the sum.
func TestByMonthExactAmounts(t *testing.T) {
	tests := []struct {
		name string
		txs  []export.Transaction
		want string
	}{
		{"past 2^53", []export.Transaction{
			tx(2026, 1, 1, "Corner Cafe", -9007199254740993),
			tx(2026, 1, 2, "Corner Cafe", -2),
		}, "2026-01 total 9007199254740995; Eating out 9007199254740995"},
		{"smallest amount", []export.Transaction{
			tx(2026, 1, 1, "Corner Cafe", math.MinInt64),
		}, "2026-01 total 9223372036854775808; Eating out 9223372036854775808"},
		{"category past an int64", []export.Transaction{
			tx(2026, 1, 1, "Corner Cafe", math.MinInt64),
			tx(2026, 1, 2, "Corner Cafe", math.MinInt64),
		}, "2026-01 total 18446744073709551616; Eating out 18446744073709551616"},
		{"only the total past an int64", []export.Transaction{
			tx(2026, 1, 1, "Corner Cafe", -math.MaxInt64),
			tx(2026, 1, 2, "City Buses", -1),
		}, "2026-01 total 9223372036854775808; Eating out 9223372036854775807; Travel 1"},
		{"refunds past an int64", []export.Transaction{
			tx(2026, 1, 1, "Corner Cafe", math.MaxInt64),
			tx(2026, 1, 2, "Corner Cafe", math.MaxInt64),
		}, "2026-01 total -18446744073709551614; Eating out -18446744073709551614"},
		{"past an int64 and back", []export.Transaction{
			tx(2026, 1, 1, "Corner Cafe", math.MinInt64),
			tx(2026, 1, 2, "Corner Cafe", math.MinInt64),
			tx(2026, 1, 3, "Corner Cafe", math.MaxInt64),
			tx(2026, 1, 4, "Corner Cafe", math.MaxInt64),
		}, "2026-01 total 2; Eating out 2"},
		{"order of amounts far apart", []export.Transaction{
			tx(2026, 1, 1, "Corner Cafe", math.MaxInt64),
			tx(2026, 1, 2, "City Buses", math.MinInt64),
		}, "2026-01 total 1; Travel 9223372036854775808; Eating out -9223372036854775807"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			check(t, tt.txs, rules, []string{tt.want})
		})
	}
}

func TestByMonthLeavesItsInputAlone(t *testing.T) {
	txs := []export.Transaction{
		tx(2026, 2, 1, "City Buses", -100),
		tx(2026, 1, 9, "Corner Cafe", 200),
		tx(2026, 1, 2, "Acme Payroll", 300),
	}
	used := slices.Clone(rules)
	txsBefore := slices.Clone(txs)
	check(t, txs, used, []string{"2026-01 total -200; Eating out -200", "2026-02 total 100; Travel 100"})
	if !slices.Equal(txs, txsBefore) {
		t.Errorf("transactions are now %+v, want %+v", txs, txsBefore)
	}
	if !slices.Equal(used, rules) {
		t.Errorf("rules are now %+v, want %+v", used, rules)
	}
}

// A caller can change one amount, for example to add months up, without
// changing another.
func TestByMonthAmountsAreSeparate(t *testing.T) {
	txs := []export.Transaction{
		tx(2026, 1, 1, "Corner Cafe", -100),
		tx(2026, 2, 1, "Corner Cafe", -100),
	}
	want := []string{"2026-01 total 100; Eating out 100", "2026-02 total 100; Eating out 100"}

	t.Run("total", func(t *testing.T) {
		months := check(t, txs, rules, want)
		months[0].Total.SetInt64(7)
		changed := []string{strings.Replace(want[0], "total 100", "total 7", 1), want[1]}
		if got := lines(months); !slices.Equal(got, changed) {
			t.Errorf("after changing one total:\n got %q\nwant %q", got, changed)
		}
	})
	t.Run("category", func(t *testing.T) {
		months := check(t, txs, rules, want)
		months[0].Categories[0].Amount.SetInt64(7)
		changed := []string{strings.Replace(want[0], "out 100", "out 7", 1), want[1]}
		if got := lines(months); !slices.Equal(got, changed) {
			t.Errorf("after changing one category:\n got %q\nwant %q", got, changed)
		}
	})
}
