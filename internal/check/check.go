// Package check turns a snapshot into plain-language findings and a score.
//
// Every rule is a small function with its thresholds in one place, so they
// are easy to read, test and tune.
package check

import (
	"fmt"
	"sort"
	"time"

	"github.com/jayden99236/pc-checkup/internal/collect"
)

// Severity says how urgent a finding is.
type Severity int

const (
	Good Severity = iota
	Warn
	Bad
)

func (s Severity) String() string {
	return [...]string{"good", "warn", "bad"}[s]
}

// MarshalText makes severities read as words in JSON output.
func (s Severity) MarshalText() ([]byte, error) { return []byte(s.String()), nil }

// Finding is one result shown in the report.
type Finding struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Severity Severity `json:"severity"`
	Detail   string   `json:"detail"`
	Advice   string   `json:"advice,omitempty"`
}

const gib = 1 << 30

// Thresholds. Tuned for the kind of Windows laptops people bring in for
// "it's so slow" repairs.
const (
	ramMinBad      = 4 * gib // less than this: Bad
	ramMinWarn     = 8 * gib // less than this: Warn
	ramUsedWarnPct = 80
	ramUsedBadPct  = 90
	diskFreeWarn   = 20      // percent
	diskFreeBad    = 10      // percent
	diskFreeBadAbs = 5 * gib // ...but only on drives of at least diskBigDrive
	diskBigDrive   = 64 * gib
	diskIgnore     = 1 * gib // smaller than this is a system or recovery partition
	uptimeWarn     = 7 * 24 * time.Hour
	tempWarn       = 1 * gib
	tempBad        = 5 * gib
	startupWarn    = 8
	startupBad     = 15
)

// Run applies every rule and returns the findings, worst first.
func Run(s collect.Snapshot) []Finding {
	var out []Finding
	for _, rule := range []func(collect.Snapshot) []Finding{
		memorySize, memoryUse, disks, uptime, temp, startup,
	} {
		out = append(out, rule(s)...)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Severity > out[j].Severity })
	return out
}

// Score starts at 100 and takes points off for each problem.
func Score(findings []Finding) int {
	score := 100
	for _, f := range findings {
		switch f.Severity {
		case Warn:
			score -= 8
		case Bad:
			score -= 20
		}
	}
	if score < 0 {
		score = 0
	}
	return score
}

// Label gives a score a one-word verdict.
func Label(score int) string {
	switch {
	case score >= 85:
		return "Healthy"
	case score >= 60:
		return "Needs attention"
	default:
		return "Needs work"
	}
}

func memorySize(s collect.Snapshot) []Finding {
	if s.MemTotal == 0 {
		return nil
	}
	f := Finding{ID: "ram-size", Title: "Installed memory", Detail: Bytes(s.MemTotal) + " of RAM installed."}
	switch {
	case s.MemTotal < ramMinBad:
		f.Severity = Bad
		f.Advice = "This is too little for Windows 10 or 11 with a browser open. Upgrading to 8 GB is the single biggest speed-up if the laptop allows it."
	case s.MemTotal < ramMinWarn:
		f.Severity = Warn
		f.Advice = "Fine for light use, but slow with many browser tabs. 8 GB or more is recommended."
	}
	return []Finding{f}
}

func memoryUse(s collect.Snapshot) []Finding {
	if s.MemTotal == 0 || s.MemAvailable > s.MemTotal {
		return nil
	}
	used := pct(s.MemTotal-s.MemAvailable, s.MemTotal)
	f := Finding{ID: "ram-use", Title: "Memory in use",
		Detail: fmt.Sprintf("%d%% in use (%s free) when the check ran.", used, Bytes(s.MemAvailable))}
	switch {
	case used >= ramUsedBadPct:
		f.Severity = Bad
		f.Advice = "Windows is likely swapping to disk. Close unused programs and cut down startup apps."
	case used >= ramUsedWarnPct:
		f.Severity = Warn
		f.Advice = "Memory is getting tight. Check Task Manager for programs using a lot of it."
	}
	return []Finding{f}
}

func disks(s collect.Snapshot) []Finding {
	var out []Finding
	for _, d := range s.Disks {
		if d.Total < diskIgnore {
			continue
		}
		free := pct(d.Free, d.Total)
		f := Finding{ID: "disk:" + d.Mount, Title: "Free space on " + d.Mount,
			Detail: fmt.Sprintf("%s free of %s (%d%%).", Bytes(d.Free), Bytes(d.Total), free)}
		switch {
		case free < diskFreeBad || (d.Total >= diskBigDrive && d.Free < diskFreeBadAbs):
			f.Severity = Bad
			f.Advice = "Almost full. Updates can fail and the PC slows down. Clear temp files, empty the Recycle Bin and move photos or videos off this drive."
		case free < diskFreeWarn:
			f.Severity = Warn
			f.Advice = "Getting full. Run Disk Cleanup and remove programs that aren't used."
		}
		out = append(out, f)
	}
	return out
}

func uptime(s collect.Snapshot) []Finding {
	if s.UptimeSeconds <= 0 {
		return nil
	}
	f := Finding{ID: "uptime", Title: "Time since restart", Detail: "Running for " + Duration(s.Uptime()) + "."}
	if s.Uptime() > uptimeWarn {
		f.Severity = Warn
		f.Advice = "Restart the PC. Fast Startup means \"Shut down\" doesn't fully reset Windows, so a restart clears leaks and finishes updates."
	}
	return []Finding{f}
}

func temp(s collect.Snapshot) []Finding {
	if len(s.Temp.Paths) == 0 {
		return nil
	}
	f := Finding{ID: "temp", Title: "Temporary files",
		Detail: fmt.Sprintf("%s in %d files.", Bytes(s.Temp.Bytes), s.Temp.Files)}
	switch {
	case s.Temp.Bytes >= tempBad:
		f.Severity = Bad
		f.Advice = "A lot of wasted space. Clear it with Disk Cleanup or Settings > Storage > Temporary files."
	case s.Temp.Bytes >= tempWarn:
		f.Severity = Warn
		f.Advice = "Safe to clear with Settings > Storage > Temporary files."
	}
	return []Finding{f}
}

func startup(s collect.Snapshot) []Finding {
	n := len(s.Startup)
	f := Finding{ID: "startup", Title: "Startup programs", Detail: fmt.Sprintf("%d programs start automatically.", n)}
	switch {
	case n > startupBad:
		f.Severity = Bad
		f.Advice = "Too many. Turn off the ones not needed at sign-in in Task Manager > Startup apps."
	case n > startupWarn:
		f.Severity = Warn
		f.Advice = "Some of these can probably be turned off in Task Manager > Startup apps to speed up sign-in."
	}
	return []Finding{f}
}

func pct(part, whole uint64) int {
	if whole == 0 {
		return 0
	}
	return int(part * 100 / whole)
}

// Bytes formats a size the way Windows Explorer does (1 GB = 1024 MB).
func Bytes(b uint64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := uint64(unit), 0
	for n := b / unit; n >= unit && exp < 4; n /= unit {
		div *= unit
		exp++
	}
	v := float64(b) / float64(div)
	suffix := []string{"KB", "MB", "GB", "TB", "PB"}[exp]
	if v >= 100 {
		return fmt.Sprintf("%.0f %s", v, suffix)
	}
	return fmt.Sprintf("%.1f %s", v, suffix)
}

// Duration formats an uptime like "23 days, 5 hours".
func Duration(d time.Duration) string {
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	mins := int(d.Minutes()) % 60
	plural := func(n int, w string) string {
		if n == 1 {
			return fmt.Sprintf("%d %s", n, w)
		}
		return fmt.Sprintf("%d %ss", n, w)
	}
	switch {
	case days > 0:
		return plural(days, "day") + ", " + plural(hours, "hour")
	case hours > 0:
		return plural(hours, "hour") + ", " + plural(mins, "minute")
	default:
		return plural(mins, "minute")
	}
}
