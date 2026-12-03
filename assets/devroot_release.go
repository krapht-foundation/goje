//go:build !goje_dev

package assets

import "io/fs"

func devRoot() (fs.FS, bool) { return nil, false }
