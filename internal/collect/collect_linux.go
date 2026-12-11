//go:build linux

package collect

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// Linux support exists mainly so the tool can be developed and tested on any
// machine, but the report is just as useful on a Linux desktop.

func collectPlatform(s *Snapshot) {
	s.OS = osRelease()
	s.CPU = cpuModel()

	mem := meminfo()
	s.MemTotal = mem["MemTotal"] * 1024
	s.MemAvailable = mem["MemAvailable"] * 1024
	if s.MemTotal == 0 {
		s.Notes = append(s.Notes, "Could not read /proc/meminfo.")
	}

	if b, err := os.ReadFile("/proc/uptime"); err == nil {
		if f := strings.Fields(string(b)); len(f) > 0 {
			if secs, err := strconv.ParseFloat(f[0], 64); err == nil {
				s.UptimeSeconds = int64(secs)
			}
		}
	}

	collectMounts(s)

	scanTemp(s, os.TempDir(), "/var/tmp")

	isDesktop := func(name string) bool { return strings.HasSuffix(name, ".desktop") }
	if home, err := os.UserHomeDir(); err == nil {
		listStartupFolder(s, filepath.Join(home, ".config", "autostart"), "~/.config/autostart", isDesktop)
	}
	listStartupFolder(s, "/etc/xdg/autostart", "/etc/xdg/autostart", isDesktop)
}

func osRelease() string {
	f, err := os.Open("/etc/os-release")
	if err != nil {
		return "Linux"
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if v, ok := strings.CutPrefix(sc.Text(), "PRETTY_NAME="); ok {
			return strings.Trim(v, `"`)
		}
	}
	return "Linux"
}

func cpuModel() string {
	f, err := os.Open("/proc/cpuinfo")
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if k, v, ok := strings.Cut(sc.Text(), ":"); ok && strings.TrimSpace(k) == "model name" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// meminfo returns /proc/meminfo values in kB.
func meminfo() map[string]uint64 {
	out := map[string]uint64{}
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return out
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), ":")
		if !ok {
			continue
		}
		fields := strings.Fields(v)
		if len(fields) == 0 {
			continue
		}
		if n, err := strconv.ParseUint(fields[0], 10, 64); err == nil {
			out[k] = n
		}
	}
	return out
}

// collectMounts lists real disk filesystems (not tmpfs, proc, overlays...).
func collectMounts(s *Snapshot) {
	f, err := os.Open("/proc/mounts")
	if err != nil {
		return
	}
	defer f.Close()
	real := map[string]bool{"ext2": true, "ext3": true, "ext4": true, "xfs": true,
		"btrfs": true, "vfat": true, "exfat": true, "ntfs": true, "ntfs3": true, "f2fs": true, "zfs": true}
	seenDev := map[string]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 3 || !real[f[2]] || seenDev[f[0]] {
			continue
		}
		mount := strings.ReplaceAll(f[1], `\040`, " ")
		if strings.HasPrefix(mount, "/boot") || strings.HasPrefix(mount, "/snap") {
			continue
		}
		var st syscall.Statfs_t
		if syscall.Statfs(mount, &st) != nil || st.Blocks == 0 {
			continue
		}
		seenDev[f[0]] = true
		bs := uint64(st.Bsize)
		s.Disks = append(s.Disks, Disk{Mount: mount, Total: st.Blocks * bs, Free: st.Bavail * bs})
	}
}
