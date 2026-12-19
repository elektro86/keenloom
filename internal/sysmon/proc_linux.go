package sysmon

func readSystemRaw(rootPID int, extraPIDs []int, known map[int]rawProcStat) (rawReading, error) {
	return readProcFS("/proc", rootPID, extraPIDs, known)
}
