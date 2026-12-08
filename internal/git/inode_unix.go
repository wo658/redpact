//go:build unix

package git

import (
	"io/fs"
	"syscall"
)

// inodeOf tells a file renamed over another from the one it replaced.
func inodeOf(info fs.FileInfo) uint64 {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return uint64(st.Ino) //nolint:unconvert // Ino is uint32 on some systems
	}
	return 0
}
