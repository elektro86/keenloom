package sysmon

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"
)

func procWriter(t testing.TB, dir string) func(int, int) {
	return func(pid, parent int) {
		path := fmt.Sprintf("%s/%d", dir, pid)
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
		stat := fmt.Sprintf("%d (worker) S %d 1 1 0 -1 0 0 0 0 0 120 35 0 0 20 0 8 0 12345 0 0", pid, parent)
		if err := os.WriteFile(path+"/stat", []byte(stat), 0600); err != nil {
			t.Fatal(err)
		}
	}
}
func BenchmarkPhaseOneProcFS(b *testing.B) {
	dir := b.TempDir()
	write := procWriter(b, dir)
	write(10, 1)
	write(11, 10)
	for pid := 100; pid < 248; pid++ {
		write(pid, 1)
	}
	first, _ := readProcFS(dir, 10, nil, nil)
	for _, tc := range []struct {
		name  string
		known map[int]rawProcStat
	}{{"Full", nil}, {"Known", first.procs}} {
		b.Run(tc.name, func(b *testing.B) {
			for b.Loop() {
				snapshot, _ := readProcFS(dir, 10, nil, tc.known)
				if len(snapshot.procs) != 2 {
					b.Fatal(snapshot.procs)
				}
			}
		})
	}
}

func TestProcFSRefresh(t *testing.T) {
	dir := t.TempDir()
	write := procWriter(t, dir)
	write(10, 1)
	write(11, 10)
	write(12, 11)
	write(20, 1)
	first, _ := readProcFS(dir, 10, nil, nil)
	if len(first.procs) != 3 || first.procs[12].ticks != 155 {
		t.Fatal(first.procs)
	}
	write(11, 1)
	write(13, 10)
	fast, _ := readProcFS(dir, 10, []int{20}, first.procs)
	if len(fast.procs) != 2 || fast.procs[20].pid != 20 || fast.procs[10].pid != 10 {
		t.Fatal(fast.procs)
	}
	full, _ := readProcFS(dir, 10, nil, nil)
	if len(full.procs) != 2 || full.procs[13].pid != 13 {
		t.Fatal(full.procs)
	}
	if err := os.Remove(dir + "/13/stat"); err != nil {
		t.Fatal(err)
	}
	last, _ := readProcFS(dir, 10, nil, full.procs)
	if len(last.procs) != 1 {
		t.Fatal(last.procs)
	}
}

func TestSamplerDiscoveryAndCache(t *testing.T) {
	now := time.Unix(100, 0)
	var refs []ProcessRef
	s := NewSampler(func() []ProcessRef { return refs })
	s.nowFn = func() time.Time { return now }
	s.warmupDelay = 0
	reads, scans := 0, 0
	s.readFn = func(root int, extra []int, known map[int]rawProcStat) (rawReading, error) {
		reads++
		if known == nil {
			scans++
		} else if _, ok := known[root]; !ok {
			t.Error("missing root")
		}
		return rawReading{procs: map[int]rawProcStat{root: {pid: root}}, loadAvg: []float64{1}}, nil
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() { snap := s.Sample(t.Context()); snap.LoadAvg[0] = 2 })
	}
	wg.Wait()
	if s.Sample(t.Context()).LoadAvg[0] != 1 || reads != 2 || scans != 1 {
		t.Fatal(reads, scans)
	}
	for range 10 {
		now = now.Add(3 * time.Second)
		s.Sample(t.Context())
	}
	if scans != 2 || reads != 12 {
		t.Fatal(reads, scans)
	}
	refs = []ProcessRef{{PID: 12}}
	s.Sample(t.Context())
	if scans != 3 {
		t.Fatal("stale after process change")
	}
}

func BenchmarkPhaseOneBurst(b *testing.B) {
	s := NewSampler(nil)
	s.warmupDelay = 0
	reads := 0
	s.readFn = func(int, []int, map[int]rawProcStat) (rawReading, error) {
		reads++
		return rawReading{procs: map[int]rawProcStat{}}, nil
	}
	for b.Loop() {
		s.Sample(context.Background())
	}
	b.ReportMetric(float64(reads)/float64(b.N), "reads/op")
}
