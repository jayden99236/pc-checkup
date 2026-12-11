// pc-checkup reads a computer's health (memory, disk space, uptime, temp
// files, startup programs) and writes a one-page report you can hand to a
// customer. It only reads; it never changes anything on the machine.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/jayden99236/pc-checkup/internal/collect"
	"github.com/jayden99236/pc-checkup/internal/report"
)

// version is set at build time: go build -ldflags "-X main.version=v1.0.0"
var version = "dev"

func main() {
	out := flag.String("o", "", "where to save the HTML report (default: pc-checkup-<computer>-<date>.html)")
	brand := flag.String("brand", "", `business name shown on the report, e.g. "SpeedFix PC Care"`)
	jsonOut := flag.String("json", "", `also save the raw results as JSON ("-" prints them)`)
	sample := flag.Bool("sample", false, "use made-up demo data instead of this computer")
	open := flag.Bool("open", false, "open the report in the browser when done")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "pc-checkup %s: a read-only health check that writes a one-page report.\n\nUsage:\n  pc-checkup [flags]\n\nFlags:\n", version)
		flag.PrintDefaults()
	}
	flag.Parse()

	if *showVersion {
		fmt.Println("pc-checkup", version)
		return
	}

	var snap collect.Snapshot
	if *sample {
		snap = collect.Sample()
	} else {
		fmt.Fprintln(os.Stderr, "Checking this computer (the temp folder scan can take a moment)...")
		snap = collect.Collect()
	}
	data := report.New(snap, *brand, version)

	if *jsonOut == "-" {
		if err := report.JSON(os.Stdout, data); err != nil {
			fail(err)
		}
		return
	}

	report.Text(os.Stdout, data)

	path := *out
	if path == "" {
		path = fmt.Sprintf("pc-checkup-%s-%s.html", safeName(snap.Hostname), snap.CollectedAt.Format("2006-01-02"))
	}
	if err := writeFile(path, func(f *os.File) error { return report.HTML(f, data) }); err != nil {
		fail(err)
	}
	abs, _ := filepath.Abs(path)
	fmt.Println("\nReport saved to", abs)

	if *jsonOut != "" {
		if err := writeFile(*jsonOut, func(f *os.File) error { return report.JSON(f, data) }); err != nil {
			fail(err)
		}
	}

	if *open {
		openInBrowser(abs)
	} else if ownConsole() {
		// Double-clicked from Explorer: show the report, and keep the console
		// open long enough to read the summary.
		openInBrowser(abs)
		time.Sleep(3 * time.Second)
	}
}

func writeFile(path string, write func(*os.File) error) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := write(f); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// safeName keeps a hostname usable in a file name.
func safeName(s string) string {
	if s == "" {
		return "computer"
	}
	return strings.Map(func(r rune) rune {
		if r == '-' || r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			return r
		}
		return '_'
	}, s)
}

func openInBrowser(path string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", path)
	case "darwin":
		cmd = exec.Command("open", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	_ = cmd.Start()
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "pc-checkup:", err)
	os.Exit(1)
}
