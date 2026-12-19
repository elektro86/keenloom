package sysmon

import (
	"context"
	"testing"
	"time"
)

func TestParseProcStatCPU(t *testing.T) {
	raw := "cpu  1000 50 500 8000 200 10 40 0 0 0\ncpu0 500 25 250 4000 100 5 20 0 0 0\n"
	total, busy, ok := parseProcStatCPU(raw)
	if !ok {
		t.Fatal("expected ok=true")
	}
	if total != 9800 {
		t.Fatalf("total = %d, want 9800", total)
	}
	// idle(8000) + iowait(200) = 8200 => busy = 9800 - 8200 = 1600
	if busy != 1600 {
		t.Fatalf("busy = %d, want 1600", busy)
	}
}

func TestParsePIDStat_WithSpacesAndParens(t *testing.T) {
	raw := "4285 (qwdtt (worker) 1) S 4120 4120 4120 0 -1 4194304 100 0 0 0 120 35 0 0 20 0 8 0 12345 0 0"
	pid, ppid, comm, ticks, _, ok := parsePIDStat(raw)
	if !ok {
		t.Fatal("expected ok=true")
	}
	if pid != 4285 || ppid != 4120 {
		t.Fatalf("pid=%d ppid=%d, want 4285/4120", pid, ppid)
	}
	if comm != "qwdtt (worker) 1" {
		t.Fatalf("comm=%q", comm)
	}
	if ticks != 155 {
		t.Fatalf("ticks=%d, want 155", ticks)
	}
}

func TestParseStatusAndMemInfoAndLoadAvg(t *testing.T) {
	rss, ok := parseStatusRSSKB("Name:\tqwdtt-server\nVmSize:\t  123456 kB\nVmRSS:\t   10240 kB\n")
	if !ok || rss != 10240 {
		t.Fatalf("rss=%d ok=%v, want 10240", rss, ok)
	}

	tot, avail := parseMemInfoKB("MemTotal:       262144 kB\nMemFree:         65536 kB\nMemAvailable:   131072 kB\n")
	if tot != 262144 || avail != 131072 {
		t.Fatalf("mem=%d/%d, want 262144/131072", tot, avail)
	}

	la := parseLoadAvg("0.42 0.38 0.31 1/120 4321\n")
	if len(la) != 3 || la[0] != 0.42 || la[2] != 0.31 {
		t.Fatalf("loadAvg=%v", la)
	}
}

func TestCollectDescendantPIDs(t *testing.T) {
	all := map[int]rawProcStat{
		1:   {pid: 1, ppid: 0},
		100: {pid: 100, ppid: 1},
		101: {pid: 101, ppid: 100},
		102: {pid: 102, ppid: 101},
		200: {pid: 200, ppid: 1},
	}
	got := collectDescendantPIDs(100, all)
	if !got[100] || !got[101] || !got[102] || got[1] || got[200] {
		t.Fatalf("unexpected descendants: %v", got)
	}
}

func TestSampler_DeltaCalculation(t *testing.T) {
	calls := 0
	readings := []rawReading{
		{
			sysTotalTicks: 1000,
			sysBusyTicks:  200,
			memTotalKB:    262144, // 256 MB
			memAvailKB:    131072, // 128 MB
			loadAvg:       []float64{0.5, 0.4, 0.3},
			procs: map[int]rawProcStat{
				10: {pid: 10, ppid: 1, comm: "keenloom", ticks: 10, rssKB: 10240},      // 10 MB
				20: {pid: 20, ppid: 10, comm: "qwdtt-server", ticks: 50, rssKB: 15360}, // 15 MB
			},
		},
		{
			sysTotalTicks: 2000, // deltaTotal = 1000
			sysBusyTicks:  450,  // deltaBusy = 250 => 25.0%
			memTotalKB:    262144,
			memAvailKB:    131072,
			loadAvg:       []float64{0.6, 0.4, 0.3},
			procs: map[int]rawProcStat{
				10: {pid: 10, ppid: 1, comm: "keenloom", ticks: 20, rssKB: 10240},       // +10 => 1.0%
				20: {pid: 20, ppid: 10, comm: "qwdtt-server", ticks: 110, rssKB: 15360}, // +60 => 6.0%
			},
		},
	}

	now := time.Unix(1_700_000_000, 0)
	s := &Sampler{
		rootPID:     10,
		warmupDelay: 0,
		nowFn:       func() time.Time { return now },
		reportProcs: func() []ProcessRef {
			return []ProcessRef{
				{PID: 20, Component: "vk-turn", Role: "server", Name: "server-qwdtt (qWDTT)"},
			}
		},
		readFn: func(_ int, _ []int, _ map[int]rawProcStat) (rawReading, error) {
			idx := calls
			if idx >= len(readings) {
				idx = len(readings) - 1
			}
			calls++
			return readings[idx], nil
		},
	}

	snap := s.Sample(context.Background())
	if snap.RouterCPUPct != 25.0 {
		t.Fatalf("RouterCPUPct = %.1f, want 25.0", snap.RouterCPUPct)
	}
	if snap.KeenloomCPUPct != 7.0 {
		t.Fatalf("KeenloomCPUPct = %.1f, want 7.0", snap.KeenloomCPUPct)
	}
	if snap.KeenloomRSSMB != 25.0 {
		t.Fatalf("KeenloomRSSMB = %.1f, want 25.0", snap.KeenloomRSSMB)
	}
	if len(snap.Processes) != 2 {
		t.Fatalf("processes count = %d, want 2", len(snap.Processes))
	}
	if snap.Processes[0].PID != 10 || snap.Processes[0].Name != "keenloom (панель)" {
		t.Fatalf("first process = %+v", snap.Processes[0])
	}
	if snap.Processes[1].PID != 20 || snap.Processes[1].Name != "server-qwdtt (qWDTT)" || snap.Processes[1].CPUPct != 6.0 {
		t.Fatalf("second process = %+v", snap.Processes[1])
	}
}
