//go:build !unix

package git

import "io/fs"

// inodeOf has no inode to give here; times and sizes still tell changes.
func inodeOf(fs.FileInfo) uint64 { return 0 }
