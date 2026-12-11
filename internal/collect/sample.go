package collect

import "time"

const gib = 1 << 30

// Sample returns a made-up snapshot of a typical slow laptop. It powers the
// -sample flag, the README screenshot and the tests, so the report can be
// shown without exposing anyone's real machine.
func Sample() Snapshot {
	return Snapshot{
		Hostname:      "DEMO-LAPTOP",
		OS:            "Windows 10 Home 22H2 (build 19045)",
		CPU:           "Intel(R) Core(TM) i3-7020U CPU @ 2.30GHz",
		Cores:         4,
		MemTotal:      4 * gib,
		MemAvailable:  380 << 20, // about 0.37 GB, so about 91% in use
		UptimeSeconds: int64((23*24 + 5) * time.Hour / time.Second),
		Disks: []Disk{
			{Mount: `C:\`, Total: 237 * gib, Free: 14 * gib},
			{Mount: `D:\`, Total: 931 * gib, Free: 402 * gib},
		},
		Temp: TempUsage{
			Paths: []string{`C:\Users\demo\AppData\Local\Temp`, `C:\Windows\Temp`},
			Bytes: 3482 << 20, // about 3.4 GB
			Files: 18_412,
		},
		Startup: []StartupItem{
			{Name: "OneDrive", Source: `HKCU\...\Run`},
			{Name: "Spotify", Source: `HKCU\...\Run`},
			{Name: "Discord", Source: `HKCU\...\Run`},
			{Name: "Steam", Source: `HKCU\...\Run`},
			{Name: "EpicGamesLauncher", Source: `HKCU\...\Run`},
			{Name: "Microsoft Teams", Source: `HKCU\...\Run`},
			{Name: "Zoom", Source: `HKCU\...\Run`},
			{Name: "AdobeGCInvoker-1.0", Source: `HKLM\...\Run`},
			{Name: "SecurityHealth", Source: `HKLM\...\Run`},
			{Name: "RtkAudUService", Source: `HKLM\...\Run`},
			{Name: "iTunesHelper", Source: `HKLM\...\Run`},
			{Name: "CCleaner Smart Cleaning", Source: `HKLM\...\Run`},
			{Name: "uTorrent.lnk", Source: "Startup folder (user)"},
			{Name: "Send to OneNote.lnk", Source: "Startup folder (user)"},
		},
		CollectedAt: time.Date(2026, 12, 11, 14, 0, 0, 0, time.UTC),
	}
}
