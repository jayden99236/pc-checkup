// Package report renders findings as a one-page HTML report, a short
// console summary, or JSON.
package report

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"math"
	"strings"

	"github.com/jayden99236/pc-checkup/internal/check"
	"github.com/jayden99236/pc-checkup/internal/collect"
)

//go:embed template.html
var pageHTML string

var page = template.Must(template.New("report").Funcs(template.FuncMap{
	"bytes":    check.Bytes,
	"duration": check.Duration,
	"usedPct": func(d collect.Disk) int {
		if d.Total == 0 {
			return 0
		}
		return int((d.Total - d.Free) * 100 / d.Total)
	},
	"memUsedPct": func(s collect.Snapshot) int {
		if s.MemTotal == 0 || s.MemAvailable > s.MemTotal {
			return 0
		}
		return int((s.MemTotal - s.MemAvailable) * 100 / s.MemTotal)
	},
	// ring returns the SVG stroke offset that draws a score ring.
	"ring": func(score int) string {
		c := 2 * math.Pi * 52
		return fmt.Sprintf("%.1f", c*(1-float64(score)/100))
	},
	"circ": func() string { return fmt.Sprintf("%.1f", 2*math.Pi*52) },
}).Parse(pageHTML))

// Data is everything a report shows.
type Data struct {
	Brand    string
	Version  string
	Snapshot collect.Snapshot
	Findings []check.Finding
	Score    int
	Label    string
}

// New builds report data from a snapshot.
func New(s collect.Snapshot, brand, version string) Data {
	f := check.Run(s)
	score := check.Score(f)
	return Data{Brand: brand, Version: version, Snapshot: s, Findings: f, Score: score, Label: check.Label(score)}
}

// Tone maps the score to a colour name used by the page's CSS.
func (d Data) Tone() string {
	switch {
	case d.Score >= 85:
		return "good"
	case d.Score >= 60:
		return "warn"
	default:
		return "bad"
	}
}

// Problems counts findings that need action.
func (d Data) Problems() int {
	n := 0
	for _, f := range d.Findings {
		if f.Severity != check.Good {
			n++
		}
	}
	return n
}

// HTML writes the self-contained report page.
func HTML(w io.Writer, d Data) error { return page.Execute(w, d) }

// JSON writes the snapshot and findings for other tools to use.
func JSON(w io.Writer, d Data) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(struct {
		Version  string           `json:"version"`
		Score    int              `json:"score"`
		Label    string           `json:"label"`
		Snapshot collect.Snapshot `json:"snapshot"`
		Findings []check.Finding  `json:"findings"`
	}{d.Version, d.Score, d.Label, d.Snapshot, d.Findings})
}

// Text writes a short summary for the console.
func Text(w io.Writer, d Data) {
	s := d.Snapshot
	fmt.Fprintf(w, "%s  |  %s\n", s.Hostname, s.OS)
	fmt.Fprintf(w, "Score: %d/100 (%s)\n\n", d.Score, d.Label)
	marks := map[check.Severity]string{check.Good: "  OK ", check.Warn: " WARN", check.Bad: "  BAD"}
	for _, f := range d.Findings {
		fmt.Fprintf(w, "%s  %-24s %s\n", marks[f.Severity], f.Title, f.Detail)
	}
	if len(s.Notes) > 0 {
		fmt.Fprintf(w, "\nNotes:\n  %s\n", strings.Join(s.Notes, "\n  "))
	}
}
