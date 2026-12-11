# pc-checkup

[![CI](https://github.com/jayden99236/pc-checkup/actions/workflows/ci.yml/badge.svg)](https://github.com/jayden99236/pc-checkup/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/Go-1.22+-00ADD8?logo=go&logoColor=white)
![Dependencies](https://img.shields.io/badge/dependencies-none-brightgreen)
![License](https://img.shields.io/badge/license-MIT-blue)

**A one-file Windows health check that turns "my PC is slow" into a clear, printable report.**

Run it from a USB stick on any Windows PC. In a few seconds it checks memory, disk space, uptime, temp files and startup programs, gives the machine a score out of 100, and writes a one-page report with plain-English advice that a customer can actually read.

It only **reads**. Nothing on the computer is changed, deleted or installed.

*See the report for a typical slow laptop in [docs/sample-report.html](docs/sample-report.html), or make your own with `pc-checkup -sample`.*

## Why I built it

I run a small PC speed-up service. Every job starts the same way: open Task Manager, check the disk, count the startup apps, then try to explain it all to the owner. `pc-checkup` does that first ten minutes in one double-click and leaves a report the customer can keep, so they can see what was wrong before and after the work.

## What it checks

| Check | Flags a problem when | Why it matters |
| --- | --- | --- |
| Installed memory | under 8 GB (bad under 4 GB) | The biggest cause of slow Windows 10/11 laptops |
| Memory in use | over 80% (bad over 90%) | Windows starts swapping to disk |
| Free space per drive | under 20% (bad under 10%) | Full drives slow down and break updates |
| Time since restart | over 7 days | Fast Startup means "Shut down" never fully resets Windows |
| Temp files | over 1 GB (bad over 5 GB) | Wasted space that's safe to clear |
| Startup programs | more than 8 (bad over 15) | Slow sign-in and background memory use |

Each problem takes points off the score (8 for a warning, 20 for a serious one). Thresholds live in one block at the top of [`internal/check/check.go`](internal/check/check.go), so they're easy to tune.

## Usage

Download `pc-checkup-windows-64bit.exe` from [Releases](https://github.com/jayden99236/pc-checkup/releases) (there's a 32-bit build for older PCs), then either:

- **Double-click it.** It runs the checks, saves the report next to the program and opens it in the browser.
- **Run it from a terminal** for more control:

```text
pc-checkup                           check this PC, save pc-checkup-<computer>-<date>.html
pc-checkup -brand "SpeedFix PC Care" put your business name on the report
pc-checkup -o before.html -open      choose the file name and open it when done
pc-checkup -json results.json        also save the raw results for other tools
pc-checkup -json -                   print the results as JSON only
pc-checkup -sample                   use made-up demo data (for screenshots)
```

The console also prints a quick summary:

```text
DEMO-LAPTOP  |  Windows 10 Home 22H2 (build 19045)
Score: 28/100 (Needs work)

  BAD  Memory in use            90% in use (380 MB free) when the check ran.
  BAD  Free space on C:\        14.0 GB free of 237 GB (5%).
 WARN  Installed memory         4.0 GB of RAM installed.
 WARN  Time since restart       Running for 23 days, 5 hours.
 WARN  Temporary files          3.4 GB in 18412 files.
 WARN  Startup programs         14 programs start automatically.
  OK   Free space on D:\        402 GB free of 931 GB (43%).
```

## Build from source

You need [Go 1.22 or newer](https://go.dev/dl/).

```sh
git clone https://github.com/jayden99236/pc-checkup
cd pc-checkup
go test ./...
go run . -sample -open

# Build the Windows program from any OS:
GOOS=windows GOARCH=amd64 go build -ldflags "-s -w" -o pc-checkup.exe .
```

Pushing a tag such as `v1.0.0` makes GitHub Actions build the Windows and Linux programs and attach them to a release.

## How it works

```text
main.go                  flags, file output, opens the browser
internal/collect/        reads the machine (one file per OS)
  collect_windows.go     Win32 calls and the registry, through Go's syscall package
  collect_linux.go       /proc, statfs and autostart folders
  sample.go              the demo machine used by -sample and the tests
internal/check/          turns a snapshot into findings and a score
internal/report/         HTML (embedded template), console text and JSON
```

A few decisions worth knowing:

- **No dependencies.** Windows APIs (`GlobalMemoryStatusEx`, `GetDiskFreeSpaceExW`, `RegEnumValueW`...) are called through the standard library's `syscall` package, so the whole tool is one ~3.5 MB `.exe` with nothing to install.
- **Collecting and judging are separate.** `collect` only gathers facts; `check` only applies rules. That's why the rules can be tested with plain structs, without a Windows machine.
- **Windows 11 detection.** Windows 11 still calls itself "Windows 10" in the registry, so the build number (22000+) is used to tell them apart.
- **Double-click detection.** `GetConsoleProcessList` tells whether the program has its own console window (double-clicked) or shares one with a terminal, so it only auto-opens the report when that's what the user expects.
- **Safe output.** The report is a single self-contained HTML file with no scripts or external files. Startup entries come from the machine, so the template escapes them.
- **Tested on real Windows.** CI runs the tests and a real check on both `ubuntu-latest` and `windows-latest`.

## Limitations

- Startup apps that were turned off in Task Manager are still listed, because Windows keeps the entry and only marks it disabled.
- Disk health (SMART) and SSD vs. hard drive aren't checked yet.
- On macOS only the temp folder check runs so far.

## Ideas for next versions

- Compare a "before" and "after" JSON file and show what improved
- Flag a hard drive (HDD) as the system drive, the most common cause of slow boots
- Check Windows Update status and battery wear

## License

[MIT](LICENSE)
