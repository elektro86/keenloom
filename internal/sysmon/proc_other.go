//go:build !linux

package sysmon

import "runtime"

func readSystemRaw(rootPID int, _ []int) (rawReading, error) {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return rawReading{
		procs: map[int]rawProcStat{
			rootPID: {
				pid:   rootPID,
				comm:  "keenloom",
				rssKB: m.Sys / 1024,
			},
		},
	}, nil
}
