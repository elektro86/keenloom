package sysmon

import (
	"strconv"
	"strings"
)

// parseProcStatCPU разбирает первую строку /proc/stat ("cpu ...") в (totalTicks, busyTicks).
func parseProcStatCPU(content string) (total, busy uint64, ok bool) {
	for _, line := range strings.Split(content, "\n") {
		if !strings.HasPrefix(line, "cpu ") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 5 {
			return 0, 0, false
		}
		var vals [10]uint64
		n := 0
		for i := 1; i < len(fields) && n < len(vals); i++ {
			v, err := strconv.ParseUint(fields[i], 10, 64)
			if err != nil {
				return 0, 0, false
			}
			vals[n] = v
			n++
		}
		// Поля Linux /proc/stat:
		// 0:user 1:nice 2:system 3:idle 4:iowait 5:irq 6:softirq 7:steal 8:guest 9:guest_nice
		var sum uint64
		for i := 0; i < n; i++ {
			sum += vals[i]
		}
		idle := vals[3]
		if n > 4 {
			idle += vals[4] // iowait считается неактивным ожиданием CPU
		}
		if sum >= idle {
			busy = sum - idle
		}
		return sum, busy, true
	}
	return 0, 0, false
}

// parsePIDStat разбирает содержимое /proc/<pid>/stat.
// Использует strings.LastIndexByte(')') для корректной обработки пробелов и скобок в comm.
func parsePIDStat(content string) (pid, ppid int, comm string, ticks, started uint64, ok bool) {
	openIdx := strings.IndexByte(content, '(')
	closeIdx := strings.LastIndexByte(content, ')')
	if openIdx <= 0 || closeIdx <= openIdx || closeIdx+2 >= len(content) {
		return 0, 0, "", 0, 0, false
	}
	pidVal, err := strconv.Atoi(strings.TrimSpace(content[:openIdx]))
	if err != nil || pidVal <= 0 {
		return 0, 0, "", 0, 0, false
	}
	comm = content[openIdx+1 : closeIdx]
	rest := strings.Fields(content[closeIdx+1:])
	// После ')':
	// rest[0]=state (field 3), rest[1]=ppid (field 4), ...,
	// rest[11]=utime (field 14), rest[12]=stime (field 15).
	if len(rest) < 13 {
		return 0, 0, "", 0, 0, false
	}
	ppidVal, err := strconv.Atoi(rest[1])
	if err != nil {
		return 0, 0, "", 0, 0, false
	}
	utime, err1 := strconv.ParseUint(rest[11], 10, 64)
	stime, err2 := strconv.ParseUint(rest[12], 10, 64)
	if err1 != nil || err2 != nil {
		return 0, 0, "", 0, 0, false
	}
	if len(rest) > 19 {
		started, _ = strconv.ParseUint(rest[19], 10, 64)
	} // field 22: starttime
	return pidVal, ppidVal, comm, utime + stime, started, true
}

// parseStatusRSSKB извлекает VmRSS (в КБ) из /proc/<pid>/status.
func parseStatusRSSKB(content string) (uint64, bool) {
	for _, line := range strings.Split(content, "\n") {
		if !strings.HasPrefix(line, "VmRSS:") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return 0, false
		}
		v, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil {
			return 0, false
		}
		return v, true
	}
	return 0, false
}

// parseMemInfoKB извлекает MemTotal и MemAvailable (fallback: MemFree) в КБ из /proc/meminfo.
func parseMemInfoKB(content string) (totalKB, availKB uint64) {
	var freeKB uint64
	for _, line := range strings.Split(content, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		v, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil {
			continue
		}
		switch fields[0] {
		case "MemTotal:":
			totalKB = v
		case "MemAvailable:":
			availKB = v
		case "MemFree:":
			freeKB = v
		}
	}
	if availKB == 0 {
		availKB = freeKB
	}
	return totalKB, availKB
}

// parseLoadAvg разбирает /proc/loadavg в [load1, load5, load15].
func parseLoadAvg(content string) []float64 {
	fields := strings.Fields(content)
	if len(fields) < 3 {
		return nil
	}
	out := make([]float64, 3)
	for i := 0; i < 3; i++ {
		v, err := strconv.ParseFloat(fields[i], 64)
		if err != nil {
			return nil
		}
		out[i] = v
	}
	return out
}

// collectDescendantPIDs строит множество всех PID, начиная с rootPID и рекурсивно всех его потомков.
func collectDescendantPIDs(rootPID int, all map[int]rawProcStat) map[int]bool {
	children := make(map[int][]int)
	for pid, st := range all {
		children[st.ppid] = append(children[st.ppid], pid)
	}
	visited := map[int]bool{rootPID: true}
	queue := []int{rootPID}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, ch := range children[cur] {
			if !visited[ch] {
				visited[ch] = true
				queue = append(queue, ch)
			}
		}
	}
	return visited
}
