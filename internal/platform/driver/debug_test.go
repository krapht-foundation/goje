package driver

import "testing"

func TestDebugRequested(t *testing.T) {
	for search, want := range map[string]bool{
		"": false, "?": false, "?debug=1": true, "?room=a&debug=1": true,
		"?debug=0": false, "?debug": false, "?debug=true": false, "?debug=1;x": false, "?xdebug=1": false,
	} {
		if got := DebugRequested(search); got != want {
			t.Errorf("DebugRequested(%q) = %v, want %v", search, got, want)
		}
	}
}
