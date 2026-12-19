package sysmon

// ProcessRef описывает процесс, известный модулю KeenLoom (человекочитаемое имя, компонент, роль).
type ProcessRef struct {
	PID       int
	Component string // "core" | "vk-turn" | "sing-box" | ...
	Role      string // "daemon" | "server" | "client" | "child"
	Name      string // "server-qwdtt (qWDTT)"
}

// ProcessUsage — потребление ресурсов одним процессом стека KeenLoom.
type ProcessUsage struct {
	PID       int     `json:"pid"`
	Component string  `json:"component"`
	Role      string  `json:"role"`
	Name      string  `json:"name"`
	CPUPct    float64 `json:"cpuPct"`
	RSSMB     float64 `json:"rssMb"`
}

// Snapshot — снимок нагрузки CPU и RAM роутера и всех процессов KeenLoom.
type Snapshot struct {
	CPUCores       int            `json:"cpuCores"`
	LoadAvg        []float64      `json:"loadAvg,omitempty"`
	RouterCPUPct   float64        `json:"routerCpuPct"`
	KeenloomCPUPct float64        `json:"keenloomCpuPct"`
	MemTotalMB     float64        `json:"memTotalMb"`
	MemUsedMB      float64        `json:"memUsedMb"`
	MemFreeMB      float64        `json:"memFreeMb"`
	KeenloomRSSMB  float64        `json:"keenloomRssMb"`
	KeenloomRSSPct float64        `json:"keenloomRssPct"`
	Processes      []ProcessUsage `json:"processes"`
}

type rawProcStat struct {
	pid          int
	ppid         int
	comm         string
	ticks        uint64
	startedTicks uint64
	rssKB        uint64
}

type rawReading struct {
	sysTotalTicks uint64
	sysBusyTicks  uint64
	memTotalKB    uint64
	memAvailKB    uint64
	loadAvg       []float64
	procs         map[int]rawProcStat
}
