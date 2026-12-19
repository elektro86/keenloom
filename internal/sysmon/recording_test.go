package sysmon

import (
	"encoding/json"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func recordingSampler(t testing.TB) *Sampler {
	s := NewSampler(func() []ProcessRef { return []ProcessRef{{PID: 2, Role: "client", Name: "private-name"}} })
	s.rootPID = 1
	var n uint64
	s.readFn = func(root int, extra []int, known map[int]rawProcStat) (rawReading, error) {
		if known == nil || root != 1 || len(extra) != 1 || extra[0] != 2 {
			t.Error("unexpected full scan or process list")
		}
		n++
		return rawReading{sysTotalTicks: n * 100, sysBusyTicks: n * 20, procs: map[int]rawProcStat{1: {pid: 1, ticks: n, rssKB: 1024}, 2: {pid: 2, ticks: n * 2, rssKB: n * 1024}}}, nil
	}
	return s
}

func TestRecordingLifecycle(t *testing.T) {
	var r Recorder
	defer r.Close()
	s := recordingSampler(t)
	if r.session != nil || r.Report(true).Active || !r.Start(s) || r.Start(s) || r.Clear() {
		t.Fatal("state")
	}
	r.mu.Lock()
	for i := 1; i <= maxSamples; i++ {
		r.session.capture(s, time.Unix(int64(i*60), 0))
	}
	r.mu.Unlock()
	short := r.Report(false)
	if len(short.Points) != 10 || short.Points[9].RSS != 1442 || short.Runtime.Goroutines == 0 {
		t.Fatal(short)
	}
	r.Stop()
	full := r.Report(true)
	if full.Active || len(full.Points) != 1440 || len(full.Processes) != 2 {
		t.Fatal(full.Samples)
	}
	p := full.Processes[1]
	if p.MeanRSS != 721.5 || p.PeakRSS != 1441 || p.MeanCPU != 2 || p.PeakCPU != 2 {
		t.Fatal(p)
	}
	raw, _ := json.Marshal(full)
	if strings.Contains(string(raw), "private-name") {
		t.Fatal("process name leaked")
	}
	if !r.Clear() || r.Report(false).Started != 0 || !r.Start(s) {
		t.Fatal("restart")
	}
	r.Close()
	if r.session != nil || r.Start(s) {
		t.Fatal("closed")
	}
}

func TestRecordingDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var r Recorder
		defer r.Close()
		if !r.Start(recordingSampler(t)) {
			t.Fatal("not started")
		}
		time.Sleep(24*time.Hour + time.Second)
		synctest.Wait()
		got := r.Report(false)
		if got.Active || got.Samples != maxSamples {
			t.Fatal(got.Active, got.Samples)
		}
		if !r.Clear() || !r.Start(recordingSampler(t)) {
			t.Fatal("meter not released")
		}
		r.Stop()
		time.Sleep(2 * time.Minute)
		if r.Report(false).Samples != 0 {
			t.Fatal("sampled after stop")
		}
	})
}

func BenchmarkRecordingMinute(b *testing.B) {
	s := recordingSampler(b)
	c := recording{points: make([]Point, 0, maxSamples)}
	c.capture(s, time.Time{})
	for b.Loop() {
		c.points = c.points[:0]
		c.capture(s, time.Unix(60, 0))
	}
}

func BenchmarkIdleRecorder(b *testing.B) {
	var r Recorder
	for b.Loop() {
		r.Report(false)
	}
}
