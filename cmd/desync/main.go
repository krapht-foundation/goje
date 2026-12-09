//go:build !wasm

// Command desync compares the desync reports of two players and names the tick
// and the first fields on which their games differ. With -trace it compares two
// traces of one scripted run, recorded by enginetest.Trace on two targets or in
// two versions of a game, and names the first tick and field that differ. With -check the exit
// status is that of diff, and with -skip the named fields are not compared.
package main

import (
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"github.com/krapht-foundation/goje/engine/desync"
	"github.com/krapht-foundation/goje/engine/enginetest"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run returns 0 when the reports differ at a tick, 1 when no tick was located,
// and 2 for a usage error or a report that cannot be read or compared. With
// -trace and -check, 0 is equal traces and 1 is traces that differ.
func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("desync", flag.ContinueOnError)
	flags.SetOutput(stderr)
	limit := flags.Int("limit", 8, "most fields to list")
	trace := flags.Bool("trace", false, "compare two enginetest.Trace files instead of two reports")
	check := flags.Bool(
		"check",
		false,
		"with -trace, exit 0 when the traces are equal and 1 when they differ, as diff does",
	)
	skip := flags.String(
		"skip",
		"",
		"with -trace, the fields to leave out, separated by commas, such as calls,draw",
	)
	flags.Usage = func() {
		say(
			stderr,
			"usage: desync [-limit N] A.json B.json\n       desync -trace [-check] [-skip F,F] A.txt B.txt\n",
		)
	}
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() != 2 || *limit < 1 {
		flags.Usage()
		return 2
	}
	if *trace {
		return runTrace(
			flags.Args(),
			*check,
			strings.FieldsFunc(*skip, func(r rune) bool { return r == ',' }),
			stdout,
			stderr,
		)
	}
	if *check || *skip != "" {
		say(stderr, "desync: -check and -skip apply to -trace only\n")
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

// runTrace returns 0 when the traces differ at a tick, 1 when they are equal, and 2 for a file
// that cannot be read as a trace. With check the first two are swapped, as diff has them.
func runTrace(names []string, check bool, skip []string, stdout, stderr io.Writer) int {
	same, differ := 1, 0
	if check {
		same, differ = 0, 1
	}
	var traces [2]*enginetest.Trace
	for i, name := range names {
		t, err := loadTrace(name)
		if err != nil {
			say(stderr, fmt.Sprintf("desync: %v\n", err))
			return 2
		}
		traces[i] = t
	}
	d, differs := enginetest.DiffSkip(traces[0], traces[1], skip...)
	if !differs {
		say(stdout, fmt.Sprintf("The traces are equal: %d ticks.\n", traces[0].Len()))
		return same
	}
	say(stdout, d.String()+"\n")
	return differ
}

func loadTrace(name string) (t *enginetest.Trace, err error) {
	file, err := os.Open(name) // #nosec G304 -- User-selected file.
	if err != nil {
		return nil, fmt.Errorf("open trace: %w", err)
	}
	defer func() {
		if cerr := file.Close(); err == nil && cerr != nil {
			err = fmt.Errorf("close %s: %w", name, cerr)
		}
	}()
	t, err = enginetest.ReadTrace(file)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return t, nil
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
