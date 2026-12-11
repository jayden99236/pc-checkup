package check

import (
	"testing"
	"time"

	"github.com/jayden99236/pc-checkup/internal/collect"
)

func find(t *testing.T, fs []Finding, id string) Finding {
	t.Helper()
	for _, f := range fs {
		if f.ID == id {
			return f
		}
	}
	t.Fatalf("no finding with id %q", id)
	return Finding{}
}

func healthy() collect.Snapshot {
	return collect.Snapshot{
		MemTotal:      16 * gib,
		MemAvailable:  10 * gib,
		UptimeSeconds: int64(time.Hour / time.Second),
		Disks:         []collect.Disk{{Mount: `C:\`, Total: 500 * gib, Free: 300 * gib}},
		Temp:          collect.TempUsage{Paths: []string{"tmp"}, Bytes: 100 << 20, Files: 40},
		Startup:       make([]collect.StartupItem, 3),
	}
}

func TestHealthyMachineScores100(t *testing.T) {
	fs := Run(healthy())
	for _, f := range fs {
		if f.Severity != Good {
			t.Errorf("%s: got %s, want good", f.ID, f.Severity)
		}
	}
	if got := Score(fs); got != 100 {
		t.Errorf("score = %d, want 100", got)
	}
	if Label(100) != "Healthy" {
		t.Errorf("label = %q", Label(100))
	}
}

func TestSampleMachineNeedsWork(t *testing.T) {
	fs := Run(collect.Sample())
	cases := map[string]Severity{
		"ram-size":  Warn, // exactly 4 GB is not below the 4 GB "bad" line
		"ram-use":   Bad,
		"disk:C:\\": Bad, // 14 GB of 237 GB is under 10%
		"disk:D:\\": Good,
		"uptime":    Warn,
		"temp":      Warn,
		"startup":   Warn,
	}
	for id, want := range cases {
		if got := find(t, fs, id).Severity; got != want {
			t.Errorf("%s: got %s, want %s", id, got, want)
		}
	}
	if fs[0].Severity != Bad {
		t.Errorf("findings should be sorted worst first, first is %s", fs[0].Severity)
	}
	if got := Label(Score(fs)); got != "Needs work" {
		t.Errorf("label = %q, want Needs work", got)
	}
}

func TestThresholdEdges(t *testing.T) {
	s := healthy()
	s.MemTotal, s.MemAvailable = 3*gib, 1*gib
	s.Disks[0] = collect.Disk{Mount: "/", Total: 1000 * gib, Free: 4 * gib} // big disk, little left
	s.Startup = make([]collect.StartupItem, 16)
	s.Temp.Bytes = 6 * gib
	fs := Run(s)
	for _, id := range []string{"ram-size", "disk:/", "startup", "temp"} {
		if got := find(t, fs, id).Severity; got != Bad {
			t.Errorf("%s: got %s, want bad", id, got)
		}
	}
	if Score(fs) < 0 {
		t.Error("score must not go below 0")
	}
}

func TestSmallPartitionsAreIgnored(t *testing.T) {
	s := healthy()
	s.Disks = append(s.Disks,
		collect.Disk{Mount: "/boot/efi", Total: 500 << 20, Free: 10 << 20}, // tiny: skipped
		collect.Disk{Mount: "E:", Total: 32 * gib, Free: 4 * gib})          // 12% free, small drive: warn, not bad
	fs := Run(s)
	for _, f := range fs {
		if f.ID == "disk:/boot/efi" {
			t.Error("tiny partition should not be reported")
		}
	}
	if got := find(t, fs, "disk:E:").Severity; got != Warn {
		t.Errorf("E: got %s, want warn", got)
	}
}

func TestUnknownValuesAreSkipped(t *testing.T) {
	fs := Run(collect.Snapshot{})
	// With nothing collected, only the startup count (0) is reported.
	if len(fs) != 1 || fs[0].ID != "startup" {
		t.Fatalf("got %+v", fs)
	}
}

func TestFormatting(t *testing.T) {
	for in, want := range map[uint64]string{
		512:            "512 B",
		1536:           "1.5 KB",
		4 * gib:        "4.0 GB",
		237 * gib:      "237 GB",
		3 * 1024 * gib: "3.0 TB",
	} {
		if got := Bytes(in); got != want {
			t.Errorf("Bytes(%d) = %q, want %q", in, got, want)
		}
	}
	if got := Duration(25*time.Hour + 3*time.Minute); got != "1 day, 1 hour" {
		t.Errorf("Duration = %q", got)
	}
	if got := Duration(90 * time.Minute); got != "1 hour, 30 minutes" {
		t.Errorf("Duration = %q", got)
	}
}
