//go:build !windows && !linux

package collect

import (
	"os"
	"runtime"
)

// On other systems (macOS, BSD) only the basics are collected for now.
func collectPlatform(s *Snapshot) {
	s.OS = runtime.GOOS
	s.Notes = append(s.Notes, "Memory, disk and startup checks are only built for Windows and Linux so far.")
	scanTemp(s, os.TempDir())
}
