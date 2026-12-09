package botrun

import "slices"

// Count returns the number of runs with the outcome.
func (s Stats) Count(o Outcome) int {
	n := 0
	for i := range s.Results {
		if s.Results[i].Outcome == o {
			n++
		}
	}
	return n
}

// Hash returns a 64-bit FNV-1a hash of every run: the number of runs, and for each run in
// order its seed, outcome, length, and score, each as little-endian bytes. A test pins it as
// the golden run of a bot: any change of an outcome, a length, or a score of any seed moves
// it, and the table of the same Stats says what moved. Pin the table too, because a hash
// shows that something changed and a table shows what.
func (s Stats) Hash() uint64 {
	h := uint64(14695981039346656037)
	mix := func(v uint64, n int) {
		for range n {
			h = (h ^ (v & 0xff)) * 1099511628211
			v >>= 8
		}
	}
	mix(uint64(len(s.Results)), 8)
	for i := range s.Results {
		r := &s.Results[i]
		mix(r.Seed, 8)
		mix(uint64(r.Outcome), 1)
		mix(uint64(r.Length), 8) //nolint:gosec // G115: the hash is defined over two's complement.
		mix(uint64(r.Score), 8)  //nolint:gosec // G115: the same.
	}
	return h
}

// Length summarizes the lengths of the runs with one of the outcomes, or of all runs when
// none is given.
func (s Stats) Length(only ...Outcome) Summary {
	return s.summary(only, func(r *Result) int64 { return r.Length })
}

// Score summarizes the scores of the runs with one of the outcomes, or of all runs when none
// is given. The mean score of the won runs, for instance, is Score(Won).
func (s Stats) Score(only ...Outcome) Summary {
	return s.summary(only, func(r *Result) int64 { return r.Score })
}

func (s Stats) summary(only []Outcome, field func(*Result) int64) Summary {
	values := make([]int64, 0, len(s.Results))
	for i := range s.Results {
		if len(only) == 0 || slices.Contains(only, s.Results[i].Outcome) {
			values = append(values, field(&s.Results[i]))
		}
	}
	return Summarize(values)
}

// Summary describes a list of numbers. Every field is an exact integer; for an empty list
// all of them are 0.
type Summary struct {
	// N is the number of values.
	N int
	// Sum is the total of the values. It wraps when the values do not fit in an int64 together.
	Sum      int64
	Min, Max int64
	// P50, P90, and P99 are percentiles by the nearest-rank rule: the smallest value that is
	// at least p percent of the values at or below it. P50 is the median, the lower of the
	// two middle values for an even N. Each is one of the values, never an interpolation.
	P50, P90, P99 int64
}

// Summarize returns the summary of values. It sorts values in place and keeps no reference.
func Summarize(values []int64) Summary {
	if len(values) == 0 {
		return Summary{}
	}
	slices.Sort(values)
	n := len(values)
	s := Summary{N: n, Min: values[0], Max: values[n-1]}
	for _, v := range values {
		s.Sum += v
	}
	// ceil(p*n/100) is the 1-based rank; p*n cannot overflow for any list that fits in memory.
	rank := func(p int) int64 { return values[(p*n+99)/100-1] }
	s.P50, s.P90, s.P99 = rank(50), rank(90), rank(99)
	return s
}

// Mean returns the mean as a decimal with the given number of places, rounded half away from
// zero. It is "-" for an empty list. See Ratio.
func (s Summary) Mean(places int) string { return Ratio(s.Sum, int64(s.N), places) }
