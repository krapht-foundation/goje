package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"testing"
	"time"
)

var topKeys = []string{
	"audio", "errors", "graphics", "input", "kind", "observed", "schema", "system", "time", "version",
}

func decode(t *testing.T, r *Report) map[string]json.RawMessage {
	t.Helper()
	data, err := r.encode()
	if err != nil {
		t.Fatal(err)
	}
	// The report must fit its own types exactly: a key outside the schema fails.
	var back Report
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&back); err != nil {
		t.Fatalf("decode: %v", err)
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(data, &keys); err != nil {
		t.Fatal(err)
	}
	return keys
}

func TestUnreadFactsAreNullWithErrors(t *testing.T) {
	r := newReport(time.Date(2026, 1, 2, 3, 4, 5, 0, time.FixedZone("x", 3600)))
	r.fail("graphics", errors.New("no display"))
	keys := decode(t, r)

	got := slices.Sorted(maps.Keys(keys))
	if !slices.Equal(got, topKeys) {
		t.Fatalf("keys = %v, want %v", got, topKeys)
	}
	for _, k := range []string{"system", "graphics", "audio", "input", "observed"} {
		if string(keys[k]) != "null" {
			t.Errorf("%s = %s, want null", k, keys[k])
		}
	}
	for k, want := range map[string]string{
		"schema": `"goje-system-report"`, "version": "1", "kind": `"desktop"`,
		"time": `"2026-01-02T02:04:05Z"`, "errors": "{\n    \"graphics\": \"no display\"\n  }",
	} {
		if string(keys[k]) != want {
			t.Errorf("%s = %s, want %s", k, keys[k], want)
		}
	}
}

func TestEmptyListsAreArraysNotNull(t *testing.T) {
	r := newReport(time.Now())
	r.Input = &Input{Joysticks: []Joystick{}}
	r.Observed = &Observed{
		Gamepads: newTracker().gamepads(),
		Touch:    ObservedTouch{Taps: []Tap{}},
		Keys:     []string{},
	}
	data, err := r.encode()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"joysticks": []`, `"gamepads": []`, `"taps": []`, `"keys": []`} {
		if !bytes.Contains(data, []byte(want)) {
			t.Errorf("report lacks %s:\n%s", want, data)
		}
	}
}

func TestTrackerKeepsExtremesOfMovedControls(t *testing.T) {
	tr := newTracker()
	tr.observe(0, "pad", []float64{0, 0}, []float64{-1, 0, 0})
	tr.observe(0, "pad", []float64{1, 0}, []float64{-1, 0.5, 0})
	tr.observe(0, "pad", []float64{0, 0}, []float64{-1, -0.25, 0})
	tr.observe(2, "still", []float64{0}, nil)

	got := tr.gamepads()
	if len(got) != 1 || got[0].Index != 0 || got[0].ID != "pad" {
		t.Fatalf("gamepads = %+v", got)
	}
	if want := []Extreme{{Index: 0, Min: 0, Max: 1}}; !slices.Equal(got[0].Buttons, want) {
		t.Errorf("buttons = %+v, want %+v", got[0].Buttons, want)
	}
	if want := []Extreme{{Index: 1, Min: -0.25, Max: 0.5}}; !slices.Equal(got[0].Axes, want) {
		t.Errorf("axes = %+v, want %+v", got[0].Axes, want)
	}
}

func TestOSReleaseName(t *testing.T) {
	got, err := osReleaseName("NAME=\"Ubuntu\"\nPRETTY_NAME=\"Ubuntu 24.04 LTS\"\n")
	if err != nil || got != "Ubuntu 24.04 LTS" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := osReleaseName("NAME=x\n"); err == nil {
		t.Fatal("want an error without PRETTY_NAME")
	}
}
