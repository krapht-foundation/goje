package action

import (
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
)

const codecVersion = 1

// AppendBytes appends the bindings of every button action in a canonical form:
// the version byte 1, the number of button actions as a u16, and for each in
// definition order its name's length and name, its number of sources as a byte,
// and for each source its kind as a byte and its value as a u32. Two maps with
// the same bindings give the same bytes.
func (m *Map) AppendBytes(dst []byte) []byte {
	dst = append(dst, codecVersion)
	dst = binary.LittleEndian.AppendUint16(
		dst,
		uint16(len(m.Buttons())),
	) // #nosec G115 -- at most MaxActions.
	for _, a := range m.actions {
		if a.def.Kind != Button {
			continue
		}
		dst = append(dst, byte(len(a.def.Name))) // #nosec G115 -- a name is at most 32 bytes.
		dst = append(dst, a.def.Name...)
		dst = append(dst, byte(len(a.current))) // #nosec G115 -- at most MaxSources.
		for _, s := range a.current {
			dst = append(dst, byte(s.kind))
			dst = binary.LittleEndian.AppendUint32(dst, uint32(s.value))
		}
	}
	return dst
}

// Load reads what AppendBytes wrote and sets the bindings of the actions it
// names; an action it does not name keeps its default. It refuses an unknown
// version, a name the map does not define or names twice, a source that is
// invalid or reserved, more than MaxSources sources, and trailing bytes. A
// refused Load leaves the map unchanged.
func (m *Map) Load(data []byte) error {
	errShort := errors.New("action: bindings are truncated")
	if len(data) < 3 || data[0] != codecVersion {
		return errors.New("action: unknown bindings version")
	}
	count := int(binary.LittleEndian.Uint16(data[1:]))
	data = data[3:]
	loaded := make(map[string][]Source, count)
	for range count {
		if len(data) < 1 || len(data) < 1+int(data[0])+1 {
			return errShort
		}
		name := string(data[1 : 1+data[0]])
		n := int(data[1+data[0]])
		data = data[2+len(name):]
		if _, err := m.button(name); err != nil {
			return err
		}
		if _, dup := loaded[name]; dup {
			return fmt.Errorf("action: bindings name %q twice", name)
		}
		if n > MaxSources {
			return fmt.Errorf("action: %q has %d sources; at most %d", name, n, MaxSources)
		}
		if len(data) < 5*n {
			return errShort
		}
		sources := make([]Source, n)
		for i := range sources {
			value := binary.LittleEndian.Uint32(data[1:])
			if value > 255 {
				return fmt.Errorf("action: %q has a source value %d out of range", name, value)
			}
			sources[i] = Source{kind: SourceKind(data[0]), value: uint8(value)}
			if !sources[i].Valid() || sources[i].Reserved() {
				return fmt.Errorf("action: %q has an unusable source: %w", name, ErrReserved)
			}
			data = data[5:]
		}
		loaded[name] = sources
	}
	if len(data) != 0 {
		return errors.New("action: trailing bytes after the bindings")
	}
	m.ResetAll()
	for name, sources := range loaded {
		a := &m.actions[m.byName[name]]
		a.current = slices.Clone(sources)
	}
	return nil
}
