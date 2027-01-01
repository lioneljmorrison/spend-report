package export_test

import (
	"encoding/csv"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/lioneljmorrison/spend-report/export"
)

// csvError returns the text encoding/csv gives for the first broken record.
func csvError(t *testing.T, input string) string {
	t.Helper()
	cr := csv.NewReader(strings.NewReader(input))
	cr.TrimLeadingSpace = true
	cr.FieldsPerRecord = -1
	for {
		_, err := cr.Read()
		if err == io.EOF {
			t.Fatal("encoding/csv reads every record without error")
		}
		if err != nil {
			return err.Error()
		}
	}
}

func TestReadSkipsBrokenQuotingInDataRows(t *testing.T) {
	broken := errors.New("disk unplugged")
	tests := []struct {
		name    string
		input   string
		want    []export.Transaction
		line    int
		wantErr bool
		failure error
	}{
		{
			name:  "bare quote between rows",
			input: header + "2026-05-02,Corner Cafe,-3.20\n2026-05-03,Boo\"ks,-2.00\n2026-05-04,City Buses,-2.00\n",
			want: []export.Transaction{
				transaction(2026, time.May, 2, "Corner Cafe", -320),
				transaction(2026, time.May, 4, "City Buses", -200),
			},
			line: 3,
		},
		{
			name:  "stray text after a closing quote in the last row",
			input: header + "2026-05-02,Corner Cafe,-3.20\n2026-05-03,\"Books\"x,-2.00",
			want: []export.Transaction{
				transaction(2026, time.May, 2, "Corner Cafe", -320),
			},
			line: 3,
		},
		{
			name:  "quote that never closes",
			input: header + "2026-05-02,Corner Cafe,-3.20\n2026-05-03,\"Books,-2.00\n2026-05-04,City Buses,-2.00\n2026-05-05,Market,-1.00\n",
			want: []export.Transaction{
				transaction(2026, time.May, 2, "Corner Cafe", -320),
			},
			line: 3,
		},
		{
			name:  "record that ends on a later line",
			input: header + "2026-05-02,Corner Cafe,-3.20\n2026-05-03,\"Harbor\nMarket\"x,-5.00\n2026-05-04,City Buses,-2.00\n",
			want: []export.Transaction{
				transaction(2026, time.May, 2, "Corner Cafe", -320),
				transaction(2026, time.May, 4, "City Buses", -200),
			},
			line: 3,
		},
		{
			name:  "quote that never closes in the first row",
			input: header + "2026-05-02,\"Corner Cafe,-3.20\n2026-05-03,City Buses,-2.00\n",
			line:  2,
		},
		{
			name:    "broken header quoting",
			input:   "Date,Descrip\"tion,Amount\n2026-05-02,Books,-3.25\n",
			wantErr: true,
		},
		{
			name:    "input fails inside a quote that never closes",
			input:   header + "2026-05-02,Corner Cafe,-3.20\n2026-05-03,\"Books,",
			failure: broken,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var r io.Reader = strings.NewReader(tt.input)
			if tt.failure != nil {
				r = io.MultiReader(r, iotest.ErrReader(tt.failure))
			}
			got, skipped, err := export.Read(r)
			switch {
			case tt.failure != nil:
				if !errors.Is(err, tt.failure) {
					t.Fatalf("Read error = %v, want %v", err, tt.failure)
				}
			case tt.wantErr:
				if err == nil {
					t.Fatal("Read succeeded with a broken header")
				}
			default:
				if err != nil {
					t.Fatalf("Read: %v", err)
				}
				checkTransactions(t, got, tt.want)
				checkSkipped(t, skipped, []export.Skipped{{Line: tt.line, Reason: csvError(t, tt.input)}})
			}
		})
	}
}

// csvSkipped returns the rows encoding/csv cannot read, as Read should report them.
func csvSkipped(t *testing.T, input string) []export.Skipped {
	t.Helper()
	cr := csv.NewReader(strings.NewReader(input))
	cr.TrimLeadingSpace = true
	cr.FieldsPerRecord = -1
	var skipped []export.Skipped
	for {
		_, err := cr.Read()
		if err == io.EOF {
			return skipped
		}
		if err == nil {
			continue
		}
		var pe *csv.ParseError
		if !errors.As(err, &pe) {
			t.Fatal(err)
		}
		skipped = append(skipped, export.Skipped{Line: pe.StartLine, Reason: err.Error()})
	}
}

func TestReadReportsEveryBrokenRowInOrder(t *testing.T) {
	input := header +
		"2026-05-02,Corner Cafe,-3.20\n" +
		"2026-05-03,Boo\"ks,-2.00\n" +
		"2026/05/04,Market,-1.00\n" +
		"2026-05-05,\"Books\"x,-2.00\n" +
		"2026-05-06,City Buses,-2.00\n"
	quoting := csvSkipped(t, input)
	if len(quoting) != 2 {
		t.Fatalf("encoding/csv reports %d broken records, want 2", len(quoting))
	}
	got, skipped, err := export.Read(strings.NewReader(input))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	checkTransactions(t, got, []export.Transaction{
		transaction(2026, time.May, 2, "Corner Cafe", -320),
		transaction(2026, time.May, 6, "City Buses", -200),
	})
	checkSkipped(t, skipped, []export.Skipped{
		quoting[0],
		{Line: 4, Reason: "bad date \"2026/05/04\""},
		quoting[1],
	})
}
