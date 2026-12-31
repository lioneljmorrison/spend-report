package categories_test

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/lioneljmorrison/spend-report/internal/categories"
)

func TestReadRulesSamples(t *testing.T) {
	tests := []struct {
		sample string
		want   []categories.Rule
	}{
		{"one-month", []categories.Rule{
			{Match: "greenway", Category: "Groceries"},
			{Match: "cafe", Category: "Eating out"},
			{Match: "buses", Category: "Travel"},
			{Match: "payroll", Category: "Income"},
		}},
		{"refunds", []categories.Rule{
			{Match: "Lamp & Co, Riverside", Category: "Home"},
			{Match: "greenway", Category: "Groceries"},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.sample, func(t *testing.T) {
			f, err := os.Open(filepath.Join("..", "..", "samples", tt.sample, "categories.csv"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			got, err := categories.ReadRules(f)
			if err != nil {
				t.Fatalf("ReadRules: %v", err)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("rules = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestReadRulesSkipsHeader(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []categories.Rule
	}{
		{"header only", "Match,Category\n", nil},
		{"header and one rule", "Match,Category\ngreenway,Groceries\n", []categories.Rule{{Match: "greenway", Category: "Groceries"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := categories.ReadRules(strings.NewReader(tt.in))
			if err != nil {
				t.Fatalf("ReadRules: %v", err)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("rules = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestReadRulesReportsFailingReader(t *testing.T) {
	cut := fmt.Errorf("connection cut: %w", io.EOF)
	tests := []struct {
		name   string
		before string
		err    error
	}{
		{"at the start", "", errors.New("disk gone")},
		{"after the header", "Match,Category\n", errors.New("disk gone")},
		{"after a rule", "Match,Category\ngreenway,Groceries\n", errors.New("disk gone")},
		{"after a last rule with no newline", "Match,Category\ngreenway,Groceries", cut},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := io.MultiReader(strings.NewReader(tt.before), iotest.ErrReader(tt.err))
			got, err := categories.ReadRules(r)
			if err == nil {
				t.Errorf("ReadRules hid the failure and returned %+v", got)
			}
		})
	}
}
