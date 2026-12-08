package platform

import (
	"bytes"
	"fmt"
)

// memoryStore keeps values in a map for the life of the process.
type memoryStore map[string][]byte

// NewMemoryStore returns a Store that keeps its values in memory and never
// touches the disk or local storage, for tests, headless tools, and a game that
// plays without saving. It follows the rules of the Store interface and of
// NewStore: the same key shapes, the same size limit, a copy of every value
// on Put and on Get, and ErrNotFound for a missing key. Its values are gone
// when the process ends. It returns the interface and no concrete pointer, so a
// caller cannot hold a nil pointer in a Store, which a nil check does not catch.
func NewMemoryStore() Store { return memoryStore{} }

func (s memoryStore) Put(key string, value []byte) error {
	if err := checkPut(key, value); err != nil {
		return err
	}
	s[key] = bytes.Clone(value)
	return nil
}

func (s memoryStore) Get(key string) ([]byte, error) {
	if err := checkKey(key); err != nil {
		return nil, err
	}
	value, ok := s[key]
	if !ok {
		return nil, fmt.Errorf("store %q: %w", key, ErrNotFound)
	}
	return bytes.Clone(value), nil
}

func (s memoryStore) Delete(key string) error {
	if err := checkKey(key); err != nil {
		return err
	}
	delete(s, key)
	return nil
}
