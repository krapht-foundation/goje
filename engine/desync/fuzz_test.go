package desync_test

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/krapht-foundation/goje/engine/desync"
)

func FuzzDecodeReport(f *testing.F) {
	f.Add([]byte(baseReport))
	f.Add([]byte(`{}`))
	f.Add(encodeSeed())
	f.Fuzz(func(t *testing.T, data []byte) {
		r, err := desync.DecodeReport(bytes.NewReader(data))
		if err != nil {
			return
		}
		var b bytes.Buffer
		if werr := desync.EncodeReport(&b, r); werr != nil {
			t.Fatalf("a report that was read cannot be written: %v", werr)
		}
		again, err := desync.DecodeReport(&b)
		if err != nil {
			t.Fatalf("a report that was written cannot be read: %v", err)
		}
		if !reflect.DeepEqual(r, again) {
			t.Fatalf("rewritten report differs:\n%+v\n%+v", r, again)
		}
	})
}

func encodeSeed() []byte {
	r, _ := desync.DecodeReport(strings.NewReader(baseReport))
	var b bytes.Buffer
	_ = desync.EncodeReport(&b, r)
	return b.Bytes()
}
