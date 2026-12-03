//go:build !wasm

// Command desync compares the desync reports of two players and names the tick
// and the first fields on which their games differ.
package main

import (
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"

	"github.com/krapht-foundation/goje/engine/desync"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run returns 0 when the reports differ at a tick, 1 when no tick was located,
// and 2 for a usage error or a report that cannot be read or compared.
func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("desync", flag.ContinueOnError)
	flags.SetOutput(stderr)
	limit := flags.Int("limit", 8, "most fields to list")
	flags.Usage = func() { say(stderr, "usage: desync [-limit N] A.json B.json\n") }
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() != 2 || *limit < 1 {
		flags.Usage()
		return 2
	}
	var reports [2]desync.Report
	for i, name := range flags.Args() {
		r, err := load(name)
		if err != nil {
			say(stderr, fmt.Sprintf("desync: %v\n", err))
			return 2
		}
		reports[i] = r
	}
	finding, err := desync.Compare(reports[0], reports[1], *limit)
	if err != nil {
		say(stderr, fmt.Sprintf("desync: %v\n", err))
		return 2
	}
	say(stdout, finding.String())
	if finding.Located() {
		return 0
	}
	return 1
}

func say(w io.Writer, text string) {
	if _, err := io.WriteString(w, text); err != nil {
		slog.Error("write output", "error", err)
	}
}

func load(name string) (report desync.Report, err error) {
	file, err := os.Open(name) // #nosec G304 -- User-selected file.
	if err != nil {
		return desync.Report{}, fmt.Errorf("open report: %w", err)
	}
	defer func() {
		if cerr := file.Close(); err == nil && cerr != nil {
			err = fmt.Errorf("close %s: %w", name, cerr)
		}
	}()
	report, err = desync.DecodeReport(file)
	if err != nil {
		return desync.Report{}, fmt.Errorf("%s: %w", name, err)
	}
	return report, nil
}
