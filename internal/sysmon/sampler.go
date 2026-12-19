package sysmon

import (
	"context"
	"math"
	"os"
	"runtime"
	"slices"
	"sort"
	"sync"
	"time"
)

// Sampler собирает метрики CPU и RAM роутера и всего стека KeenLoom по запросу.
// В простое не запускает фоновых горутин и не потребляет CPU.
type Sampler struct {
	reportProcs func() []ProcessRef
	readFn      func(rootPID int, extraPIDs []int, known map[int]rawProcStat) (rawReading, error)
	nowFn       func() time.Time
	rootPID     int
	warmupDelay time.Duration

	mu       sync.Mutex
	hasPrev  bool
	prev     rawReading
	prevTime time.Time
	lastScan time.Time
	cached   Snapshot
	refs     []ProcessRef
}

func NewSampler(reportProcs func() []ProcessRef) *Sampler {
	return &Sampler{
		reportProcs: reportProcs,
		readFn:      readSystemRaw,
		nowFn:       time.Now,
		rootPID:     os.Getpid(),
		warmupDelay: 250 * time.Millisecond,
	}
}

func (s *Sampler) Sample(ctx context.Context) Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	var refs []ProcessRef
	if s.reportProcs != nil {
		refs = s.reportProcs()
	}
	now := s.nowFn()
	age := now.Sub(s.prevTime)
	same := slices.Equal(refs, s.refs)
	if s.hasPrev && same && age >= 0 && age < time.Second {
		return copySnapshot(s.cached)
	}
	refByPID := make(map[int]ProcessRef, len(refs)+1)
	extraPIDs := make([]int, 0, len(refs))
	for _, r := range refs {
		if r.PID <= 0 {
			continue
		}
		refByPID[r.PID] = r
		extraPIDs = append(extraPIDs, r.PID)
	}

	needWarmup := !s.hasPrev || age > 15*time.Second || age < 200*time.Millisecond
	prevSnap := s.prev
	hasPrev := s.hasPrev
	full := needWarmup || !same || now.Sub(s.lastScan) >= 30*time.Second

	if needWarmup {
		first, err := s.readFn(s.rootPID, extraPIDs, nil)
		if err != nil {
			return Snapshot{CPUCores: runtime.NumCPU()}
		}
		if s.warmupDelay > 0 {
			select {
			case <-ctx.Done():
				return Snapshot{CPUCores: runtime.NumCPU()}
			case <-time.After(s.warmupDelay):
			}
		}
		prevSnap = first
		hasPrev = true
	}

	// A warmup already discovered the tree. Recheck parent links even on fast reads.
	var known map[int]rawProcStat
	if needWarmup || !full {
		known = prevSnap.procs
	}
	cur, err := s.readFn(s.rootPID, extraPIDs, known)
	if err != nil {
		return Snapshot{CPUCores: runtime.NumCPU()}
	}

	if full {
		s.lastScan = now
	}
	s.prev = cur
	s.prevTime = s.nowFn()
	s.hasPrev = true
	s.refs = slices.Clone(refs)
	s.cached = computeSnapshot(s.rootPID, prevSnap, cur, hasPrev, refByPID)
	return copySnapshot(s.cached)
}

func copySnapshot(s Snapshot) Snapshot {
	s.Processes = slices.Clone(s.Processes)
	s.LoadAvg = slices.Clone(s.LoadAvg)
	return s
}

func computeSnapshot(rootPID int, prev, cur rawReading, hasPrev bool, refByPID map[int]ProcessRef) Snapshot {
	var deltaTotal uint64
	var routerCPUPct float64
	if hasPrev && cur.sysTotalTicks > prev.sysTotalTicks {
		deltaTotal = cur.sysTotalTicks - prev.sysTotalTicks
		if cur.sysBusyTicks >= prev.sysBusyTicks {
			routerCPUPct = clampPct(100.0 * float64(cur.sysBusyTicks-prev.sysBusyTicks) / float64(deltaTotal))
		}
	}

	memTotalMB := round1(float64(cur.memTotalKB) / 1024.0)
	memFreeMB := round1(float64(cur.memAvailKB) / 1024.0)
	memUsedMB := 0.0
	if cur.memTotalKB >= cur.memAvailKB {
		memUsedMB = round1(float64(cur.memTotalKB-cur.memAvailKB) / 1024.0)
	}

	procs := make([]ProcessUsage, 0, len(cur.procs))
	var totalRSSKB uint64
	var totalCPUPct float64

	for pid, pst := range cur.procs {
		totalRSSKB += pst.rssKB
		var cpuPct float64
		if deltaTotal > 0 {
			if old, ok := prev.procs[pid]; ok && pst.ticks >= old.ticks {
				cpuPct = clampPct(100.0 * float64(pst.ticks-old.ticks) / float64(deltaTotal))
			}
		}
		totalCPUPct += cpuPct

		pu := ProcessUsage{
			PID:       pid,
			Component: "core",
			Role:      "child",
			Name:      pst.comm,
			CPUPct:    round1(cpuPct),
			RSSMB:     round1(float64(pst.rssKB) / 1024.0),
		}
		if pid == rootPID {
			pu.Component = "core"
			pu.Role = "daemon"
			pu.Name = "keenloom (панель)"
		} else if ref, ok := refByPID[pid]; ok {
			if ref.Component != "" {
				pu.Component = ref.Component
			}
			if ref.Role != "" {
				pu.Role = ref.Role
			}
			if ref.Name != "" {
				pu.Name = ref.Name
			}
		}
		if pu.Name == "" {
			pu.Name = "process"
		}
		procs = append(procs, pu)
	}

	// Сортируем: сначала сам демон keenloom, затем по убыванию RAM/CPU и имени.
	sort.Slice(procs, func(i, j int) bool {
		if procs[i].PID == rootPID {
			return true
		}
		if procs[j].PID == rootPID {
			return false
		}
		if procs[i].RSSMB != procs[j].RSSMB {
			return procs[i].RSSMB > procs[j].RSSMB
		}
		if procs[i].CPUPct != procs[j].CPUPct {
			return procs[i].CPUPct > procs[j].CPUPct
		}
		return procs[i].Name < procs[j].Name
	})

	keenloomRSSMB := round1(float64(totalRSSKB) / 1024.0)
	keenloomRSSPct := 0.0
	if cur.memTotalKB > 0 {
		keenloomRSSPct = round1(clampPct(100.0 * float64(totalRSSKB) / float64(cur.memTotalKB)))
	}
	keenloomCPUPct := round1(clampPct(totalCPUPct))
	if routerCPUPct > 0 && keenloomCPUPct > routerCPUPct {
		// Из-за округления тиков между чтением /proc/stat и /proc/<pid>/stat
		// доля процессов не должна визуально превышать общую загрузку роутера.
		keenloomCPUPct = round1(routerCPUPct)
	}

	return Snapshot{
		CPUCores:       runtime.NumCPU(),
		LoadAvg:        cur.loadAvg,
		RouterCPUPct:   round1(routerCPUPct),
		KeenloomCPUPct: keenloomCPUPct,
		MemTotalMB:     memTotalMB,
		MemUsedMB:      memUsedMB,
		MemFreeMB:      memFreeMB,
		KeenloomRSSMB:  keenloomRSSMB,
		KeenloomRSSPct: keenloomRSSPct,
		Processes:      procs,
	}
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func clampPct(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}
