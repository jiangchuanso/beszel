//go:build legacywinxp

package agent

import (
	"runtime"
	"strings"
	"unsafe"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/shirou/gopsutil/v4/mem"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	cpuInfo          = legacyCPUInfo
	cpuCounts        = legacyCPUCounts
	loadAvg          = legacyLoadAvg
	memorySwapMemory = legacySwapMemory
)

// cpu.Info on Windows calls kernel32!GetLogicalProcessorInformationEx, which
// only exists on Windows 7 / Server 2008 R2 and later. x/sys LazyProc panics
// when the export is missing, so read the same information from the registry.
func legacyCPUInfo() ([]cpu.InfoStat, error) {
	return []cpu.InfoStat{{
		ModelName: legacyProcessorName(),
		Cores:     int32(legacyProcessorCount()),
	}}, nil
}

func legacyCPUCounts(logical bool) (int, error) {
	if logical {
		if n := runtime.NumCPU(); n > 0 {
			return n, nil
		}
		return 1, nil
	}
	if n := legacyProcessorCount(); n > 0 {
		return n, nil
	}
	if n := runtime.NumCPU(); n > 0 {
		return n, nil
	}
	return 1, nil
}

func legacyProcessorName() string {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, registry.QUERY_VALUE)
	if err != nil {
		return "Unknown CPU"
	}
	defer key.Close()
	for _, name := range []string{"ProcessorNameString", "Identifier"} {
		value, _, err := key.GetStringValue(name)
		if err != nil {
			continue
		}
		fields := strings.Fields(value)
		if len(fields) > 0 {
			return strings.Join(fields, " ")
		}
	}
	return "Unknown CPU"
}

func legacyProcessorCount() int {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\CentralProcessor`, registry.ENUMERATE_SUB_KEYS)
	if err == nil {
		defer key.Close()
		names, err := key.ReadSubKeyNames(-1)
		if err == nil && len(names) > 0 {
			return len(names)
		}
	}
	return 0
}

// gopsutil's load.Avg starts a background goroutine that calls
// pdh.dll!PdhAddEnglishCounterW. That export is missing on Server 2003/2008,
// and the resulting panic in the goroutine cannot be recovered. Report no
// load averages instead.
func legacyLoadAvg() (*load.AvgStat, error) {
	return &load.AvgStat{}, nil
}

// Server 2003's pdh.dll has no PdhAddEnglishCounterW, which gopsutil's
// SwapMemory uses. GlobalMemoryStatusEx is available since Windows 2000 and
// gives the same total/used/free swap semantics.
var legacyGlobalMemoryStatusEx = windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")

type legacyMemoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

func legacySwapMemory() (*mem.SwapMemoryStat, error) {
	if err := legacyGlobalMemoryStatusEx.Find(); err != nil {
		return nil, err
	}

	var status legacyMemoryStatusEx
	status.Length = uint32(unsafe.Sizeof(status))
	ret, _, err := legacyGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&status)))
	if ret == 0 {
		return nil, err
	}

	total := legacySubUint64(status.TotalPageFile, status.TotalPhys)
	commitUsed := legacySubUint64(status.TotalPageFile, status.AvailPageFile)
	physUsed := legacySubUint64(status.TotalPhys, status.AvailPhys)
	used := legacySubUint64(commitUsed, physUsed)
	if used > total {
		used = total
	}
	free := total - used

	var usedPercent float64
	if total > 0 {
		usedPercent = float64(used) / float64(total) * 100
	}

	return &mem.SwapMemoryStat{
		Total:       total,
		Used:        used,
		Free:        free,
		UsedPercent: usedPercent,
	}, nil
}

func legacySubUint64(a, b uint64) uint64 {
	if a > b {
		return a - b
	}
	return 0
}
