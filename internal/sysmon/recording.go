package sysmon

import (
	"runtime/metrics"
	"slices"
	"sync"
	"time"

	"github.com/nikpsov/keenloom/internal/config"
)

const maxSamples = 24 * 60
const maxProcesses = 64

// Recorder's zero value has no timer, samples or registered write meter.
type Recorder struct {
	mu      sync.Mutex
	session *recording
	closed  bool
}

type recording struct {
	timer     *time.Timer
	started   time.Time
	prev      rawReading
	prevIO    map[int]uint64
	meter     config.WriteMeter
	points    []Point
	processes []ProcessStats
	truncated bool
	runtime   RuntimeStats
}

type Point struct {
	At        int64   `json:"at"`
	CPU       float32 `json:"cpu"`
	RSS       float32 `json:"rss"`
	RouterCPU float32 `json:"routerCpu"`
	Available float32 `json:"available"`
	Heap      float32 `json:"heap"`
}
type ProcessStats struct {
	PID         int     `json:"pid"`
	Role        string  `json:"role"`
	Samples     int     `json:"samples"`
	CPUSamples  int     `json:"cpuSamples"`
	MeanCPU     float64 `json:"meanCpu"`
	PeakCPU     float64 `json:"peakCpu"`
	MeanRSS     float64 `json:"meanRss"`
	WriteBytes  uint64  `json:"writeBytes"`
	IOIntervals int     `json:"ioIntervals"`
	PeakRSS     float64 `json:"peakRss"`
}
type RuntimeStats struct {
	HeapBytes     uint64  `json:"heapBytes"`
	ReleasedBytes uint64  `json:"releasedBytes"`
	Goroutines    uint64  `json:"goroutines"`
	GC            uint64  `json:"gc"`
	GCSeconds     float64 `json:"gcSeconds"`
}
type Report struct {
	Active    bool              `json:"active"`
	Started   int64             `json:"started"`
	Samples   int               `json:"samples"`
	Points    []Point           `json:"points"`
	Processes []ProcessStats    `json:"processes"`
	Truncated bool              `json:"truncated"`
	Runtime   RuntimeStats      `json:"runtime"`
	Storage   config.WriteStats `json:"storage"`
}

func runtimeStats() RuntimeStats {
	samples := []metrics.Sample{
		{Name: "/memory/classes/heap/objects:bytes"},
		{Name: "/memory/classes/heap/released:bytes"},
		{Name: "/sched/goroutines:goroutines"},
		{Name: "/gc/cycles/total:gc-cycles"},
		{Name: "/cpu/classes/gc/total:cpu-seconds"},
	}
	metrics.Read(samples)
	return RuntimeStats{
		HeapBytes:     samples[0].Value.Uint64(),
		ReleasedBytes: samples[1].Value.Uint64(),
		Goroutines:    samples[2].Value.Uint64(),
		GC:            samples[3].Value.Uint64(),
		GCSeconds:     samples[4].Value.Float64(),
	}
}

// Start takes a baseline without touching the interactive sampler's delta window.
func (r *Recorder) Start(s *Sampler) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.session != nil {
		return false
	}
	c := &recording{started: time.Now()}
	if !c.meter.Start() {
		return false
	}
	c.points = make([]Point, 0, maxSamples)
	r.session = c
	c.capture(s, time.Time{})
	var tick func()
	tick = func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.session != c || c.timer == nil {
			return
		}
		now := time.Now()
		c.capture(s, now)
		remaining := time.Until(c.started.Add(24 * time.Hour))
		if remaining <= 0 || len(c.points) >= maxSamples {
			c.stop()
			return
		}
		c.timer.Reset(min(remaining, time.Minute))
	}
	c.timer = time.AfterFunc(time.Minute, tick)
	return true
}

func (c *recording) stop() {
	if c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
	c.meter.Stop()
	c.prev = rawReading{}
	c.prevIO = nil
}

func (r *Recorder) Stop() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.session != nil {
		r.session.stop()
	}
}

func (r *Recorder) Clear() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.session != nil && r.session.timer != nil {
		return false
	}
	r.session = nil
	return true
}

func (r *Recorder) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closed = true
	if r.session != nil {
		r.session.stop()
		r.session = nil
	}
}

func (c *recording) capture(s *Sampler, now time.Time) {
	refs := map[int]ProcessRef{}
	var pids []int
	if s.reportProcs != nil {
		for _, ref := range s.reportProcs() {
			if ref.PID > 0 {
				refs[ref.PID] = ref
				pids = append(pids, ref.PID)
			}
		}
	}
	// A non-nil empty set restricts reads to the daemon and registered processes.
	raw, err := s.readFn(s.rootPID, pids, map[int]rawProcStat{})
	c.runtime = runtimeStats()
	if err != nil || raw.procs[s.rootPID].pid == 0 {
		return
	}
	prevIO := c.prevIO
	c.prevIO = readChildWrites("/proc", refs)
	prev := c.prev
	c.prev = raw
	if now.IsZero() || prev.procs == nil {
		return
	}
	snap := computeSnapshot(s.rootPID, prev, raw, true, refs)
	c.points = append(c.points, Point{
		At: now.Unix(), CPU: float32(snap.KeenloomCPUPct), RSS: float32(snap.KeenloomRSSMB),
		RouterCPU: float32(snap.RouterCPUPct), Available: float32(snap.MemFreeMB),
		Heap: float32(c.runtime.HeapBytes) / (1 << 20),
	})
	for _, p := range snap.Processes {
		i := slices.IndexFunc(c.processes, func(v ProcessStats) bool { return v.PID == p.PID && v.Role == p.Role })
		if i < 0 {
			if len(c.processes) >= maxProcesses {
				c.truncated = true
				continue
			}
			i = len(c.processes)
			c.processes = append(c.processes, ProcessStats{PID: p.PID, Role: p.Role})
		}
		stat := &c.processes[i]
		stat.Samples++
		if old, ok := prev.procs[p.PID]; ok && old.startedTicks != 0 && old.startedTicks == raw.procs[p.PID].startedTicks {
			stat.addWrites(prevIO, c.prevIO)
		}
		stat.MeanRSS += (p.RSSMB - stat.MeanRSS) / float64(stat.Samples)
		stat.PeakRSS = max(stat.PeakRSS, p.RSSMB)
		if old, ok := prev.procs[p.PID]; ok && raw.sysTotalTicks > prev.sysTotalTicks && raw.procs[p.PID].ticks >= old.ticks {
			stat.CPUSamples++
			stat.MeanCPU += (p.CPUPct - stat.MeanCPU) / float64(stat.CPUSamples)
			stat.PeakCPU = max(stat.PeakCPU, p.CPUPct)
		}
	}
}

// Report returns only recent points to the panel. Export includes every sample.
func (r *Recorder) Report(full bool) Report {
	r.mu.Lock()
	defer r.mu.Unlock()
	c := r.session
	if c == nil {
		return Report{}
	}
	points := c.points
	if !full && len(points) > 10 {
		points = points[len(points)-10:]
	}
	return Report{Active: c.timer != nil, Started: c.started.Unix(), Samples: len(c.points), Points: slices.Clone(points), Processes: slices.Clone(c.processes), Truncated: c.truncated, Runtime: c.runtime, Storage: c.meter.Stats()}
}
