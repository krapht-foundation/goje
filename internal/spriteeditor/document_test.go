package spriteeditor_test

import (
	"bytes"
	"image"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/krapht-foundation/goje/internal/spriteeditor"
	"github.com/krapht-foundation/goje/internal/spriteformat"
	"github.com/krapht-foundation/goje/sprite"
)

func fixture(t *testing.T) (png, json []byte) {
	t.Helper()
	png, err := os.ReadFile("../../sprite/testdata/tomato.png")
	if err != nil {
		t.Fatal(err)
	}
	json, err = os.ReadFile("../../sprite/testdata/tomato.json")
	if err != nil {
		t.Fatal(err)
	}
	return png, json
}

func opened(t *testing.T, png, json []byte) *spriteeditor.Document {
	t.Helper()
	var doc spriteeditor.Document
	ok, err := doc.Open(bytes.NewReader(png), bytes.NewReader(json), nil)
	if err != nil || !ok {
		t.Fatalf("opening fixture: %v", err)
	}
	return &doc
}

func export(t *testing.T, doc *spriteeditor.Document) []byte {
	t.Helper()
	data, err := doc.Export()
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestEditorExportsPlayableOrderedMetadata(t *testing.T) {
	t.Parallel()
	png, json := fixture(t)
	doc := opened(t, png, json)
	original, err := sprite.Decode(bytes.NewReader(png), bytes.NewReader(json))
	if err != nil {
		t.Fatal(err)
	}
	reopened := opened(t, png, export(t, doc))
	for i, name := range []string{"idle", "move"} {
		clip := reopened.Clips()[i]
		want, ok := original.Clip(name)
		if !ok || clip.Name != name || len(clip.Frames) != want.Len() {
			t.Fatalf("reopened clip %d differs from %q", i, name)
		}
		for j, frame := range clip.Frames {
			if !sprite.Frame(frame).Equal(want.Frame(j)) {
				t.Fatalf("%s frame %d changed on export", name, j)
			}
		}
	}
	if !bytes.Equal(export(t, doc), export(t, reopened)) {
		t.Fatal("equivalent metadata must export identical bytes")
	}

	move := doc.Clips()[1]
	hop := move.Frames[1]
	hop.Ticks++
	hop.Pivot.X++
	requireEdit(t, doc.SetFrame(1, 1, hop))
	requireEdit(t, doc.MoveFrame(1, 1, 0))
	requireEdit(t, doc.DuplicateFrame(1, 0))
	requireEdit(t, doc.DeleteFrame(1, 2))
	requireEdit(t, doc.RenameClip(1, "hop"))
	if !doc.Dirty() || move.Frames[1].Ticks != 8 {
		t.Fatal("editing overwrote the imported frame snapshot or did not mark the document dirty")
	}
	data := export(t, doc)
	if !doc.Dirty() {
		t.Fatal("encoding without a download handoff cleared unsaved changes")
	}
	played, err := sprite.Decode(bytes.NewReader(png), bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	clip, ok := played.Clip("hop")
	if !ok || clip.Len() != 3 || !clip.Frame(0).Equal(sprite.Frame(hop)) ||
		!clip.Frame(1).Equal(sprite.Frame(hop)) || !clip.Frame(2).Equal(sprite.Frame(move.Frames[2])) {
		t.Fatalf("runtime did not load edited frames in order: %v", clip)
	}
	doc.MarkSaved()
	if doc.Dirty() || !doc.Undo() || !doc.Dirty() || !doc.Redo() || doc.Dirty() {
		t.Fatal("dirty state did not follow the saved metadata through undo and redo")
	}
}

func TestRejectedEditsAndOpensPreserveUnsavedWork(t *testing.T) {
	t.Parallel()
	png, json := fixture(t)
	doc := opened(t, png, json)
	requireEdit(t, doc.RenameClip(0, "renamed"))
	requireEdit(t, doc.MoveFrame(1, 0, 2))
	if !doc.Undo() {
		t.Fatal("undo failed")
	}
	saved := export(t, doc)
	bad := doc.Clips()[0].Frames[0]
	bad.Source.Max.X = 999
	if doc.SetFrame(0, 0, bad) == nil || doc.RenameClip(0, "move") == nil {
		t.Fatal("invalid rectangle or duplicate name was accepted")
	}
	requireEdit(t, doc.RenameClip(0, "renamed")) // An equivalent edit must retain redo.
	pixels := doc.Image()
	prompts := 0
	decline := func() bool { prompts++; return false }
	for _, invalid := range []string{"{}", strings.Repeat(" ", spriteformat.MaxJSONBytes+1)} {
		ok, err := doc.Open(bytes.NewReader(png), strings.NewReader(invalid), decline)
		if ok || err == nil || prompts != 0 {
			t.Fatalf("invalid sidecar must not reach confirmation: %v, %v, %d", ok, err, prompts)
		}
	}
	ok, err := doc.Open(bytes.NewReader(png), bytes.NewReader(json), decline)
	if ok || err != nil || prompts != 1 {
		t.Fatalf("canceled replacement changed open result: %v, %v, %d", ok, err, prompts)
	}
	if !bytes.Equal(saved, export(t, doc)) || doc.Image() != pixels || !doc.Dirty() || !doc.Redo() {
		t.Fatal("invalid edit or canceled open changed artwork, metadata, dirty state, or redo")
	}
	ok, err = doc.Open(bytes.NewReader(png), nil, func() bool { return true })
	if !ok || err != nil || doc.Dirty() || doc.Undo() || doc.Redo() || len(doc.Clips()) != 0 {
		t.Fatalf("PNG-only replacement did not reset the document: %v, %v", ok, err)
	}
	if _, err := doc.Export(); err == nil {
		t.Fatal("empty draft was exported")
	}
}

func TestEditHistoryEvictionAndBranching(t *testing.T) {
	t.Parallel()
	png, _ := fixture(t)
	var doc spriteeditor.Document
	if ok, err := doc.Open(bytes.NewReader(png), nil, nil); err != nil || !ok {
		t.Fatalf("opening PNG-only draft: %v", err)
	}
	first := spriteformat.Frame{Source: image.Rect(2, 3, 6, 9), Pivot: image.Pt(4, 6), Ticks: 1}
	requireEdit(t, doc.AddClip("walk", first))
	if doc.DeleteFrame(0, 0) == nil {
		t.Fatal("deleted the only frame without deleting its clip")
	}
	for ticks := 2; ticks <= 71; ticks++ {
		frame := first
		frame.Ticks = ticks
		requireEdit(t, doc.SetFrame(0, 0, frame))
	}
	for range 64 {
		if !doc.Undo() {
			t.Fatal("lost an edit before the history limit")
		}
	}
	if doc.Undo() || doc.Clips()[0].Frames[0].Ticks != 7 {
		t.Fatal("history did not evict the oldest commits")
	}
	requireEdit(t, doc.AddFrame(0, first))
	if doc.Redo() ||
		!slices.EqualFunc(
			doc.Clips()[0].Frames[1:],
			[]spriteformat.Frame{first},
			spriteformat.Frame.Equal,
		) {
		t.Fatal("new edit did not branch from the retained revision")
	}
	requireEdit(t, doc.DeleteClip(0))
	if _, err := doc.Export(); err == nil || !doc.Undo() || len(doc.Clips()[0].Frames) != 2 {
		t.Fatal("undo did not restore the deleted clip")
	}
}

func TestFrameBudgetRejectsChangesWithoutLosingHistory(t *testing.T) {
	t.Parallel()
	png, _ := fixture(t)
	const frame = `{"x":0,"y":0,"width":1,"height":1,"pivotX":0,"pivotY":1,"ticks":1}`
	full := `{"version":1,"clips":[{"name":"idle","frames":[` +
		strings.Repeat(frame+",", spriteformat.MaxFrames-1) + frame + `]}]}`
	doc := opened(t, png, []byte(full))
	last := doc.Clips()[0].Frames[0]
	if doc.AddFrame(0, last) == nil || doc.AddClip("move", last) == nil || doc.Dirty() ||
		doc.Undo() || len(doc.Clips()[0].Frames) != spriteformat.MaxFrames {
		t.Fatal("exceeding the total frame budget changed the document or history")
	}
}

func requireEdit(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// Replacing a frame's rectangle, pivot, and duration must not drop its events and hitboxes.
func TestSetFrameKeepsEventsAndHitboxes(t *testing.T) {
	t.Parallel()
	png, _ := fixture(t)
	var doc spriteeditor.Document
	if ok, err := doc.Open(bytes.NewReader(png), nil, nil); err != nil || !ok {
		t.Fatalf("open: %v", err)
	}
	first := spriteformat.Frame{
		Source: image.Rect(2, 3, 6, 9), Pivot: image.Pt(4, 6), Ticks: 1, Events: []string{"step"},
		Hitboxes: []spriteformat.Hitbox{{Name: "hit", Rect: image.Rect(1, -2, 5, 2)}},
	}
	requireEdit(t, doc.AddClip("swing", first))
	moved := spriteformat.Frame{Source: image.Rect(3, 3, 7, 9), Pivot: image.Pt(4, 6), Ticks: 2}
	requireEdit(t, doc.SetFrame(0, 0, moved))
	got := doc.Clips()[0].Frames[0]
	if got.Source != moved.Source || got.Ticks != 2 || !slices.Equal(got.Events, first.Events) ||
		!slices.Equal(got.Hitboxes, first.Hitboxes) {
		t.Errorf("frame after the edit = %+v", got)
	}
}

func draft(t *testing.T) *spriteeditor.Document {
	t.Helper()
	png, _ := fixture(t)
	var doc spriteeditor.Document
	if ok, err := doc.Open(bytes.NewReader(png), nil, nil); err != nil || !ok {
		t.Fatalf("open: %v", err)
	}
	first := spriteformat.Frame{Source: image.Rect(2, 3, 6, 9), Pivot: image.Pt(4, 6), Ticks: 1}
	requireEdit(t, doc.AddClip("swing", first))
	requireEdit(t, doc.AddFrame(0, first))
	return &doc
}

func TestEventEditsAreOneUndoableActionEach(t *testing.T) {
	t.Parallel()
	doc := draft(t)
	doc.MarkSaved()
	steps := []struct {
		name string
		edit func() error
		want []string
	}{
		{"add", func() error { return doc.AddEvent(0, 1, "step") }, []string{"step"}},
		{"add again", func() error { return doc.AddEvent(0, 1, "dust") }, []string{"step", "dust"}},
		{
			"repeat",
			func() error { return doc.AddEvent(0, 1, "step") },
			[]string{"step", "dust", "step"},
		},
		{
			"rename",
			func() error { return doc.RenameEvent(0, 1, 1, "puff") },
			[]string{"step", "puff", "step"},
		},
		{
			"move later",
			func() error { return doc.MoveEvent(0, 1, 0, 2) },
			[]string{"puff", "step", "step"},
		},
		{
			"move earlier",
			func() error { return doc.MoveEvent(0, 1, 2, 0) },
			[]string{"step", "puff", "step"},
		},
		{"remove", func() error { return doc.RemoveEvent(0, 1, 0) }, []string{"puff", "step"}},
	}
	for _, s := range steps {
		requireEdit(t, s.edit())
		if got := doc.Clips()[0].Frames[1].Events; !slices.Equal(got, s.want) || !doc.Dirty() {
			t.Fatalf("%s: events %v, want %v", s.name, got, s.want)
		}
	}
	if len(doc.Clips()[0].Frames[0].Events) != 0 {
		t.Fatal("an edit of one frame reached another")
	}
	for i := len(steps) - 2; i >= 0; i-- {
		if !doc.Undo() || !slices.Equal(doc.Clips()[0].Frames[1].Events, steps[i].want) {
			t.Fatalf("undo to %q gave %v", steps[i].name, doc.Clips()[0].Frames[1].Events)
		}
	}
	if !doc.Undo() || len(doc.Clips()[0].Frames[1].Events) != 0 || doc.Dirty() {
		t.Fatal("undoing every event edit did not restore the saved frame in as many steps")
	}
	for range steps {
		if !doc.Redo() {
			t.Fatal("redo lost an event edit")
		}
	}
	if doc.Redo() || !slices.Equal(doc.Clips()[0].Frames[1].Events, steps[len(steps)-1].want) {
		t.Fatal("redo did not return to the last event edit")
	}
}

func TestEventRules(t *testing.T) {
	t.Parallel()
	doc := draft(t)
	for _, name := range []string{"", "Step", "1step", "step-1", "a b", strings.Repeat("a", 33)} {
		if err := doc.AddEvent(0, 0, name); err == nil || !strings.Contains(err.Error(), "lowercase") {
			t.Errorf("event name %q gave %v, want the rule", name, err)
		}
	}
	for range spriteformat.MaxFrameEvents {
		requireEdit(t, doc.AddEvent(0, 0, "a"))
	}
	if err := doc.AddEvent(
		0,
		0,
		"a",
	); err == nil ||
		!strings.Contains(err.Error(), "at most 8 events") {
		t.Errorf("ninth event gave %v", err)
	}
	requireEdit(t, doc.AddEvent(0, 1, strings.Repeat("a", 32)))
	if doc.RenameEvent(0, 0, 0, "Bad") == nil || doc.RenameEvent(0, 0, 8, "ok") == nil ||
		doc.RemoveEvent(
			0,
			0,
			-1,
		) == nil || doc.MoveEvent(0, 0, 0, 8) == nil || doc.AddEvent(0, 2, "a") == nil ||
		doc.AddEvent(1, 0, "a") == nil {
		t.Error("an invalid event edit was accepted")
	}
	if len(doc.Clips()[0].Frames[0].Events) != 8 {
		t.Error("a refused edit changed the frame")
	}
}

func TestHitboxEditsAreOneUndoableActionEach(t *testing.T) {
	t.Parallel()
	doc := draft(t)
	requireEdit(t, doc.AddHitbox(0, 0, "hit", image.Rect(-4, -6, 0, 3)))
	requireEdit(t, doc.AddHitbox(0, 0, "hurt", image.Rect(0, 0, 5, 5)))
	requireEdit(t, doc.SetHitbox(0, 0, 0, "blade", image.Rect(8, -12, 32, 12)))
	requireEdit(t, doc.RemoveHitbox(0, 0, 1))
	want := []spriteformat.Hitbox{{Name: "blade", Rect: image.Rect(8, -12, 32, 12)}}
	if got := doc.Clips()[0].Frames[0].Hitboxes; !slices.Equal(got, want) ||
		len(doc.Clips()[0].Frames[1].Hitboxes) != 0 {
		t.Fatalf("hitboxes %v, want %v", got, want)
	}
	for _, n := range []int{2, 2, 1, 0} {
		if !doc.Undo() || len(doc.Clips()[0].Frames[0].Hitboxes) != n {
			t.Fatalf("undo did not step back to %d hitboxes", n)
		}
	}
	for range 4 {
		if !doc.Redo() {
			t.Fatal("redo lost a hitbox edit")
		}
	}
	if doc.Redo() || !slices.Equal(doc.Clips()[0].Frames[0].Hitboxes, want) {
		t.Fatal("redo did not return to the last hitbox edit")
	}
}

func TestHitboxLimits(t *testing.T) {
	t.Parallel()
	doc := draft(t)
	requireEdit(t, doc.AddHitbox(0, 0, "a", image.Rect(-4096, -4096, 0, 0)))
	requireEdit(t, doc.AddHitbox(0, 0, "b", image.Rect(4096, 4096, 8192, 8192)))
	for name, c := range map[string]struct {
		name string
		rect image.Rectangle
	}{
		"bad name":        {"Hit", image.Rect(0, 0, 1, 1)},
		"empty":           {"a", image.Rect(0, 0, 0, 1)},
		"negative size":   {"a", image.Rectangle{Min: image.Pt(2, 2), Max: image.Pt(1, 1)}},
		"too wide":        {"a", image.Rect(0, 0, 4097, 1)},
		"too tall":        {"a", image.Rect(0, 0, 1, 4097)},
		"x too far left":  {"a", image.Rect(-4097, 0, -4090, 1)},
		"y too far down":  {"a", image.Rect(0, 4097, 1, 4100)},
		"x too far right": {"a", image.Rect(4097, 0, 4100, 1)},
		"y too far up":    {"a", image.Rect(0, -4097, 1, -4090)},
	} {
		err := doc.AddHitbox(0, 0, c.name, c.rect)
		if err == nil ||
			!strings.Contains(err.Error(), "invalid hitbox name") &&
				!strings.Contains(err.Error(), "4096") {
			t.Errorf("%s gave %v, want the rule", name, err)
		}
	}
	for range spriteformat.MaxFrameHitboxes - 2 {
		requireEdit(t, doc.AddHitbox(0, 0, "a", image.Rect(0, 0, 1, 1)))
	}
	if err := doc.AddHitbox(
		0,
		0,
		"a",
		image.Rect(0, 0, 1, 1),
	); err == nil ||
		!strings.Contains(err.Error(), "at most 8 hitboxes") {
		t.Errorf("ninth hitbox gave %v", err)
	}
	if doc.SetHitbox(0, 0, 0, "a", image.Rectangle{}) == nil ||
		doc.SetHitbox(0, 0, 8, "a", image.Rect(0, 0, 1, 1)) == nil ||
		doc.RemoveHitbox(0, 0, 8) == nil {
		t.Error("an invalid hitbox edit was accepted")
	}
	if got := doc.Clips()[0].Frames[0].Hitboxes[0].Rect; got != image.Rect(-4096, -4096, 0, 0) {
		t.Errorf("a refused edit changed a hitbox: %v", got)
	}
}

func TestDuplicateAndDeleteCarryEventsAndHitboxes(t *testing.T) {
	t.Parallel()
	doc := draft(t)
	requireEdit(t, doc.AddEvent(0, 0, "step"))
	requireEdit(t, doc.AddHitbox(0, 0, "hit", image.Rect(1, 1, 3, 3)))
	requireEdit(t, doc.DuplicateFrame(0, 0))
	frames := doc.Clips()[0].Frames
	if !frames[1].Equal(frames[0]) || len(frames[1].Events) != 1 || len(frames[1].Hitboxes) != 1 {
		t.Fatalf("duplicate lost data: %+v", frames[1])
	}
	requireEdit(t, doc.RenameEvent(0, 1, 0, "dust"))
	requireEdit(t, doc.SetHitbox(0, 1, 0, "hit", image.Rect(2, 2, 4, 4)))
	if f := doc.Clips()[0].Frames[0]; f.Events[0] != "step" ||
		f.Hitboxes[0].Rect != image.Rect(1, 1, 3, 3) {
		t.Fatalf("editing the copy changed the original: %+v", f)
	}
	requireEdit(t, doc.DeleteFrame(0, 0))
	if f := doc.Clips()[0].Frames[0]; f.Events[0] != "dust" {
		t.Fatalf("deleting a frame kept the wrong data: %+v", f)
	}
}

func TestExportVersionFollowsEventsAndHitboxes(t *testing.T) {
	t.Parallel()
	png, json := fixture(t)
	doc := opened(t, png, json)
	if !bytes.Equal(export(t, doc), export(t, opened(t, png, export(t, doc)))) ||
		!strings.HasPrefix(string(export(t, doc)), `{"version":1,`) {
		t.Fatal("a version 1 file did not stay version 1")
	}
	before := export(t, doc)
	requireEdit(t, doc.AddEvent(0, 0, "step"))
	if !strings.HasPrefix(string(export(t, doc)), `{"version":2,`) {
		t.Fatal("an event did not make version 2")
	}
	requireEdit(t, doc.RemoveEvent(0, 0, 0))
	requireEdit(t, doc.AddHitbox(1, 2, "hit", image.Rect(0, 0, 4, 4)))
	if !strings.HasPrefix(string(export(t, doc)), `{"version":2,`) {
		t.Fatal("a hitbox did not make version 2")
	}
	requireEdit(t, doc.RemoveHitbox(1, 2, 0))
	if !bytes.Equal(export(t, doc), before) {
		t.Fatal("removing the last event and hitbox did not return to the original version 1 bytes")
	}
}
