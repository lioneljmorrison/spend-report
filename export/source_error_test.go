package export

import (
	"bufio"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"
)

func TestReadReturnsSourceErrorOnce(t *testing.T) {
	header := "Date,Description,Amount\n2026-02-02,Shop,-2\n"
	wrappedParseErr := fmt.Errorf("export source: %w", &csv.ParseError{
		StartLine: 42, Line: 42, Column: 1, Err: csv.ErrBareQuote,
	})
	cases := []struct {
		name       string
		data       string
		zeroReads  int
		err        error
		persistent bool
	}{
		{"buffer full after a row", header, 0, bufio.ErrBufferFull, false},
		{"buffer full forever after a row", header, 0, bufio.ErrBufferFull, true},
		{"buffer full before the header", "", 0, bufio.ErrBufferFull, true},
		{"zero-byte reads before buffer full", header, 2, bufio.ErrBufferFull, false},
		{"other error after a row", header, 0, errors.New("disk gone"), false},
		{"wrapped parse error forever after a row", header, 0, wrappedParseErr, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := &failingSource{
				data:       strings.NewReader(c.data),
				zeroReads:  c.zeroReads,
				err:        c.err,
				persistent: c.persistent,
			}
			err := readWithin(t, src)
			if !errors.Is(err, c.err) {
				t.Errorf("Read returned %v, want %v", err, c.err)
			}
			if src.readsAfterErr != 0 {
				t.Errorf("source was read %d times after its error, want none", src.readsAfterErr)
			}
		})
	}
}

func TestSpacedQuoteReaderDeliversSourceErrorOnce(t *testing.T) {
	wrappedParseErr := fmt.Errorf("export source: %w", &csv.ParseError{
		StartLine: 7, Line: 7, Column: 1, Err: csv.ErrBareQuote,
	})
	header := "Date,Description,Amount\n"
	cases := []struct {
		name       string
		data       string
		zeroReads  int
		err        error
		persistent bool
	}{
		{"buffer full after a row", header, 0, bufio.ErrBufferFull, false},
		{"buffer full forever after a row", header, 0, bufio.ErrBufferFull, true},
		{"buffer full before any data", "", 0, bufio.ErrBufferFull, true},
		{"zero-byte reads before buffer full", header, 2, bufio.ErrBufferFull, false},
		{"other error after a row", header, 0, errors.New("disk gone"), false},
		{"wrapped parse error forever after a row", header, 0, wrappedParseErr, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := &failingSource{
				data:       strings.NewReader(c.data),
				zeroReads:  c.zeroReads,
				err:        c.err,
				persistent: c.persistent,
			}
			r := &spacedQuoteReader{src: src, fieldStart: true}
			buf := make([]byte, 64)
			var got error
			for i := 0; i < 1000 && got == nil; i++ {
				_, got = r.Read(buf)
			}
			if !errors.Is(got, c.err) {
				t.Fatalf("Read returned %v, want %v", got, c.err)
			}
			for i := 0; i < 2; i++ {
				if n, err := r.Read(buf); n != 0 || err != io.EOF {
					t.Fatalf("Read after the source error returned %d, %v, want 0, io.EOF", n, err)
				}
			}
			if src.readsAfterErr != 0 {
				t.Errorf("source was read %d times after its error, want none", src.readsAfterErr)
			}
		})
	}
}

// readWithin runs Read on r and fails the test if it does not return soon, so
// a build that keeps replaying the source error fails instead of hanging.
func readWithin(t *testing.T, r io.Reader) error {
	t.Helper()
	done := make(chan error, 1)
	go func() {
		_, _, err := Read(r)
		done <- err
	}()
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("Read did not return within 5s")
		return nil
	}
}

// failingSource yields data, then err once. Reads after err return io.EOF, or
// err again when persistent is set, and are counted in readsAfterErr. Before
// the data it returns zeroReads reads with no bytes and no error.
type failingSource struct {
	data          io.Reader
	zeroReads     int
	err           error
	persistent    bool
	failed        bool
	readsAfterErr int
}

func (s *failingSource) Read(p []byte) (int, error) {
	if s.failed {
		s.readsAfterErr++
		if s.persistent {
			return 0, s.err
		}
		return 0, io.EOF
	}
	if s.zeroReads > 0 {
		s.zeroReads--
		return 0, nil
	}
	if n, _ := s.data.Read(p); n > 0 {
		return n, nil
	}
	s.failed = true
	return 0, s.err
}
