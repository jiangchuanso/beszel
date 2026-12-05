//go:build !legacywinxp

package agent

import (
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/shirou/gopsutil/v4/mem"
)

// These probes use Windows APIs that do not exist on Server 2003/2008. Keeping
// them behind variables lets the legacywinxp build replace only the unsafe
// calls, without forking the shared collection code.
var (
	cpuInfo          = cpu.Info
	cpuCounts        = cpu.Counts
	loadAvg          = load.Avg
	memorySwapMemory = mem.SwapMemory
)
