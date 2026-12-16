//go:build !embedweb

package web

import "io/fs"

// DistFS returns nil in non-embedded builds; use --static-dir or build with -tags embedweb.
func DistFS() fs.FS {
	return nil
}
