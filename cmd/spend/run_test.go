package main

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// TestRunReturnsErrorWhenTotalsAreNotWritten gives run a standard output that
// takes the report up to the All months heading and then fails. It calls run
// itself because a command whose real standard output is a closed pipe is
// stopped by a signal before it can say what went wrong.
func TestRunReturnsErrorWhenTotalsAreNotWritten(t *testing.T) {
	// The name is longer than a pipe holds, so the rows after the heading
	// cannot all be written before the reading end is closed.
	name := strings.Repeat("x", 1<<21)
	dir := t.TempDir()
	categories := filepath.Join(dir, "categories.csv")
	if err := os.WriteFile(categories, []byte("Match,Category\ncafe,"+name+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	exportFile := filepath.Join(dir, "export.csv")
	rows := "Date,Description,Amount\n2026-05-02,Corner Cafe,-3.25\n2026-06-02,Corner Cafe,-1.00\n"
	if err := os.WriteFile(exportFile, []byte(rows), 0o600); err != nil {
		t.Fatal(err)
	}

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	reached := make(chan bool, 1)
	go func() {
		defer r.Close()
		in := bufio.NewReader(r)
		for {
			line, err := in.ReadString('\n')
			if line == "All months\n" {
				reached <- true
				return
			}
			if err != nil {
				reached <- false
				return
			}
		}
	}()

	stdout := os.Stdout
	defer func() { os.Stdout = stdout }()
	os.Stdout = w
	runErr := run(categories, "text", []string{exportFile})
	os.Stdout = stdout
	w.Close()

	if !<-reached {
		t.Fatalf("the report has no All months section; run error = %v", runErr)
	}
	if !errors.Is(runErr, syscall.EPIPE) {
		t.Errorf("run error = %v, want %v", runErr, syscall.EPIPE)
	}
}
