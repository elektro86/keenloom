//go:build linux

package sysmon

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

func readSystemRaw(rootPID int, extraPIDs []int) (rawReading, error) {
	var out rawReading

	if raw, err := os.ReadFile("/proc/stat"); err == nil {
		out.sysTotalTicks, out.sysBusyTicks, _ = parseProcStatCPU(string(raw))
	}
	if raw, err := os.ReadFile("/proc/meminfo"); err == nil {
		out.memTotalKB, out.memAvailKB = parseMemInfoKB(string(raw))
	}
	if raw, err := os.ReadFile("/proc/loadavg"); err == nil {
		out.loadAvg = parseLoadAvg(string(raw))
	}

	all := make(map[int]rawProcStat)
	entries, err := os.ReadDir("/proc")
	if err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			pid, convErr := strconv.Atoi(e.Name())
			if convErr != nil || pid <= 0 {
				continue
			}
			rawStat, rerr := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
			if rerr != nil {
				continue
			}
			p, ppid, comm, ticks, ok := parsePIDStat(string(rawStat))
			if !ok {
				continue
			}
			all[p] = rawProcStat{pid: p, ppid: ppid, comm: comm, ticks: ticks}
		}
	}

	targetPIDs := collectDescendantPIDs(rootPID, all)
	for _, ep := range extraPIDs {
		if ep > 0 {
			targetPIDs[ep] = true
		}
	}

	pageSizeKB := uint64(os.Getpagesize()) / 1024
	if pageSizeKB == 0 {
		pageSizeKB = 4
	}

	out.procs = make(map[int]rawProcStat, len(targetPIDs))
	for pid := range targetPIDs {
		st, ok := all[pid]
		if !ok {
			continue
		}
		if rawStatus, serr := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid)); serr == nil {
			if rss, rok := parseStatusRSSKB(string(rawStatus)); rok {
				st.rssKB = rss
			}
		}
		if st.rssKB == 0 {
			if rawStatm, merr := os.ReadFile(fmt.Sprintf("/proc/%d/statm", pid)); merr == nil {
				fields := strings.Fields(string(rawStatm))
				if len(fields) >= 2 {
					if pages, perr := strconv.ParseUint(fields[1], 10, 64); perr == nil {
						st.rssKB = pages * pageSizeKB
					}
				}
			}
		}
		out.procs[pid] = st
	}

	return out, nil
}
