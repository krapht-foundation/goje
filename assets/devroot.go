package assets

import "io/fs"

// DevRoot returns a file system that reads a development build's assets from outside the binary,
// and true. On desktop it is [os.DirFS] of the directory in the environment variable GOJE_ASSETS.
// In the browser it is a read-only file system over HTTP for the same-origin path in the page's
// assets query parameter, which must match /[A-Za-z0-9._/-]* and have no ".." segment and no
// leading "//". It returns nil and false when that is not set, and always in a build without the
// build tag goje_dev, whatever the environment or the page says.
func DevRoot() (fs.FS, bool) { return devRoot() }
