// Package collect gathers a read-only snapshot of a computer's health:
// memory, disks, uptime, temp files and startup programs.
//
// Each operating system has its own file (collect_windows.go,
// collect_linux.go, collect_other.go). Nothing here changes the machine.
package collect

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// Snapshot is everything pc-checkup knows about one machine at one moment.
type Snapshot struct {
	Hostname      string        `json:"hostname"`
	OS            string        `json:"os"`
	CPU           string        `json:"cpu"`
	Cores         int           `json:"cores"`
	MemTotal      uint64        `json:"mem_total_bytes"`
	MemAvailable  uint64        `json:"mem_available_bytes"`
	UptimeSeconds int64         `json:"uptime_seconds"`
	Disks         []Disk        `json:"disks"`
	Temp          TempUsage     `json:"temp"`
	Startup       []StartupItem `json:"startup"`
	CollectedAt   time.Time     `json:"collected_at"`
	// Notes lists anything that could not be read, so the report can say so
	// instead of silently showing zeros.
	Notes []string `json:"notes,omitempty"`
}

// Disk is one fixed drive or mounted filesystem.
type Disk struct {
	Mount string `json:"mount"`
	Total uint64 `json:"total_bytes"`
	Free  uint64 `json:"free_bytes"`
}

// TempUsage is how much space the temp folders take up.
type TempUsage struct {
	Paths []string `json:"paths"`
	Bytes uint64   `json:"bytes"`
	Files int      `json:"files"`
}

// StartupItem is a program that starts automatically when the user signs in.
type StartupItem struct {
	Name    string `json:"name"`
	Command string `json:"command,omitempty"`
	Source  string `json:"source"`
}

// Uptime returns how long the machine has been running.
func (s Snapshot) Uptime() time.Duration {
	return time.Duration(s.UptimeSeconds) * time.Second
}

// Collect reads the current machine. It never fails as a whole: anything it
// cannot read is recorded in Snapshot.Notes.
func Collect() Snapshot {
	s := Snapshot{
		Cores:       runtime.NumCPU(),
		CollectedAt: time.Now(),
	}
	if h, err := os.Hostname(); err == nil {
		s.Hostname = h
	}
	collectPlatform(&s)
	return s
}

// maxTempFiles stops a temp scan on a badly cluttered machine from taking
// minutes. The report says when the limit was hit.
const maxTempFiles = 500_000

// scanTemp adds up the size of every file under the given folders.
// Folders that don't exist or can't be read are skipped.
func scanTemp(s *Snapshot, dirs ...string) {
	seen := map[string]bool{}
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		abs, err := filepath.Abs(dir)
		if err != nil || seen[abs] {
			continue
		}
		if _, err := os.Stat(abs); err != nil {
			continue
		}
		seen[abs] = true
		s.Temp.Paths = append(s.Temp.Paths, abs)
		_ = filepath.WalkDir(abs, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				// Locked or protected files are normal in temp folders.
				if d != nil && d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if s.Temp.Files >= maxTempFiles {
				return fs.SkipAll
			}
			if d.Type().IsRegular() {
				if info, err := d.Info(); err == nil {
					s.Temp.Bytes += uint64(info.Size())
					s.Temp.Files++
				}
			}
			return nil
		})
	}
	if s.Temp.Files >= maxTempFiles {
		s.Notes = append(s.Notes, "Temp scan stopped after 500,000 files, so the real total is higher.")
	}
}

// listStartupFolder adds every file in a startup folder as a startup item.
func listStartupFolder(s *Snapshot, dir, source string, keep func(name string) bool) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() || !keep(e.Name()) {
			continue
		}
		s.Startup = append(s.Startup, StartupItem{
			Name:    e.Name(),
			Command: filepath.Join(dir, e.Name()),
			Source:  source,
		})
	}
}
