package report

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/jayden99236/pc-checkup/internal/collect"
)

func TestHTMLShowsFindingsAndEscapes(t *testing.T) {
	s := collect.Sample()
	s.Startup = append(s.Startup, collect.StartupItem{Name: "<script>alert(1)</script>", Source: "test"})
	var buf bytes.Buffer
	if err := HTML(&buf, New(s, "SpeedFix PC Care", "v1.0.0")); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{"SpeedFix PC Care", "DEMO-LAPTOP", "Needs work", "Free space on C:", "Startup programs", "v1.0.0"} {
		if !strings.Contains(out, want) {
			t.Errorf("report is missing %q", want)
		}
	}
	// A startup entry's name comes from the machine, so it must be escaped.
	if strings.Contains(out, "<script>alert(1)") {
		t.Error("startup item name was not HTML-escaped")
	}
}

func TestJSONUsesWordsForSeverity(t *testing.T) {
	var buf bytes.Buffer
	if err := JSON(&buf, New(collect.Sample(), "", "dev")); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Score    int
		Findings []struct{ Severity string }
	}
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Findings[0].Severity != "bad" {
		t.Errorf("first severity = %q, want bad", got.Findings[0].Severity)
	}
}

func TestTextSummary(t *testing.T) {
	var buf bytes.Buffer
	Text(&buf, New(collect.Sample(), "", "dev"))
	if !strings.Contains(buf.String(), "Score:") || !strings.Contains(buf.String(), "BAD") {
		t.Errorf("unexpected summary:\n%s", buf.String())
	}
}
