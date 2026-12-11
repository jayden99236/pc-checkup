//go:build windows

package collect

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

// Only the Go standard library is used: Windows APIs are called through
// syscall, so the program builds into one .exe with no dependencies.
var (
	kernel32                 = syscall.NewLazyDLL("kernel32.dll")
	advapi32                 = syscall.NewLazyDLL("advapi32.dll")
	procGlobalMemoryStatusEx = kernel32.NewProc("GlobalMemoryStatusEx")
	procGetTickCount64       = kernel32.NewProc("GetTickCount64")
	procGetLogicalDrives     = kernel32.NewProc("GetLogicalDrives")
	procGetDriveTypeW        = kernel32.NewProc("GetDriveTypeW")
	procGetDiskFreeSpaceExW  = kernel32.NewProc("GetDiskFreeSpaceExW")
	procRegEnumValueW        = advapi32.NewProc("RegEnumValueW")
)

const (
	driveFixed       = 3   // DRIVE_FIXED from GetDriveTypeW
	errorNoMoreItems = 259 // ERROR_NO_MORE_ITEMS
)

// memoryStatusEx mirrors the Win32 MEMORYSTATUSEX struct.
type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

func collectPlatform(s *Snapshot) {
	s.OS = windowsVersion()
	s.CPU = regString(syscall.HKEY_LOCAL_MACHINE,
		`HARDWARE\DESCRIPTION\System\CentralProcessor\0`, "ProcessorNameString")
	s.CPU = strings.TrimSpace(s.CPU)

	var m memoryStatusEx
	m.Length = uint32(unsafe.Sizeof(m))
	if r, _, err := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&m))); r != 0 {
		s.MemTotal, s.MemAvailable = m.TotalPhys, m.AvailPhys
	} else {
		s.Notes = append(s.Notes, "Could not read memory: "+err.Error())
	}

	if ms, _, _ := procGetTickCount64.Call(); ms != 0 {
		s.UptimeSeconds = int64(ms / 1000)
	}

	collectDisks(s)

	scanTemp(s, os.TempDir(), filepath.Join(os.Getenv("SystemRoot"), "Temp"))

	collectStartup(s)
}

func windowsVersion() string {
	const key = `SOFTWARE\Microsoft\Windows NT\CurrentVersion`
	var hk syscall.Handle = syscall.HKEY_LOCAL_MACHINE
	name := regString(hk, key, "ProductName")
	if name == "" {
		return "Windows"
	}
	build := regString(hk, key, "CurrentBuild")
	// Windows 11 still reports "Windows 10" in ProductName; the build number
	// is the reliable way to tell them apart.
	if b, err := strconv.Atoi(build); err == nil && b >= 22000 {
		name = strings.Replace(name, "Windows 10", "Windows 11", 1)
	}
	if v := regString(hk, key, "DisplayVersion"); v != "" {
		name += " " + v
	}
	if build != "" {
		name += " (build " + build + ")"
	}
	return name
}

func collectDisks(s *Snapshot) {
	mask, _, _ := procGetLogicalDrives.Call()
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) == 0 {
			continue
		}
		root := string(rune('A'+i)) + `:\`
		p, _ := syscall.UTF16PtrFromString(root)
		if t, _, _ := procGetDriveTypeW.Call(uintptr(unsafe.Pointer(p))); t != driveFixed {
			continue // skip USB sticks, DVD drives and network shares
		}
		var freeToUser, total, totalFree uint64
		r, _, _ := procGetDiskFreeSpaceExW.Call(
			uintptr(unsafe.Pointer(p)),
			uintptr(unsafe.Pointer(&freeToUser)),
			uintptr(unsafe.Pointer(&total)),
			uintptr(unsafe.Pointer(&totalFree)),
		)
		if r == 0 || total == 0 {
			continue
		}
		s.Disks = append(s.Disks, Disk{Mount: root, Total: total, Free: totalFree})
	}
}

func collectStartup(s *Snapshot) {
	const run = `SOFTWARE\Microsoft\Windows\CurrentVersion\Run`
	const run32 = `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Run`
	keys := []struct {
		root  syscall.Handle
		path  string
		label string
	}{
		{syscall.HKEY_CURRENT_USER, run, `HKCU\...\Run`},
		{syscall.HKEY_LOCAL_MACHINE, run, `HKLM\...\Run`},
		{syscall.HKEY_LOCAL_MACHINE, run32, `HKLM\...\Run (32-bit)`},
	}
	for _, k := range keys {
		for name, cmd := range regValues(k.root, k.path) {
			s.Startup = append(s.Startup, StartupItem{Name: name, Command: cmd, Source: k.label})
		}
	}

	skipIni := func(name string) bool { return !strings.EqualFold(name, "desktop.ini") }
	listStartupFolder(s, filepath.Join(os.Getenv("APPDATA"),
		`Microsoft\Windows\Start Menu\Programs\Startup`), "Startup folder (user)", skipIni)
	listStartupFolder(s, filepath.Join(os.Getenv("ProgramData"),
		`Microsoft\Windows\Start Menu\Programs\StartUp`), "Startup folder (all users)", skipIni)
}

// regString reads one string value from the registry, or "" if it's missing.
func regString(root syscall.Handle, path, value string) string {
	h, err := openKey(root, path)
	if err != nil {
		return ""
	}
	defer syscall.RegCloseKey(h)

	name, _ := syscall.UTF16PtrFromString(value)
	var typ, size uint32
	if syscall.RegQueryValueEx(h, name, nil, &typ, nil, &size) != nil || size == 0 {
		return ""
	}
	buf := make([]uint16, size/2+1)
	if syscall.RegQueryValueEx(h, name, nil, &typ, (*byte)(unsafe.Pointer(&buf[0])), &size) != nil {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

// regValues returns every string value under a registry key, by name.
func regValues(root syscall.Handle, path string) map[string]string {
	out := map[string]string{}
	h, err := openKey(root, path)
	if err != nil {
		return out
	}
	defer syscall.RegCloseKey(h)

	for i := uint32(0); i < 1024; i++ { // a Run key never has this many entries

		name := make([]uint16, 16384) // max value name length
		nameLen := uint32(len(name))
		data := make([]uint16, 8192)
		dataLen := uint32(len(data) * 2)
		var typ uint32
		r, _, _ := procRegEnumValueW.Call(
			uintptr(h), uintptr(i),
			uintptr(unsafe.Pointer(&name[0])), uintptr(unsafe.Pointer(&nameLen)),
			0, uintptr(unsafe.Pointer(&typ)),
			uintptr(unsafe.Pointer(&data[0])), uintptr(unsafe.Pointer(&dataLen)),
		)
		if r != 0 { // ERROR_NO_MORE_ITEMS, or a value too big to care about
			if r == errorNoMoreItems {
				break
			}
			continue
		}
		if typ != syscall.REG_SZ && typ != syscall.REG_EXPAND_SZ {
			continue
		}
		out[syscall.UTF16ToString(name[:nameLen])] = syscall.UTF16ToString(data)
	}
	return out
}

func openKey(root syscall.Handle, path string) (syscall.Handle, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var h syscall.Handle
	if err := syscall.RegOpenKeyEx(root, p, 0, syscall.KEY_READ, &h); err != nil {
		return 0, fmt.Errorf("open %s: %w", path, err)
	}
	return h, nil
}
