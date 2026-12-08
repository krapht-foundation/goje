package platform

import (
	"bytes"
	"errors"
	"testing"
)

func TestMemoryStoreRoundTripCopiesAndDeletes(t *testing.T) {
	store := NewMemoryStore()
	if _, err := store.Get("slot"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing key: got %v", err)
	}
	value := []byte("first")
	if err := store.Put("slot", value); err != nil {
		t.Fatal(err)
	}
	value[0] = 'X' // The store does not retain the caller's slice.
	got, err := store.Get("slot")
	if err != nil || string(got) != "first" {
		t.Fatalf("got %q, %v; want first", got, err)
	}
	got[0] = 'Y' // Get returns a copy.
	if again, _ := store.Get("slot"); string(again) != "first" {
		t.Fatalf("a change of the returned slice reached the store: %q", again)
	}
	if err := store.Put("slot", nil); err != nil {
		t.Fatal(err)
	}
	if got, err := store.Get("slot"); err != nil || len(got) != 0 {
		t.Fatalf("an empty value: %q, %v", got, err)
	}
	if err := store.Delete("slot"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get("slot"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted key: got %v", err)
	}
	if err := store.Delete("slot"); err != nil {
		t.Fatalf("deleting a missing key: %v", err)
	}
}

func TestMemoryStoresAreIndependent(t *testing.T) {
	a, b := NewMemoryStore(), NewMemoryStore()
	if err := a.Put("slot", []byte("a")); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Get("slot"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a value reached another store: %v", err)
	}
}

func TestMemoryStoreRejectsWhatTheRealStoresReject(t *testing.T) {
	store := NewMemoryStore()
	for _, key := range []string{"", "Slot", "1slot", "sl ot", "slot.bin", "a234567890123456789012345678901234"} {
		if store.Put(key, nil) == nil || store.Delete(key) == nil {
			t.Errorf("key %q was accepted", key)
		}
		if _, err := store.Get(key); err == nil || errors.Is(err, ErrNotFound) {
			t.Errorf("Get of key %q: %v", key, err)
		}
	}
	if err := store.Put("slot-1_a", bytes.Repeat([]byte{1}, MaxStoreValueSize)); err != nil {
		t.Fatalf("a value of the largest size: %v", err)
	}
	if err := store.Put("slot", make([]byte, MaxStoreValueSize+1)); err == nil {
		t.Fatal("a value over the limit was accepted")
	}
	if got, err := store.Get("slot"); err == nil {
		t.Fatalf("a refused Put stored %d bytes", len(got))
	}
}
