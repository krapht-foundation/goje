package desync

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"unicode/utf8"
)

// EncodeReport writes r as the JSON object of the report format, with the
// fields in their fixed order and one window entry to a line, so that the same
// report gives the same bytes. It writes nothing and returns an error for a
// report that breaks a rule or exceeds MaxReportBytes.
func EncodeReport(w io.Writer, r Report) error {
	if err := r.validate(); err != nil {
		return fmt.Errorf("encode report: %w", err)
	}
	var b bytes.Buffer
	fmt.Fprintf(
		&b,
		"{\n  \"version\": 1,\n  \"game\": %q,\n  \"content\": \"%016x\",\n",
		r.Game,
		r.Content,
	)
	fmt.Fprintf(&b, "  \"slot\": %d,\n  \"platform\": %q,\n", r.Slot, r.Platform)
	fmt.Fprintf(
		&b,
		"  \"reason\": { \"tick\": %d, \"local\": \"%016x\", \"remote\": \"%016x\", \"player\": %d },\n",
		r.Reason.Tick,
		r.Reason.Local,
		r.Reason.Remote,
		r.Reason.Player,
	)
	b.WriteString("  \"checkpoints\": [")
	for i, c := range r.Checkpoints {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "[%d, \"%016x\"]", c.Tick, c.Hash)
	}
	fmt.Fprintf(&b, "],\n  \"reproduced\": %t,\n  \"names\": [", r.Reproduced)
	for i, name := range r.Names {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "%q", name)
	}
	b.WriteString("],\n  \"window\": [")
	for i, e := range r.Window {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, "\n    { \"tick\": %d, \"hash\": \"%016x\", \"fields\": [", e.Tick, e.Hash)
		for j, f := range e.Fields {
			if j > 0 {
				b.WriteString(", ")
			}
			if f.Removed {
				fmt.Fprintf(&b, "[%d, \"-\"]", f.Index)
			} else {
				fmt.Fprintf(&b, "[%d, \"%x\"]", f.Index, f.Value)
			}
		}
		b.WriteString("] }")
	}
	if len(r.Window) > 0 {
		b.WriteString("\n  ")
	}
	b.WriteString("]\n}\n")
	if b.Len() > MaxReportBytes {
		return fmt.Errorf("encode report: %d bytes exceed %d", b.Len(), MaxReportBytes)
	}
	if _, err := w.Write(b.Bytes()); err != nil {
		return fmt.Errorf("write report: %w", err)
	}
	return nil
}

// DecodeReport reads a report. Missing, unknown, duplicate, and null fields,
// numbers that are not integers, and values that break a rule of the format
// are errors, as are more than MaxReportBytes bytes.
func DecodeReport(src io.Reader) (Report, error) {
	data, err := io.ReadAll(io.LimitReader(src, MaxReportBytes+1))
	if err != nil {
		return Report{}, fmt.Errorf("read report: %w", err)
	}
	if len(data) > MaxReportBytes {
		return Report{}, fmt.Errorf("report exceeds %d bytes", MaxReportBytes)
	}
	if !utf8.Valid(data) {
		return Report{}, errors.New("report must be UTF-8")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	rd := reader{decoder}
	var r Report
	if err := rd.object(r.fields(rd)); err != nil {
		return Report{}, fmt.Errorf("read report: %w", err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return Report{}, errors.New("unexpected data after report")
	}
	if err := r.validate(); err != nil {
		return Report{}, fmt.Errorf("read report: %w", err)
	}
	return r, nil
}

type field struct {
	name string
	read func() error
}

func (r *Report) fields(rd reader) []field {
	reason := func() error {
		return rd.object([]field{
			{"tick", func() (err error) { r.Reason.Tick, err = rd.integer(maxTick); return }},
			{"local", func() (err error) { r.Reason.Local, err = rd.hex(); return }},
			{"remote", func() (err error) { r.Reason.Remote, err = rd.hex(); return }},
			{"player", func() (err error) { r.Reason.Player, err = rd.integer(maxSlot); return }},
		})
	}
	checkpoints := func() error {
		return rd.array(func() error {
			if len(r.Checkpoints) == MaxCheckpoints {
				return fmt.Errorf("more than %d checkpoints", MaxCheckpoints)
			}
			var c Checkpoint
			err := rd.pair(
				func() (err error) { c.Tick, err = rd.integer(maxTick); return },
				func() (err error) { c.Hash, err = rd.hex(); return },
			)
			r.Checkpoints = append(r.Checkpoints, c)
			return err
		})
	}
	names := func() error {
		return rd.array(func() error {
			if len(r.Names) == MaxNames {
				return fmt.Errorf("more than %d names", MaxNames)
			}
			name, err := rd.str()
			r.Names = append(r.Names, name)
			return err
		})
	}
	window := func() error {
		return rd.array(func() error {
			if len(r.Window) == MaxWindow {
				return fmt.Errorf("more than %d window entries", MaxWindow)
			}
			var e WindowEntry
			err := rd.object([]field{
				{"tick", func() (err error) { e.Tick, err = rd.integer(maxTick); return }},
				{"hash", func() (err error) { e.Hash, err = rd.hex(); return }},
				{"fields", func() error {
					return rd.array(func() error {
						if len(e.Fields) == MaxNames {
							return fmt.Errorf("more than %d fields in an entry", MaxNames)
						}
						var f Field
						err := rd.pair(
							func() (err error) { f.Index, err = rd.integer(MaxNames - 1); return },
							func() error {
								s, err := rd.str()
								if s == "-" {
									f.Removed = true
									return err
								}
								f.Value, err = parseHex(s)
								return err
							},
						)
						e.Fields = append(e.Fields, f)
						return err
					})
				}},
			})
			r.Window = append(r.Window, e)
			return err
		})
	}
	return []field{
		{"version", func() (err error) { r.Version, err = rd.integer(maxTick); return }},
		{"game", func() (err error) { r.Game, err = rd.str(); return }},
		{"content", func() (err error) { r.Content, err = rd.hex(); return }},
		{"slot", func() (err error) { r.Slot, err = rd.integer(maxSlot); return }},
		{"platform", func() (err error) { r.Platform, err = rd.str(); return }},
		{"reason", reason},
		{"checkpoints", checkpoints},
		{"reproduced", func() (err error) { r.Reproduced, err = rd.boolean(); return }},
		{"names", names},
		{"window", window},
	}
}

// reader reads JSON tokens only, so that unknown fields and nested values
// cannot overwrite an earlier declaration, as in the project manifest.
type reader struct{ d *json.Decoder }

func (r reader) delim(want json.Delim) error {
	tok, err := r.d.Token()
	if err != nil {
		return fmt.Errorf("expected %q: %w", want, err)
	}
	if tok != want {
		return fmt.Errorf("expected %q", want)
	}
	return nil
}

// object reads an object that has every one of fields exactly once.
func (r reader) object(fields []field) error {
	if err := r.delim('{'); err != nil {
		return err
	}
	seen := make([]bool, len(fields))
	for r.d.More() {
		tok, err := r.d.Token()
		if err != nil {
			return fmt.Errorf("read field: %w", err)
		}
		name, ok := tok.(string)
		if !ok {
			return errors.New("expected a field name")
		}
		i := 0
		for i < len(fields) && fields[i].name != name {
			i++
		}
		switch {
		case i == len(fields):
			return fmt.Errorf("unknown field %.64q", name)
		case seen[i]:
			return fmt.Errorf("duplicate field %q", name)
		}
		seen[i] = true
		if err := fields[i].read(); err != nil {
			return fmt.Errorf("field %q: %w", name, err)
		}
	}
	if err := r.delim('}'); err != nil {
		return err
	}
	for i, ok := range seen {
		if !ok {
			return fmt.Errorf("missing field %q", fields[i].name)
		}
	}
	return nil
}

func (r reader) array(elem func() error) error {
	if err := r.delim('['); err != nil {
		return err
	}
	for r.d.More() {
		if err := elem(); err != nil {
			return err
		}
	}
	return r.delim(']')
}

func (r reader) pair(first, second func() error) error {
	if err := r.delim('['); err != nil {
		return err
	}
	if err := first(); err != nil {
		return err
	}
	if err := second(); err != nil {
		return err
	}
	return r.delim(']')
}

func (r reader) str() (string, error) {
	tok, err := r.d.Token()
	if err != nil {
		return "", fmt.Errorf("read string: %w", err)
	}
	s, ok := tok.(string)
	if !ok {
		return "", errors.New("expected a string")
	}
	return s, nil
}

func (r reader) boolean() (bool, error) {
	tok, err := r.d.Token()
	if err != nil {
		return false, fmt.Errorf("read boolean: %w", err)
	}
	b, ok := tok.(bool)
	if !ok {
		return false, errors.New("expected true or false")
	}
	return b, nil
}

// integer reads a JSON integer from 0 to limit.
func (r reader) integer(limit int) (int, error) {
	tok, err := r.d.Token()
	if err != nil {
		return 0, fmt.Errorf("read integer: %w", err)
	}
	n, ok := tok.(json.Number)
	if !ok {
		return 0, errors.New("expected an integer")
	}
	for i := range len(n) {
		if n[i] < '0' || n[i] > '9' {
			return 0, errors.New("expected a JSON integer of digits")
		}
	}
	v, err := strconv.Atoi(string(n))
	if err != nil || v > limit {
		return 0, fmt.Errorf("integer %.20s is not 0 to %d", n, limit)
	}
	return v, nil
}

func (r reader) hex() (uint64, error) {
	s, err := r.str()
	if err != nil {
		return 0, err
	}
	return parseHex(s)
}

// parseHex reads 1–16 lowercase hexadecimal digits.
func parseHex(s string) (uint64, error) {
	if s == "" || len(s) > maxField {
		return 0, fmt.Errorf("value %.20q is not 1 to %d hexadecimal digits", s, maxField)
	}
	for i := range len(s) {
		if c := s[i]; c < '0' || c > '9' && c < 'a' || c > 'f' {
			return 0, fmt.Errorf("value %.20q is not lowercase hexadecimal", s)
		}
	}
	v, err := strconv.ParseUint(s, 16, 64)
	if err != nil {
		return 0, fmt.Errorf("parse %.20q: %w", s, err)
	}
	return v, nil
}
