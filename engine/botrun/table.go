package botrun

import (
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

// Row is one line of a table: a name, such as a level and a bot, and its runs.
type Row struct {
	Name  string
	Stats Stats
}

// Table writes a fixed-width text table with one line for each row, and a header line.
//
// The columns are the name, the number of runs, the share of runs that were won, lost, and
// timed out in percent with one decimal, and the length as mean, min, p50, p90, and max. When
// any run of any row has a score other than 0, the score follows with the same five columns.
// Means have one decimal, and every other number is an integer. A column is as wide as its
// widest cell, and the name is left-aligned and the numbers are right-aligned. Lines are
// separated by "\n" and end without trailing spaces, so a table is a stable text that a test
// can compare with a golden string on every target. Names are measured in runes, so a name
// with a wide character does not line the table up.
//
// Table returns the first error from w.
func Table(w io.Writer, rows []Row) error {
	scored := false
	for i := range rows {
		for j := range rows[i].Stats.Results {
			if rows[i].Stats.Results[j].Score != 0 {
				scored = true
			}
		}
	}
	header := []string{
		"name",
		"runs",
		"won%",
		"lost%",
		"timeout%",
		"len mean",
		"len min",
		"len p50",
		"len p90",
		"len max",
	}
	if scored {
		header = append(header, "score mean", "score min", "score p50", "score p90", "score max")
	}
	cells := make([][]string, 0, len(rows)+1)
	cells = append(cells, header)
	for _, r := range rows {
		n := int64(len(r.Stats.Results))
		line := []string{
			r.Name, itoa(n),
			Ratio(100*int64(r.Stats.Count(Won)), n, 1),
			Ratio(100*int64(r.Stats.Count(Lost)), n, 1),
			Ratio(100*int64(r.Stats.Count(TimedOut)), n, 1),
		}
		line = appendSummary(line, r.Stats.Length())
		if scored {
			line = appendSummary(line, r.Stats.Score())
		}
		cells = append(cells, line)
	}
	widths := make([]int, len(header))
	for _, line := range cells {
		for c, cell := range line {
			widths[c] = max(widths[c], utf8.RuneCountInString(cell))
		}
	}
	var b strings.Builder
	for _, line := range cells {
		b.Reset()
		for c, cell := range line {
			pad := strings.Repeat(" ", widths[c]-utf8.RuneCountInString(cell))
			if c == 0 { // The name is left-aligned, the numbers right-aligned.
				b.WriteString(cell)
				b.WriteString(pad)
			} else {
				b.WriteString(pad)
				b.WriteString(cell)
			}
			if c < len(line)-1 {
				b.WriteString("  ")
			}
		}
		b.WriteByte('\n')
		if _, err := io.WriteString(w, b.String()); err != nil {
			return fmt.Errorf("botrun: write table: %w", err)
		}
	}
	return nil
}

func appendSummary(line []string, s Summary) []string {
	return append(line, s.Mean(1), itoa(s.Min), itoa(s.P50), itoa(s.P90), itoa(s.Max))
}
