// Copyright (C) 2021-2025 Intel Corporation
// SPDX-License-Identifier: BSD-3-Clause

package script

import (
	"bytes"
	"perfspect/internal/cpus"
	texttemplate "text/template" // nosemgrep
)

// scripts.go defines the bash scripts that are used to collect information from target systems

type ScriptDefinition struct {
	Name               string   // just a name
	ScriptTemplate     string   // the bash script that will be run
	Architectures      []string // architectures, i.e., x86_64, aarch64. If empty, it will run on all architectures.
	Vendors            []string // vendors, i.e., GenuineIntel, AuthenticAMD. If empty, it will run on all vendors.
	MicroArchitectures []string // microarchitectures, e.g., SPR, EMR. If empty, it will run on all microarchitectures.
	Lkms               []string // loadable kernel modules
	Depends            []string // binary dependencies that must be available for the script to run
	Superuser          bool     // requires sudo or root
	Sequential         bool     // run script sequentially (not at the same time as others)
}

// script names, these must be unique
const (
	// report and configuration (reading) scripts
	HostnameScriptName               = "hostname"
	DateScriptName                   = "date"
	DmidecodeScriptName              = "dmidecode"
	LscpuScriptName                  = "lscpu"
	LscpuCacheScriptName             = "lscpu cache"
	LspciBitsScriptName              = "lspci bits"
	LspciDevicesScriptName           = "lspci devices"
	LspciVmmScriptName               = "lspci vmm"
	UnameScriptName                  = "uname"
	ProcCmdlineScriptName            = "proc cmdline"
	ProcCpuinfoScriptName            = "proc cpuinfo"
	SysctlScriptName                 = "sysctl"
	EtcReleaseScriptName             = "etc release"
	GccVersionScriptName             = "gcc version"
	BinutilsVersionScriptName        = "binutils version"
	GlibcVersionScriptName           = "glibc version"
	PythonVersionScriptName          = "python version"
	Python3VersionScriptName         = "python3 version"
	JavaVersionScriptName            = "java version"
	OpensslVersionScriptName         = "openssl version"
	CpuidScriptName                  = "cpuid"
	BaseFrequencyScriptName          = "base frequency"
	ScalingDriverScriptName          = "scaling driver"
	ScalingGovernorScriptName        = "scaling governor"
	CstatesScriptName                = "c-states"
	C1DemotionScriptName             = "c1 demotion"
	SpecCoreFrequenciesScriptName    = "spec core frequencies"
	PPINName                         = "ppin"
	PrefetchControlName              = "prefetch control"
	PrefetchersName                  = "prefetchers"
	PrefetchersAtomName              = "prefetchers atom"
	L3CacheWayEnabledName            = "l3 way enabled"
	PackagePowerLimitName            = "package power limit"
	EpbScriptName                    = "energy performance bias"
	EpbSourceScriptName              = "energy performance bias source"
	EppScriptName                    = "energy performance preference"
	EppValidScriptName               = "epp valid"
	EppPackageControlScriptName      = "epp package control"
	EppPackageScriptName             = "energy performance preference package"
	IaaDevicesScriptName             = "iaa devices"
	DsaDevicesScriptName             = "dsa devices"
	LshwScriptName                   = "lshw"
	UncoreMaxFromMSRScriptName       = "uncore max from msr"
	UncoreMinFromMSRScriptName       = "uncore min from msr"
	UncoreMaxFromTPMIScriptName      = "uncore max from tpmi"
	UncoreMinFromTPMIScriptName      = "uncore min from tpmi"
	UncoreDieTypesFromTPMIScriptName = "uncore die types from tpmi"
	ElcScriptName                    = "efficiency latency control"
	SSTTFHPScriptName                = "ssttf hp frequencies"
	SSTTFLPScriptName                = "ssttf lp frequencies"
	ChaCountScriptName               = "cha count"
	MeminfoScriptName                = "meminfo"
	TransparentHugePagesScriptName   = "transparent huge pages"
	NumaBalancingScriptName          = "numa balancing"
	NicInfoScriptName                = "nic info"
	IRQBalanceScriptName             = "irq balance"
	DiskInfoScriptName               = "disk info"
	HdparmScriptName                 = "hdparm"
	DfScriptName                     = "df"
	FindMntScriptName                = "findmnt"
	CveScriptName                    = "cve"
	ProcessListScriptName            = "process list"
	IpmitoolSensorsScriptName        = "ipmitool sensors"
	IpmitoolChassisScriptName        = "ipmitool chassis"
	IpmitoolEventsScriptName         = "ipmitool events"
	TmeScriptName                    = "tme"
	KernelLogScriptName              = "kernel log"
	PMUDriverVersionScriptName       = "pmu driver version"
	PMUBusyScriptName                = "pmu busy"
	GaudiInfoScriptName              = "gaudi info"
	GaudiFirmwareScriptName          = "gaudi firmware"
	GaudiNumaScriptName              = "gaudi numa"
	GaudiArchitectureScriptName      = "gaudi architecture"
	ArmImplementerScriptName         = "arm implementer"
	ArmPartScriptName                = "arm part"
	ArmDmidecodePartScriptName       = "arm dmidecode part"
	// benchmark scripts
	MemoryLoadedLatencyBenchmarkScriptName       = "memory loaded latency benchmark"
	MemoryNUMABandwidthMatrixBenchmarkScriptName = "memory numa bandwidth matrix benchmark"
	MemoryNUMALatencyMatrixBenchmarkScriptName   = "memory numa latency matrix benchmark"
	L1IdleLatencyBenchmarkScriptName             = "l1 idle latency benchmark"
	L2IdleLatencyBenchmarkScriptName             = "l2 idle latency benchmark"
	L3IdleLatencyBenchmarkScriptName             = "l3 idle latency benchmark"
	L1MaxBandwidthBenchmarkScriptName            = "l1 max bandwidth benchmark"
	L2MaxBandwidthBenchmarkScriptName            = "l2 max bandwidth benchmark"
	L3MaxBandwidthBenchmarkScriptName            = "l3 max bandwidth benchmark"
	SpeedBenchmarkScriptName                     = "speed benchmark"
	FrequencyBenchmarkScriptName                 = "frequency benchmark"
	PowerBenchmarkScriptName                     = "power benchmark"
	IdlePowerBenchmarkScriptName                 = "idle power benchmark"
	StorageBenchmarkScriptName                   = "storage benchmark"
	// telemetry scripts
	MpstatTelemetryScriptName      = "mpstat telemetry"
	IostatTelemetryScriptName      = "iostat telemetry"
	MemoryTelemetryScriptName      = "memory telemetry"
	NetworkTelemetryScriptName     = "network telemetry"
	TurbostatTelemetryScriptName   = "turbostat telemetry"
	InstructionTelemetryScriptName = "instruction telemetry"
	GaudiTelemetryScriptName       = "gaudi telemetry"
	PDUTelemetryScriptName         = "pdu telemetry"
	KernelTelemetryScriptName      = "kernel telemetry"
	SyscallsTelemetryScriptName    = "syscalls telemetry"
	// flamegraph scripts
	FlameGraphScriptName = "flamegraph"
	// lock scripts
	ProfileKernelLockScriptName = "profile kernel lock"
	// instruction analysis scripts
	HotCodeAnnotateScriptName = "hot code annotate"
)

// GetScriptByName returns the script definition with the given name. It will panic if the script is not found.
func GetScriptByName(name string) ScriptDefinition {
	return GetParameterizedScriptByName(name, nil)
}

// GetParameterizedScriptByName returns the script definition with the given name. It will panic if the script is not found.
func GetParameterizedScriptByName(name string, params map[string]string) ScriptDefinition {
	// if the script doesn't exist, panic
	if _, ok := scriptDefinitions[name]; !ok {
		panic("script not found: " + name)
	}
	if params == nil {
		params = make(map[string]string)
	}
	// augment params with script name
	params["ScriptName"] = sanitizeScriptName(name)
	// replace the script template with the parameterized version
	scriptTemplate := texttemplate.Must(texttemplate.New("scriptTemplate").Parse(scriptDefinitions[name].ScriptTemplate))
	buf := new(bytes.Buffer)
	err := scriptTemplate.Execute(buf, params)
	if err != nil {
		panic(err)
	}
	scriptDefinition := scriptDefinitions[name]
	scriptDefinition.ScriptTemplate = buf.String()
	return scriptDefinition
}

// mlc benchmark script constants (buffer setup snippets passed into mlcBenchmarkScript)
const (
	// for measuring memory bandwidth and latency (2x of L3 cache size)
	mlcBufferSetupMemory = `L3_KB=$(cache_size_kb L3)
BUF_KB=$(( L3_KB * 2 ))
[ $BUF_KB -lt 1 ] && BUF_KB=1`
	// for measuring L1 bandwidth and latency (half of L1d cache size minus 4KB)
	mlcBufferSetupL1 = `L1D_KB=$(cache_size_kb L1d)
BUF_KB=$(( L1D_KB / 2 - 4 ))
[ $BUF_KB -lt 1 ] && BUF_KB=1`
	// for measuring L2 bandwidth and latency (half of L2 cache size)
	mlcBufferSetupL2 = `L2_KB=$(cache_size_kb L2)
BUF_KB=$(( L2_KB / 2 ))
[ $BUF_KB -lt 1 ] && BUF_KB=1`
	// for measuring L3 idle latency (4x of L2 cache size, single thread)
	mlcBufferSetupL3 = `L2_KB=$(cache_size_kb L2)
BUF_KB=$(( L2_KB * 4 ))
[ $BUF_KB -lt 1 ] && BUF_KB=1`
	// for measuring L3 max bandwidth (80% of per-thread L3 share, all threads)
	mlcBufferSetupL3BW = `L2_KB=$(cache_size_kb L2)
L3_KB=$(cache_size_kb L3)
TPC=$(lscpu | grep 'Thread(s) per core' | awk '{print $NF}')
CPS=$(lscpu | grep -E 'Core\(s\) per socket:' | head -1 | awk '{print $4}')
TOTAL=$(( TPC * CPS ))
BUF_KB=$(( L3_KB * 8 / 10 / TOTAL ))
MIN_KB=$(( L2_KB / TPC + 1 ))
[ $BUF_KB -lt $MIN_KB ] && BUF_KB=$MIN_KB
[ $BUF_KB -lt 1 ] && BUF_KB=1`
)

// mlcBenchmarkScript returns the full bash script for an MLC memory/cache benchmark.
// bufferSetup: bash that sets BUF_KB (and ensures min 1). MLC -b is kB by default; append 'm' for MB.
// mlcInvocation: exact arguments to mlc (e.g. "--loaded_latency -b${BUF_KB} -X"). Enables
// different flags for memory vs cache; can be updated per script when cache flags are finalized.
func mlcBenchmarkScript(bufferSetup, mlcInvocation string) string {
	return `cache_size_kb() {
  local one_size
  one_size=$(lscpu -C 2>/dev/null | awk -v level="$1" '$1==level {print $2; exit}')
  if [ -z "$one_size" ]; then echo 1; return; fi
  # Parse lscpu size (e.g. 32K, 1M, 2G): M->KB (v*1024, min 1), K->as-is (min 1), G->KB ($1*1024*1024), else 1
  echo "$one_size" | awk '/M$/{gsub(/M/,""); v=$1+0; printf "%.0f", (v<0.001?1:v*1024); exit} /K$/{gsub(/K/,""); v=$1+0; printf "%.0f", (v<1?1:v); exit} /G$/{gsub(/G/,""); printf "%.0f", $1*1024*1024; exit} {print 1}'
}
` +
		bufferSetup + "\n" +
		`min_kb=2097152
numa_nodes=$( lscpu | grep "NUMA node(s):" | awk '{print $3}' )
size_huge_pages_kb=$( grep Hugepagesize /proc/meminfo | awk '{print $2}' )
orig_num_huge_pages=$( cat /proc/sys/vm/nr_hugepages )
needed_num_huge_pages=$((numa_nodes * min_kb / size_huge_pages_kb))
if [ $needed_num_huge_pages -gt $orig_num_huge_pages ]; then
  echo $needed_num_huge_pages > /proc/sys/vm/nr_hugepages
fi
` +
		"mlc " + mlcInvocation + "\n" +
		"echo $orig_num_huge_pages > /proc/sys/vm/nr_hugepages\n"
}

// script definitions
var scriptDefinitions = map[string]ScriptDefinition{
	// report and configuration (read) scripts
	HostnameScriptName: {
		Name:           HostnameScriptName,
		ScriptTemplate: "hostname",
	},
	DateScriptName: {
		Name:           DateScriptName,
		ScriptTemplate: "date",
	},
	DmidecodeScriptName: {
		Name:           DmidecodeScriptName,
		ScriptTemplate: "dmidecode",
		Superuser:      true,
		Depends:        []string{"dmidecode"},
	},
	LscpuScriptName: {
		Name:           LscpuScriptName,
		ScriptTemplate: "lscpu",
	},
	LscpuCacheScriptName: {
		Name:           LscpuCacheScriptName,
		ScriptTemplate: `lscpu -C`,
	},
	LspciBitsScriptName: {
		Name:               LspciBitsScriptName,
		ScriptTemplate:     `lspci -s $(lspci | grep 325b | awk 'NR==1{{"{"}}print $1{{"}"}}') -xxx |  awk '$1 ~ /^90/{{"{"}}print $9 $8 $7 $6; exit{{"}"}}'`,
		MicroArchitectures: []string{cpus.UarchSPR, cpus.UarchEMR},
		Superuser:          true,
		Depends:            []string{"lspci"},
	},
	LspciDevicesScriptName: {
		Name:               LspciDevicesScriptName,
		ScriptTemplate:     "lspci -d 8086:3258 | wc -l",
		MicroArchitectures: []string{cpus.UarchGNR, cpus.UarchGNR_D, cpus.UarchSRF, cpus.UarchCWF, cpus.UarchDMR},
		Depends:            []string{"lspci"},
	},
	LspciVmmScriptName: {
		Name:           LspciVmmScriptName,
		ScriptTemplate: "lspci -i pci.ids.gz -vmm",
		Depends:        []string{"lspci", "pci.ids.gz"},
	},
	UnameScriptName: {
		Name:           UnameScriptName,
		ScriptTemplate: "uname -a",
	},
	ProcCmdlineScriptName: {
		Name:           ProcCmdlineScriptName,
		ScriptTemplate: "cat /proc/cmdline",
	},
	ProcCpuinfoScriptName: {
		Name:           ProcCpuinfoScriptName,
		ScriptTemplate: "cat /proc/cpuinfo",
	},
	SysctlScriptName: {
		Name:           SysctlScriptName,
		ScriptTemplate: "sysctl -a",
		Superuser:      true,
	}, EtcReleaseScriptName: {
		Name:           EtcReleaseScriptName,
		ScriptTemplate: "cat /etc/*-release",
	},
	GccVersionScriptName: {
		Name:           GccVersionScriptName,
		ScriptTemplate: "gcc --version",
	},
	BinutilsVersionScriptName: {
		Name:           BinutilsVersionScriptName,
		ScriptTemplate: "ld -v",
	},
	GlibcVersionScriptName: {
		Name:           GlibcVersionScriptName,
		ScriptTemplate: "ldd --version",
	},
	PythonVersionScriptName: {
		Name:           PythonVersionScriptName,
		ScriptTemplate: "python --version 2>&1",
	},
	Python3VersionScriptName: {
		Name:           Python3VersionScriptName,
		ScriptTemplate: "python3 --version",
	},
	JavaVersionScriptName: {
		Name:           JavaVersionScriptName,
		ScriptTemplate: "java -version 2>&1",
	},
	OpensslVersionScriptName: {
		Name:           OpensslVersionScriptName,
		ScriptTemplate: "openssl version",
	},
	CpuidScriptName: {
		Name:           CpuidScriptName,
		ScriptTemplate: "cpuid -1",
		Lkms:           []string{"cpuid"},
		Depends:        []string{"cpuid"},
		Superuser:      true,
	},
	BaseFrequencyScriptName: {
		Name:           BaseFrequencyScriptName,
		ScriptTemplate: "cat /sys/devices/system/cpu/cpu0/cpufreq/base_frequency",
	},
	ScalingDriverScriptName: {
		Name:           ScalingDriverScriptName,
		ScriptTemplate: "cat /sys/devices/system/cpu/cpu0/cpufreq/scaling_driver",
	},
	ScalingGovernorScriptName: {
		Name:           ScalingGovernorScriptName,
		ScriptTemplate: "cat /sys/devices/system/cpu/cpu0/cpufreq/scaling_governor",
	},
	CstatesScriptName: {
		Name: CstatesScriptName,
		ScriptTemplate: `# Directory where C-state information is stored
cstate_dir="/sys/devices/system/cpu/cpu0/cpuidle"

# Check if the directory exists
if [ -d "$cstate_dir" ]; then
    for state in "$cstate_dir"/state*; do
        name=$(cat "$state/name")
        disable=$(cat "$state/disable")
        if [ "$disable" -eq 0 ]; then
            status="Enabled"
        else
            status="Disabled"
        fi
        echo "$name,$status"
    done
else
    echo "C-state directory not found."
fi
`,
	},
	C1DemotionScriptName: {
		Name: C1DemotionScriptName,
		ScriptTemplate: `# if both bit 26 and bit 28 are set then C1 demotion is enabled
bit26=$(rdmsr -f 26:26 0xe2 2>/dev/null)
bit28=$(rdmsr -f 28:28 0xe2 2>/dev/null)
if [[ "$bit26" == "1" && "$bit28" == "1" ]]; then
    echo "Enabled"
elif [[ "$bit26" == "0" && "$bit28" == "0" ]]; then
    echo "Disabled"
else
    exit 1
fi
`,
		Vendors:   []string{cpus.IntelVendor},
		Lkms:      []string{"msr"},
		Depends:   []string{"rdmsr"},
		Superuser: true,
	},
	SpecCoreFrequenciesScriptName: {
		Name: SpecCoreFrequenciesScriptName,
		ScriptTemplate: `lscpu=$(lscpu)
family=$(echo "$lscpu" | grep -E "^CPU family:" | awk '{print $3}')
model=$(echo "$lscpu" | grep -E "^Model:" | awk '{print $2}')
# if cpu is GNR, GNR-D, or DMR get the frequencies from tpmi
if [ "$family" -eq 19 ] && [ "$model" -eq 1 ]; then # DMR
    cores=$(pcm-tpmi 0x5 0xe8 -i 0 -e 0 | tail -n 2 | head -n 1 | awk '{print $3}') # SST_PP_INFO_10
    # this works unless the TRL is overridden on MSR 0x1AD --> sse=$(pcm-tpmi 0x5 0xA8 -i 0 -e 0 | tail -n 2 | head -n 1 | awk '{print $3}') # SST_PP_INFO_4
    sse=$(rdmsr 0x1ad) # MSR_TURBO_RATIO_LIMIT: Maximum Ratio Limit of Turbo Mode
    avx2=$(pcm-tpmi 0x5 0xC0 -i 0 -e 0 | tail -n 2 | head -n 1 | awk '{print $3}') # SST_PPINFO_5
    avx512=$(pcm-tpmi 0x5 0xC8 -i 0 -e 0 | tail -n 2 | head -n 1 | awk '{print $3}') # SST_PPINFO_6
    avx512h=$(pcm-tpmi 0x5 0xD0 -i 0 -e 0 | tail -n 2 | head -n 1 | awk '{print $3}') # SST_PPINFO_7
    amx=$(pcm-tpmi 0x5 0xD8 -i 0 -e 0 | tail -n 2 | head -n 1 | awk '{print $3}') # SST_PPINFO_8
elif ( [ "$family" -eq 6 ] && [ "$model" -eq 173 ] ) || ( [ "$family" -eq 6 ] && [ "$model" -eq 174 ] ); then  # GNR, GNR-D
    cores=$(pcm-tpmi 0x5 0xD8 -i 0 -e 0 | tail -n 2 | head -n 1 | awk '{print $3}') # SST_PP_INFO_10
    # this works unless the TRL is overridden on MSR 0x1AD --> sse=$(pcm-tpmi 0x5 0xA8 -i 0 -e 0 | tail -n 2 | head -n 1 | awk '{print $3}') # SST_PP_INFO_4
    sse=$(rdmsr 0x1ad) # MSR_TURBO_RATIO_LIMIT: Maximum Ratio Limit of Turbo Mode
    avx2=$(pcm-tpmi 0x5 0xB0 -i 0 -e 0 | tail -n 2 | head -n 1 | awk '{print $3}') # SST_PPINFO_5
    avx512=$(pcm-tpmi 0x5 0xB8 -i 0 -e 0 | tail -n 2 | head -n 1 | awk '{print $3}') # SST_PPINFO_6
    avx512h=$(pcm-tpmi 0x5 0xC0 -i 0 -e 0 | tail -n 2 | head -n 1 | awk '{print $3}') # SST_PPINFO_7
    amx=$(pcm-tpmi 0x5 0xC8 -i 0 -e 0 | tail -n 2 | head -n 1 | awk '{print $3}') # SST_PPINFO_8
elif [ "$family" -eq 6 ] && [ "$model" -eq 221 ]; then  # CWF (no AVX-512 or AMX support)
    cores=$(pcm-tpmi 0x5 0xD8 -i 0 -e 0 | tail -n 2 | head -n 1 | awk '{print $3}') # SST_PP_INFO_10
    sse=$(rdmsr 0x1ad) # MSR_TURBO_RATIO_LIMIT: Maximum Ratio Limit of Turbo Mode
    avx2=$(pcm-tpmi 0x5 0xB0 -i 0 -e 0 | tail -n 2 | head -n 1 | awk '{print $3}') # SST_PPINFO_5
    avx512=0
    avx512h=0
    amx=0
elif [ "$family" -eq 6 ] && [ "$model" -eq 175 ]; then  # SRF
    cores=$(rdmsr 0x1ae) # MSR_TURBO_GROUP_CORE_CNT: Group Size of Active Cores for Turbo Mode Operation
    # if pstate driver is intel_pstate use 0x774 else use 0x199
    driver=$(cat /sys/devices/system/cpu/cpu0/cpufreq/scaling_driver)
    if [ "$driver" = "intel_pstate" ]; then
        sse=$(rdmsr 0x774 -f 15:8) # IA32_HWP_REQUEST
    else
        sse=$(rdmsr 0x199 -f 15:8) # IA32_PERF_CTL
    fi
    avx2=0
    avx512=0
    avx512h=0
    amx=0
else # not SRF, CWF or GNR
    cores=$(rdmsr 0x1ae) # MSR_TURBO_GROUP_CORE_CNT: Group Size of Active Cores for Turbo Mode Operation
    sse=$(rdmsr 0x1ad) # MSR_TURBO_RATIO_LIMIT: Maximum Ratio Limit of Turbo Mode
    avx2=0
    avx512=0
    avx512h=0
    amx=0
fi
echo "cores sse avx2 avx512 avx512h amx"
echo "$cores" "$sse" "$avx2" "$avx512" "$avx512h" "$amx"`,
		Vendors:   []string{cpus.IntelVendor},
		Lkms:      []string{"msr"},
		Depends:   []string{"rdmsr", "pcm-tpmi"},
		Superuser: true,
	},
	PPINName: {
		Name:           PPINName,
		ScriptTemplate: "rdmsr -a 0x4f", // MSR_PPIN: Protected Processor Inventory Number
		Vendors:        []string{cpus.IntelVendor},
		Lkms:           []string{"msr"},
		Depends:        []string{"rdmsr"},
		Superuser:      true,
	},
	PrefetchControlName: {
		Name:           PrefetchControlName,
		ScriptTemplate: "rdmsr -f 7:0 0x1a4", // MSR_PREFETCH_CONTROL: L2, DCU, and AMP Prefetchers enabled/disabled
		Vendors:        []string{cpus.IntelVendor},
		Lkms:           []string{"msr"},
		Depends:        []string{"rdmsr"},
		Superuser:      true,
	},
	PrefetchersName: {
		Name:           PrefetchersName,
		ScriptTemplate: "rdmsr 0x6d", // TODO: get name, used to read prefetchers
		Vendors:        []string{cpus.IntelVendor},
		Lkms:           []string{"msr"},
		Depends:        []string{"rdmsr"},
		Superuser:      true,
	},
	PrefetchersAtomName: {
		Name:               PrefetchersAtomName,
		ScriptTemplate:     "rdmsr 0x1320", // Atom Pref_tuning1
		Vendors:            []string{cpus.IntelVendor},
		MicroArchitectures: []string{cpus.UarchSRF, cpus.UarchCWF}, // SRF, CWF
		Lkms:               []string{"msr"},
		Depends:            []string{"rdmsr"},
		Superuser:          true,
	},
	L3CacheWayEnabledName: {
		Name:           L3CacheWayEnabledName,
		ScriptTemplate: "rdmsr 0xc90", // TODO: get name, used to read l3 size
		Vendors:        []string{cpus.IntelVendor},
		Lkms:           []string{"msr"},
		Depends:        []string{"rdmsr"},
		Superuser:      true,
	},
	PackagePowerLimitName: {
		Name:           PackagePowerLimitName,
		ScriptTemplate: "rdmsr -f 14:0 0x610", // MSR_PKG_POWER_LIMIT: Package limit in bits 14:0
		Vendors:        []string{cpus.IntelVendor},
		Lkms:           []string{"msr"},
		Depends:        []string{"rdmsr"},
		Superuser:      true,
	},
	EpbSourceScriptName: {
		Name:           EpbSourceScriptName,
		ScriptTemplate: "rdmsr -f 34:34 0x1FC", // MSR_POWER_CTL, PWR_PERF_TUNING_ALT_EPB: Energy Performance Bias Hint Source (1 is from BIOS, 0 is from OS)
		Vendors:        []string{cpus.IntelVendor},
		Lkms:           []string{"msr"},
		Depends:        []string{"rdmsr"},
		Superuser:      true,
	}, EpbScriptName: {
		Name: EpbScriptName,
		ScriptTemplate: `# get EPB source
# MSR_POWER_CTL, PWR_PERF_TUNING_ALT_EPB: Energy Performance Bias Hint Source (1 is from BIOS, 0 is from OS)
if ! source=$(rdmsr -f 34:34 0x1FC); then
    echo "Error: Failed to read MSR 0x1FC" >&2
    exit 1
fi
if [ "$source" -eq 1 ]; then
    # get EPB from BIOS
    # ENERGY_PERF_BIAS_CONFIG, ALT_ENERGY_PERF_BIAS: Energy Performance Bias Hint from BIOS (0 is highest perf, 15 is highest energy saving)
    if ! epb=$(rdmsr -f 6:3 0xA01); then
        echo "Error: Failed to read MSR 0xA01" >&2
        exit 1
    fi
else
    # get EPB from OS
    # IA32_ENERGY_PERF_BIAS: Energy Performance Bias Hint (0 is highest perf, 15 is highest energy saving))
    if ! epb=$(rdmsr -f 3:0 0x1B0); then
        echo "Error: Failed to read MSR 0x1B0" >&2
        exit 1
    fi
fi
echo "$epb"`,
		Vendors:   []string{cpus.IntelVendor},
		Lkms:      []string{"msr"},
		Depends:   []string{"rdmsr"},
		Superuser: true,
	},
	EppValidScriptName: {
		Name:           EppValidScriptName,
		ScriptTemplate: "rdmsr -a -f 60:60 0x774", // IA32_HWP_REQUEST: Energy Performance Preference, bit 60 indicates if per-cpu EPP is valid
		Vendors:        []string{cpus.IntelVendor},
		Lkms:           []string{"msr"},
		Depends:        []string{"rdmsr"},
		Superuser:      true,
	},
	EppPackageControlScriptName: {
		Name:           EppPackageControlScriptName,
		ScriptTemplate: "rdmsr -a -f 42:42 0x774", // IA32_HWP_REQUEST: Energy Performance Preference, bit 42 indicates if package control is enabled
		Vendors:        []string{cpus.IntelVendor},
		Lkms:           []string{"msr"},
		Depends:        []string{"rdmsr"},
		Superuser:      true,
	},
	EppScriptName: {
		Name:           EppScriptName,
		ScriptTemplate: "rdmsr -a -f 31:24 0x774", // IA32_HWP_REQUEST: Energy Performance Preference, bits 24-31 (0 is highest perf, 255 is highest energy saving)
		Vendors:        []string{cpus.IntelVendor},
		Lkms:           []string{"msr"},
		Depends:        []string{"rdmsr"},
		Superuser:      true,
	},
	EppPackageScriptName: {
		Name:           EppPackageScriptName,
		ScriptTemplate: "rdmsr -f 31:24 0x772", // IA32_HWP_REQUEST_PKG: Energy Performance Preference, bits 24-31 (0 is highest perf, 255 is highest energy saving)
		Vendors:        []string{cpus.IntelVendor},
		Lkms:           []string{"msr"},
		Depends:        []string{"rdmsr"},
		Superuser:      true,
	},
	UncoreMaxFromMSRScriptName: {
		Name:           UncoreMaxFromMSRScriptName,
		ScriptTemplate: "rdmsr -f 6:0 0x620", // MSR_UNCORE_RATIO_LIMIT: MAX_RATIO in bits 6:0
		Vendors:        []string{cpus.IntelVendor},
		Lkms:           []string{"msr"},
		Depends:        []string{"rdmsr"},
		Superuser:      true,
	},
	UncoreMinFromMSRScriptName: {
		Name:           UncoreMinFromMSRScriptName,
		ScriptTemplate: "rdmsr -f 14:8 0x620", // MSR_UNCORE_RATIO_LIMIT: MAX_RATIO in bits 14:8
		Vendors:        []string{cpus.IntelVendor},
		Lkms:           []string{"msr"},
		Depends:        []string{"rdmsr"},
		Superuser:      true,
	},
	UncoreMaxFromTPMIScriptName: {
		Name:               UncoreMaxFromTPMIScriptName,
		ScriptTemplate:     "pcm-tpmi 2 0x18 -d -b 8:14",
		MicroArchitectures: []string{cpus.UarchGNR, cpus.UarchGNR_D, cpus.UarchSRF, cpus.UarchCWF, cpus.UarchDMR},
		Depends:            []string{"pcm-tpmi"},
		Superuser:          true,
	},
	UncoreMinFromTPMIScriptName: {
		Name:               UncoreMinFromTPMIScriptName,
		ScriptTemplate:     "pcm-tpmi 2 0x18 -d -b 15:21",
		MicroArchitectures: []string{cpus.UarchGNR, cpus.UarchGNR_D, cpus.UarchSRF, cpus.UarchCWF, cpus.UarchDMR},
		Depends:            []string{"pcm-tpmi"},
		Superuser:          true,
	},
	UncoreDieTypesFromTPMIScriptName: {
		Name:               UncoreDieTypesFromTPMIScriptName,
		ScriptTemplate:     "pcm-tpmi 2 0x10 -d -b 26:26",
		MicroArchitectures: []string{cpus.UarchGNR, cpus.UarchGNR_D, cpus.UarchSRF, cpus.UarchCWF, cpus.UarchDMR},
		Depends:            []string{"pcm-tpmi"},
		Superuser:          true,
	},
	ElcScriptName: {
		Name: ElcScriptName,
		ScriptTemplate: `# Script derived from bhs-power-mode script in Intel PCM repository
# Run the pcm-tpmi command to determine I/O and compute dies
output=$(pcm-tpmi 2 0x10 -d -b 26:26)

# Parse the output to build lists of I/O and compute dies
# Store as "instance:entry" to handle multiple instances per socket
io_dies=()
compute_dies=()
declare -A die_types
while read -r line; do
    if [[ $line == *"entry"* && $line == *"instance"* ]]; then
        entry=$(echo "$line" | grep -oP 'entry \K[0-9]+')
        instance=$(echo "$line" | grep -oP 'instance \K[0-9]+')
        die_key="${instance}:${entry}"
        if [[ $line == *"value 1"* ]]; then
            die_types[$die_key]="IO"
            io_dies+=("$die_key")
        elif [[ $line == *"value 0"* ]]; then
            die_types[$die_key]="Compute"
            compute_dies+=("$die_key")
        fi
    fi
done <<< "$output"

# Function to extract and calculate metrics from the value
extract_and_print_metrics() {
    local value=$1
    local socket_id=$2
    local die_key=$3
    local die_type=${die_types[$die_key]}

    # Extract instance and entry from die_key
    local inst="${die_key%:*}"
    local entry="${die_key#*:}"

    # Extract bits and calculate metrics
    local min_ratio=$(( (value >> 15) & 0x7F ))
    local max_ratio=$(( (value >> 8) & 0x7F ))
    local eff_latency_ctrl_ratio=$(( (value >> 22) & 0x7F ))
    local eff_latency_ctrl_low_threshold=$(( (value >> 32) & 0x7F ))
    local eff_latency_ctrl_high_threshold=$(( (value >> 40) & 0x7F ))
    local eff_latency_ctrl_high_threshold_enable=$(( (value >> 39) & 0x1 ))

    # Convert to MHz or percentage
    min_ratio=$(( min_ratio * 100 ))
    max_ratio=$(( max_ratio * 100 ))
    eff_latency_ctrl_ratio=$(( eff_latency_ctrl_ratio * 100 ))
    eff_latency_ctrl_low_threshold=$(( (eff_latency_ctrl_low_threshold * 100) / 127 ))
    eff_latency_ctrl_high_threshold=$(( (eff_latency_ctrl_high_threshold * 100) / 127 ))

    # Print metrics
    echo -n "$socket_id,$inst,$entry,$die_type,$min_ratio,$max_ratio,$eff_latency_ctrl_ratio,"
    echo "$eff_latency_ctrl_low_threshold,$eff_latency_ctrl_high_threshold,$eff_latency_ctrl_high_threshold_enable"
}

# Print CSV header
echo "Socket,Instance,Die,Type,Min Ratio (MHz),Max Ratio (MHz),ELC Ratio (MHz),ELC Low Threshold (%),ELC High Threshold (%),ELC High Threshold Enable"

# Iterate over all dies and run pcm-tpmi for each to get the metrics
for die_key in "${!die_types[@]}"; do
    instance="${die_key%:*}"
    entry="${die_key#*:}"
    output=$(pcm-tpmi 2 0x18 -d -i "$instance" -e "$entry")

    # Parse the output and extract metrics for each socket
    while read -r line; do
        if [[ $line == *"Read value"* ]]; then
            value=$(echo "$line" | grep -oP 'value \K[0-9]+')
            # Extract instance ID
            inst=$(echo "$line" | grep -oP 'instance \K[0-9]+')
            # Extract entry ID
            ent=$(echo "$line" | grep -oP 'entry \K[0-9]+')
            # Create die_key from instance and entry
            parsed_die_key="${inst}:${ent}"
            # Extract socket ID if present, otherwise fallback to instance ID
            if [[ $line =~ \(socket\ ([0-9]+)\) ]]; then
                socket_id=${BASH_REMATCH[1]}
            else
                socket_id=$inst
            fi
            # Extract NUMA node ID if present in the output (format: "(NUMA node X)")
            numa_node=""
            if [[ $line =~ \(NUMA\ node\ ([0-9]+)\) ]]; then
                numa_node=${BASH_REMATCH[1]}
            fi
            extract_and_print_metrics "$value" "$socket_id" "$parsed_die_key" "$numa_node" "$inst" 
        fi
    done <<< "$output"
done
`,
		MicroArchitectures: []string{cpus.UarchGNR, cpus.UarchGNR_D, cpus.UarchSRF, cpus.UarchCWF, cpus.UarchDMR},
		Depends:            []string{"pcm-tpmi"},
		Superuser:          true,
	},
	SSTTFHPScriptName: {
		Name: SSTTFHPScriptName,
		ScriptTemplate: `# Is SST-TF supported?
if ! supported=$(pcm-tpmi 5 0xF8 -d -b 12:12 -i 0 -e 0 | tail -n 2 | head -n 1 | awk '{print $5}'); then
    echo "Error: Failed to check if SST-TF is supported" >&2
    exit 1
fi
if [[ ! "$supported" =~ ^[0-9]+$ ]]; then
    echo "Error: Invalid output from pcm-tpmi when checking support" >&2
    exit 1
fi
if [ "$supported" -eq 0 ]; then
    echo "SST-TF is not supported"
    exit 0
fi
# Is SST-TF enabled?
if ! enabled=$(pcm-tpmi 5 0x78 -d -b 9:9 -i 0 -e 0 | tail -n 2 | head -n 1 | awk '{print $5}'); then
    echo "Error: Failed to check if SST-TF is enabled" >&2
    exit 1
fi
if [[ ! "$enabled" =~ ^[0-9]+$ ]]; then
    echo "Error: Invalid output from pcm-tpmi when checking enabled status" >&2
    exit 1
fi
if [ "$enabled" -eq 0 ]; then
    echo "SST-TF is not enabled"
    exit 0
fi
echo "bucket,cores,AVX,AVX2,AVX-512,AVX-512 heavy,AMX"
# up to 5 buckets
for ((i=0; i<5; i++))
do
    # Get the # of cores in this bucket
    bithigh=$((i*8+7))
    bitlow=$((i*8))
    if ! numcores=$(pcm-tpmi 5 0x100 -d -b $bithigh:$bitlow -i 0 -e 0 | tail -n 2 | head -n 1 | awk '{print $5}'); then
        echo "Error: Failed to get number of cores for bucket $i" >&2
        exit 1
    fi
    if [[ ! "$numcores" =~ ^[0-9]+$ ]]; then
        echo "Error: Invalid output from pcm-tpmi when getting number of cores for bucket $i" >&2
        exit 1
    fi
    # if the number of cores is 0, skip this bucket
    if [ "$numcores" -eq 0 ]; then
        continue
    fi
    echo -n "$i,$numcores,"
    # Get the frequencies for this bucket
    bithigh=$((i*8+7)) # 8 bits per frequency
    bitlow=$((i*8))
    # 5 isa frequencies per bucket (AVX, AVX2, AVX-512, AVX-512 heavy, AMX)
    for((j=0; j<5; j++))
    do
        offset=$((j*8 + 264)) # 264 is 0x108 (SST_TF_INFO_2) AVX
        if ! freq=$(pcm-tpmi 5 $offset -d -b $bithigh:$bitlow -i 0 -e 0 | tail -n 2 | head -n 1 | awk '{print $5}'); then
            echo "Error: Failed to get frequency for instruction set $j in bucket $i" >&2
            exit 1
        fi
        if [[ ! "$freq" =~ ^[0-9]+$ ]]; then
            echo "Error: Invalid frequency value for instruction set $j in bucket $i" >&2
            exit 1
        fi
        echo -n "$freq"
        if [ $j -lt 4 ]; then
            echo -n ","
        fi
    done
    echo "" # finish the line
done
`,
		MicroArchitectures: []string{cpus.UarchGNR, cpus.UarchGNR_D, cpus.UarchDMR},
		Depends:            []string{"pcm-tpmi"},
		Superuser:          true,
	},
	SSTTFLPScriptName: {
		Name: SSTTFLPScriptName,
		ScriptTemplate: `# Is SST-TF supported?
if ! supported=$(pcm-tpmi 5 0xF8 -d -b 12:12 -i 0 -e 0 | tail -n 2 | head -n 1 | awk '{print $5}'); then
    echo "Error: Failed to check if SST-TF is supported" >&2
    exit 1
fi
if [[ ! "$supported" =~ ^[0-9]+$ ]]; then
    echo "Error: Invalid output from pcm-tpmi when checking support" >&2
    exit 1
fi

if [ "$supported" -eq 0 ]; then
    echo "SST-TF is not supported"
    exit 0
fi
# Is SST-TF enabled?
if ! enabled=$(pcm-tpmi 5 0x78 -d -b 9:9 -i 0 -e 0 | tail -n 2 | head -n 1 | awk '{print $5}'); then
    echo "Error: Failed to check if SST-TF is enabled" >&2
    exit 1
fi
if [[ ! "$enabled" =~ ^[0-9]+$ ]]; then
    echo "Error: Invalid output from pcm-tpmi when checking enabled status" >&2
    exit 1
fi

if [ "$enabled" -eq 0 ]; then
    echo "SST-TF is not enabled"
    exit 0
fi
echo "AVX,AVX2,AVX-512,AVX-512 heavy,AMX"
# Get the low priority core clip ratios (frequencies)
for((j=0; j<5; j++))
do
    bithigh=$((j*8+23))
    bitlow=$((j*8+16))
    if ! freq=$(pcm-tpmi 5 0xF8 -d -b $bithigh:$bitlow -i 0 -e 0 | tail -n 2 | head -n 1 | awk '{print $5}'); then
        echo "Error: Failed to get frequency for instruction set $j" >&2
        exit 1
    fi
    if [[ ! "$freq" =~ ^[0-9]+$ ]]; then
        echo "Error: Invalid frequency value for instruction set $j" >&2
        exit 1
    fi
    echo -n "$freq"
    if [ $j -ne 4 ]; then
        echo -n ","
    fi
done
echo "" # finish the line
`,
		MicroArchitectures: []string{cpus.UarchGNR, cpus.UarchGNR_D, cpus.UarchDMR},
		Depends:            []string{"pcm-tpmi"},
		Superuser:          true,
	},
	ChaCountScriptName: {
		Name: ChaCountScriptName,
		ScriptTemplate: `rdmsr 0x396
rdmsr 0x702
rdmsr 0x2FFE
`, // uncore client cha count, uncore cha count, uncore cha count spr
		Vendors:   []string{cpus.IntelVendor},
		Lkms:      []string{"msr"},
		Depends:   []string{"rdmsr"},
		Superuser: true,
	},
	IaaDevicesScriptName: {
		Name:           IaaDevicesScriptName,
		ScriptTemplate: "ls -1 /dev/iax",
	},
	DsaDevicesScriptName: {
		Name:           DsaDevicesScriptName,
		ScriptTemplate: "ls -1 /dev/dsa",
	},
	LshwScriptName: {
		Name:           LshwScriptName,
		ScriptTemplate: "timeout 30 lshw -businfo -numeric",
		Depends:        []string{"lshw"},
		Superuser:      true,
	},
	MeminfoScriptName: {
		Name:           MeminfoScriptName,
		ScriptTemplate: "cat /proc/meminfo",
	},
	TransparentHugePagesScriptName: {
		Name:           TransparentHugePagesScriptName,
		ScriptTemplate: "cat /sys/kernel/mm/transparent_hugepage/enabled",
	},
	NumaBalancingScriptName: {
		Name:           NumaBalancingScriptName,
		ScriptTemplate: "cat /proc/sys/kernel/numa_balancing",
	},
	NicInfoScriptName: {
		Name: NicInfoScriptName,
		ScriptTemplate: `for ifc_path in /sys/class/net/*; do
    ifc=$(basename "$ifc_path")
    if [ "$ifc" = "lo" ]; then
        continue
    fi
    if ! ethtool_out=$(ethtool "$ifc" 2>/dev/null); then
        continue
    fi
    if ! ethtool_i_out=$(ethtool -i "$ifc" 2>/dev/null); then
        continue
    fi
    echo "Interface: $ifc"
    udevadm_out=$(udevadm info --query=all --path=/sys/class/net/"$ifc")
    echo "Vendor ID: $(echo "$udevadm_out" | grep ID_VENDOR_ID= | cut -d'=' -f2)"
    echo "Model ID: $(echo "$udevadm_out" | grep ID_MODEL_ID= | cut -d'=' -f2)"
    vendor=$(echo "$udevadm_out" | grep ID_VENDOR_FROM_DATABASE= | cut -d'=' -f2)
    echo "Vendor: $vendor"
    model=$(echo "$udevadm_out" | grep ID_MODEL_FROM_DATABASE= | cut -d'=' -f2)
    # fall back to lspci if model is not available from udevadm, and trim vendor prefix if present (e.g. "Intel Ethernet Controller" -> "Ethernet Controller")
    if [ -z "$model" ]; then
        id_path=$(echo "$udevadm_out" | grep ID_PATH= | cut -d'=' -f2)
        bdf=${id_path##*-}
        # ID_PATH may include the domain (0000:49:00.0); lspci typically prints 49:00.0.
        if [[ "$bdf" == *:*:* ]]; then
            bdf=${bdf#*:}
        fi
        if [ -n "$bdf" ] && command -v lspci >/dev/null 2>&1; then
            model=$(lspci -s "$bdf" -i pci.ids.gz | awk 'NR == 1 { pos = index($0, ": "); if (pos > 0) print substr($0, pos + 2); exit }')
            if [ -n "$model" ] && [ -n "$vendor" ]; then
                model=$(awk -v vendor="$vendor" -v model="$model" 'BEGIN {
                    v = tolower(vendor)
                    m = tolower(model)
                    out = model
                    if (v != "" && substr(m, 1, length(v)) == v) {
                        out = substr(model, length(v) + 1)
                        sub(/^[[:space:]]+/, "", out)
                    }
                    print out
                }')
            fi
        fi
    fi
    echo "Model: $model"
    echo "MTU: $(cat /sys/class/net/"$ifc"/mtu 2>/dev/null)"
    echo "$ethtool_out"
    echo "$ethtool_i_out"
    if ethtool_c_out=$(ethtool -c "$ifc" 2>/dev/null); then
        echo "$ethtool_c_out"
    fi
    echo "MAC Address: $(cat /sys/class/net/"$ifc"/address 2>/dev/null)"
    echo "NUMA Node: $(cat /sys/class/net/"$ifc"/device/numa_node 2>/dev/null)"
    # Check if this is a virtual function
    if [ -L /sys/class/net/"$ifc"/device/physfn ]; then
        echo "Virtual Function: yes"
    else
        echo "Virtual Function: no"
    fi
    echo -n "CPU Affinity: "
    intlist=$( grep -e "$ifc" /proc/interrupts | cut -d':' -f1 | sed -e 's/^[[:space:]]*//' )
    for int in $intlist; do
        cpu=$( cat /proc/irq/"$int"/smp_affinity_list 2>/dev/null)
        printf "%s:%s;" "$int" "$cpu"
    done
    printf "\n"
    echo "TX Queues: $(ls -d /sys/class/net/"$ifc"/queues/tx-* | wc -l)"
    echo "RX Queues: $(ls -d /sys/class/net/"$ifc"/queues/rx-* | wc -l)"
    for q in /sys/class/net/"$ifc"/queues/tx-*; do
        if [ -f "$q/xps_cpus" ]; then
            echo "xps_cpus $(basename "$q"): $(cat "$q/xps_cpus")"
        fi
    done
    for q in /sys/class/net/"$ifc"/queues/rx-*; do
        if [ -f "$q/rps_cpus" ]; then
            echo "rps_cpus $(basename "$q"): $(cat "$q/rps_cpus")"
        fi
    done
    echo "----------------------------------------"
done
`,
		Depends:   []string{"ethtool", "lspci", "pci.ids.gz"},
		Superuser: true,
	},
	IRQBalanceScriptName: {
		Name:           IRQBalanceScriptName,
		ScriptTemplate: "pgrep irqbalance >/dev/null 2>&1 && echo 'Enabled' || echo 'Disabled'",
	},
	DiskInfoScriptName: {
		Name: DiskInfoScriptName,
		ScriptTemplate: `echo "NAME|MODEL|SIZE|MOUNTPOINT|FSTYPE|RQ-SIZE|MIN-IO|FIRMWARE|ADDR|NUMA|LINKSPEED|LINKWIDTH|MAXLINKSPEED|MAXLINKWIDTH"
lsblk -r -o NAME,MODEL,SIZE,MOUNTPOINT,FSTYPE,RQ-SIZE,MIN-IO -e7 -e1 \
| cut -d' ' -f1,2,3,4,5,6,7 --output-delimiter='|' \
| while IFS='|' read -r name model size mountpoint fstype rqsize minio ;
do
    # skip the lsblk output header
    if [ "$name" = "NAME" ] ; then
        continue
    fi
    fw=""
    addr=""
    numa=""
    curlinkspeed=""
    curlinkwidth=""
    maxlinkspeed=""
    maxlinkwidth=""
    # replace \x20 with space in model
    model=${model//\\x20/ }
    # if name refers to an NVMe device e.g, nvme0n1 - nvme99n99
    if [[ $name =~ ^(nvme[0-9]+)n[0-9]+$ ]]; then
        # get the name without the namespace
        nvme=${BASH_REMATCH[1]}
        if [ -f /sys/block/"$name"/device/firmware_rev ] ; then
            fw=$( cat /sys/block/"$name"/device/firmware_rev )
        fi
        if [ -f /sys/block/"$name"/device/address ] ; then
            addr=$( cat /sys/block/"$name"/device/address )
        fi
        if [ -d "/sys/block/$name/device/${nvme}" ]; then
            numa=$( cat /sys/block/"$name"/device/"${nvme}"/numa_node )
            curlinkspeed=$( cat /sys/block/"$name"/device/"${nvme}"/device/current_link_speed )
            curlinkwidth=$( cat /sys/block/"$name"/device/"${nvme}"/device/current_link_width )
            maxlinkspeed=$( cat /sys/block/"$name"/device/"${nvme}"/device/max_link_speed )
            maxlinkwidth=$( cat /sys/block/"$name"/device/"${nvme}"/device/max_link_width )
        elif [ -d "/sys/block/$name/device/device" ]; then
            numa=$( cat /sys/block/"$name"/device/device/numa_node )
            curlinkspeed=$( cat /sys/block/"$name"/device/device/current_link_speed )
            curlinkwidth=$( cat /sys/block/"$name"/device/device/current_link_width )
            maxlinkspeed=$( cat /sys/block/"$name"/device/device/max_link_speed )
            maxlinkwidth=$( cat /sys/block/"$name"/device/device/max_link_width )
        fi
    fi
    echo "$name|$model|$size|$mountpoint|$fstype|$rqsize|$minio|$fw|$addr|$numa|$curlinkspeed|$curlinkwidth|$maxlinkspeed|$maxlinkwidth"
done
`,
	},
	HdparmScriptName: {
		Name: HdparmScriptName,
		ScriptTemplate: `lsblk -d -r -o NAME -e7 -e1 -n | while read -r device ; do
    hdparm -i /dev/"$device"
done
`,
		Superuser: true,
	},
	DfScriptName: {
		Name:           DfScriptName,
		ScriptTemplate: `df -h`,
	},
	FindMntScriptName: {
		Name:           FindMntScriptName,
		ScriptTemplate: `findmnt -r`,
		Superuser:      true,
	},
	CveScriptName: {
		Name:           CveScriptName,
		ScriptTemplate: "timeout 90 spectre-meltdown-checker.sh --batch text",
		Superuser:      true,
		Lkms:           []string{"msr"},
		Depends:        []string{"spectre-meltdown-checker.sh", "rdmsr"},
	},
	ProcessListScriptName: {
		Name:           ProcessListScriptName,
		ScriptTemplate: `ps -eo pid,ppid,%cpu,%mem,rss,command --sort=-%cpu,-pid | grep -v "]" | head -n 20`,
		Sequential:     true,
	},
	IpmitoolSensorsScriptName: {
		Name:           IpmitoolSensorsScriptName,
		ScriptTemplate: "LC_ALL=C timeout 30 ipmitool sdr list full",
		Superuser:      true,
		Depends:        []string{"ipmitool"},
	},
	IpmitoolChassisScriptName: {
		Name:           IpmitoolChassisScriptName,
		ScriptTemplate: "LC_ALL=C timeout 30 ipmitool chassis status",
		Superuser:      true,
		Depends:        []string{"ipmitool"},
	},
	IpmitoolEventsScriptName: {
		Name:           IpmitoolEventsScriptName,
		ScriptTemplate: `LC_ALL=C timeout 30 ipmitool sel elist | tail -n20 | cut -d'|' -f2-`,
		Superuser:      true,
		Lkms:           []string{"ipmi_devintf", "ipmi_si"},
		Depends:        []string{"ipmitool"},
	},
	TmeScriptName: {
		Name: TmeScriptName,
		ScriptTemplate: `output=$(dmesg | grep -i "x86/tme")
if [[ $output == *"not enabled by BIOS"* ]]; then
    echo "Disabled"
elif [[ $output == *"enabled"* ]]; then
    echo "Enabled"
else
    echo "Unknown"
fi`,
		Superuser: true,
	},
	KernelLogScriptName: {
		Name:           KernelLogScriptName,
		ScriptTemplate: "dmesg --kernel --human --nopager | tail -n20",
		Superuser:      true,
	},
	PMUDriverVersionScriptName: {
		Name:           PMUDriverVersionScriptName,
		ScriptTemplate: `dmesg | grep -A 1 "Intel PMU driver" | tail -1 | awk '{print $NF}'`,
		Superuser:      true,
		Vendors:        []string{cpus.IntelVendor},
	},
	PMUBusyScriptName: {
		Name: PMUBusyScriptName,
		ScriptTemplate: `# define the list of PMU counters
pmu_counters=(0x30a 0x309 0x30b 0x30c 0xc1 0xc2 0xc3 0xc4 0xc5 0xc6 0xc7 0xc8)

# define the number of times to loop, i.e., read the MSR value
num_loops=6

# initialize an associative array to store the values for each PMU counter
declare -A pmu_values

# read the value of the msr represented by the hex value num_loops times for each PMU counter
for ((j=1; j<=num_loops; j++)); do
    for i in "${pmu_counters[@]}"; do
        val=$(rdmsr $i | tr -d '\n')
        # if the value isn't a hex value, go on to next hex value
        if [[ ! $val =~ ^[0-9a-fA-F]+$ ]]; then
            echo "$i Unknown"
            continue 2
        fi
        # append the value to the array for the current PMU counter
        pmu_values[$i]+="$val "
    done
done

# check if the first and last value in the array are the same for each PMU counter
for i in "${pmu_counters[@]}"; do
    # convert the space-separated string to an array
    arr=(${pmu_values[$i]})
    if [ ${arr[0]} == ${arr[5]} ]; then
        echo "$i Inactive"
    else
        echo "$i Active"
    fi
    # print the full list of PMU values
    echo "Values: ${pmu_values[$i]}"
done
`,
		Superuser: true,
		Vendors:   []string{cpus.IntelVendor},
		Lkms:      []string{"msr"},
		Depends:   []string{"rdmsr"},
	},
	GaudiInfoScriptName: {
		Name:           GaudiInfoScriptName,
		ScriptTemplate: `hl-smi -Q module_id,serial,bus_id,driver_version -f csv`,
		Vendors:        []string{cpus.IntelVendor},
	},
	GaudiFirmwareScriptName: {
		Name:           GaudiFirmwareScriptName,
		ScriptTemplate: `hl-smi --fw-version`,
		Vendors:        []string{cpus.IntelVendor},
	},
	GaudiNumaScriptName: {
		Name:           GaudiNumaScriptName,
		ScriptTemplate: `hl-smi topo -N`,
		Vendors:        []string{cpus.IntelVendor},
	},
	GaudiArchitectureScriptName: {
		Name: GaudiArchitectureScriptName,
		ScriptTemplate: `# Determine the default HL_DEVICE based on PCI ID
__DEFAULT_HL_DEVICE=
__pcidev=$(grep PCI_ID /sys/bus/pci/devices/*/uevent | grep -i 1da3: || echo "")
if echo $__pcidev | grep -qE '1000|1001|1010|1011'; then
    __DEFAULT_HL_DEVICE="gaudi"
elif echo $__pcidev | grep -qE '1020|1030'; then
    __DEFAULT_HL_DEVICE="gaudi2"
elif echo $__pcidev | grep -qE '106[0-9]'; then
    __DEFAULT_HL_DEVICE="gaudi3"
fi
echo $__DEFAULT_HL_DEVICE
`,
		Vendors: []string{cpus.IntelVendor},
	},
	ArmImplementerScriptName: {
		Name:           ArmImplementerScriptName,
		ScriptTemplate: "grep -i \"^CPU implementer\" /proc/cpuinfo | head -1 | awk '{print $NF}'",
		Architectures:  []string{cpus.ARMArchitecture},
	},
	ArmPartScriptName: {
		Name:           ArmPartScriptName,
		ScriptTemplate: "grep -i \"^CPU part\" /proc/cpuinfo | head -1 | awk '{print $NF}'",
		Architectures:  []string{cpus.ARMArchitecture},
	},
	ArmDmidecodePartScriptName: {
		Name:           ArmDmidecodePartScriptName,
		ScriptTemplate: "dmidecode -t processor | grep -m 1 \"Part Number\" | awk -F': ' '{print $2}'",
		Architectures:  []string{cpus.ARMArchitecture},
		Superuser:      true,
		Depends:        []string{"dmidecode"},
	},
	MemoryLoadedLatencyBenchmarkScriptName: {
		Name:           MemoryLoadedLatencyBenchmarkScriptName,
		ScriptTemplate: mlcBenchmarkScript(mlcBufferSetupMemory, "--loaded_latency -b${BUF_KB} -X"),
		Superuser:      true,
		Lkms:           []string{"msr"},
		Depends:        []string{"mlc"},
		Sequential:     true,
	},
	MemoryNUMABandwidthMatrixBenchmarkScriptName: {
		Name:           MemoryNUMABandwidthMatrixBenchmarkScriptName,
		ScriptTemplate: mlcBenchmarkScript(mlcBufferSetupMemory, "--bandwidth_matrix -b${BUF_KB} -X"),
		Superuser:      true,
		Lkms:           []string{"msr"},
		Depends:        []string{"mlc"},
		Sequential:     true,
	},
	MemoryNUMALatencyMatrixBenchmarkScriptName: {
		Name:           MemoryNUMALatencyMatrixBenchmarkScriptName,
		ScriptTemplate: mlcBenchmarkScript(mlcBufferSetupMemory, "--latency_matrix -b${BUF_KB} -X"),
		Superuser:      true,
		Lkms:           []string{"msr"},
		Depends:        []string{"mlc"},
		Sequential:     true,
	},
	L1IdleLatencyBenchmarkScriptName: {
		Name:           L1IdleLatencyBenchmarkScriptName,
		ScriptTemplate: mlcBenchmarkScript(mlcBufferSetupL1, "--idle_latency -b${BUF_KB} -t10 -c1 -i1"),
		Superuser:      true,
		Lkms:           []string{"msr"},
		Depends:        []string{"mlc"},
		Sequential:     true,
	},
	L2IdleLatencyBenchmarkScriptName: {
		Name:           L2IdleLatencyBenchmarkScriptName,
		ScriptTemplate: mlcBenchmarkScript(mlcBufferSetupL2, "--idle_latency -b${BUF_KB} -t10 -c1 -i3"),
		Superuser:      true,
		Lkms:           []string{"msr"},
		Depends:        []string{"mlc"},
		Sequential:     true,
	},
	L3IdleLatencyBenchmarkScriptName: {
		Name:           L3IdleLatencyBenchmarkScriptName,
		ScriptTemplate: mlcBenchmarkScript(mlcBufferSetupL3, "--idle_latency -b${BUF_KB} -t10 -c1 -i3"),
		Superuser:      true,
		Lkms:           []string{"msr"},
		Depends:        []string{"mlc"},
		Sequential:     true,
	},
	L1MaxBandwidthBenchmarkScriptName: {
		Name:           L1MaxBandwidthBenchmarkScriptName,
		ScriptTemplate: mlcBenchmarkScript(mlcBufferSetupL1, "--loaded_latency -d0 -T -b${BUF_KB} -t10"),
		Superuser:      true,
		Lkms:           []string{"msr"},
		Depends:        []string{"mlc"},
		Sequential:     true,
	},
	L2MaxBandwidthBenchmarkScriptName: {
		Name:           L2MaxBandwidthBenchmarkScriptName,
		ScriptTemplate: mlcBenchmarkScript(mlcBufferSetupL2, "--loaded_latency -d0 -T -b${BUF_KB} -t10"),
		Superuser:      true,
		Lkms:           []string{"msr"},
		Depends:        []string{"mlc"},
		Sequential:     true,
	},
	L3MaxBandwidthBenchmarkScriptName: {
		Name:           L3MaxBandwidthBenchmarkScriptName,
		ScriptTemplate: mlcBenchmarkScript(mlcBufferSetupL3BW, "--loaded_latency -d0 -T -b${BUF_KB} -t10"),
		Superuser:      true,
		Lkms:           []string{"msr"},
		Depends:        []string{"mlc"},
		Sequential:     true,
	},
	SpeedBenchmarkScriptName: {
		Name: SpeedBenchmarkScriptName,
		ScriptTemplate: `methods=$( stress-ng --cpu 1 --cpu-method x 2>&1 | cut -d":" -f2 | cut -c 6- )
for method in $methods; do
    printf "%s " "$method"
    stress-ng --cpu 0 -t 1 --cpu-method "$method" --metrics-brief 2>&1 | tail -1 | awk '{print $9}'
done
`,
		Superuser:  false,
		Depends:    []string{"stress-ng"},
		Sequential: true,
	},
	FrequencyBenchmarkScriptName: {
		Name:          FrequencyBenchmarkScriptName,
		Architectures: []string{cpus.X86Architecture},
		ScriptTemplate: `# Function to expand a range of numbers, e.g. "0-24", into an array of numbers
expand_range() {
    local range=$1
    local expanded=()
    IFS=',' read -ra parts <<< "$range"
    for part in "${parts[@]}"; do
        if [[ $part == *-* ]]; then
            IFS='-' read -ra limits <<< "$part"
            for ((i=${limits[0]}; i<=${limits[1]}; i++)); do
                expanded+=("$i")
            done
        else
            expanded+=("$part")
        fi
    done
    echo "${expanded[@]}"
}

num_cores_per_socket=$( lscpu | grep -E 'Core\(s\) per socket:' | head -1 | awk '{print $4}' )
# echo "Number of cores per socket: $num_cores_per_socket"
family=$(lscpu | grep -E '^CPU family:' | awk '{print $3}')
model=$(lscpu | grep -E '^Model:' | awk '{print $2}')

# if GNR or CWF (family 6, model 173 or 221), we need to interleave the core-ids across dies
if [ $family -eq 6 ] && { [ $model -eq 173 ] || [ $model -eq 221 ]; }; then
    # count the total number of compute dies
    output=$(pcm-tpmi 2 0x10 -d -b 26:26)
    compute_die_count=0
    while read -r line; do
        if [[ $line == *"entry"* && $line == *"instance"* && $line == *"value 0"* ]]; then
            compute_die_count=$((compute_die_count + 1))
        fi
    done <<< "$output"
    if [ $compute_die_count -eq 0 ]; then
        echo "Error: Failed to get compute die count from pcm-tpmi output" >&2
        exit 1
    fi
    # echo "Number of compute dies: $compute_die_count"
    num_sockets=$(lscpu | grep -E '^Socket\(s\):' | awk '{print $2}')
    if [ $num_sockets -eq 0 ]; then
        echo "Error: Failed to get number of sockets" >&2
        exit 1
    fi
    # echo "Number of sockets: $num_sockets"
    dies_per_socket=$(( compute_die_count / num_sockets ))
    # echo "Number of dies per socket: $dies_per_socket"
    cores_per_die=$((num_cores_per_socket / dies_per_socket))
    # echo "Number of cores per die: $cores_per_die"

    # Array to hold the expanded core lists for each die
    declare -a core_lists

    # Loop through each die in the first socket and expand the core IDs
    for ((i=0; i<dies_per_socket; i++)); do
        core_range_start=$((i * cores_per_die))
        core_range_end=$((core_range_start + cores_per_die - 1))
        core_range="$core_range_start-$core_range_end"
        # echo "Core range for die $i: $core_range"
        core_list=$(expand_range "$core_range")
        core_lists+=("$core_list")
    done

    # Interleave the core IDs from each die
    interleaved_cores=()
    max_length=0

    # Find the maximum length of the core lists
    for core_list in "${core_lists[@]}"; do
        core_array=($core_list)
        if (( ${#core_array[@]} > max_length )); then
            max_length=${#core_array[@]}
        fi
    done

    # Interleave the core IDs
    for ((i=0; i<max_length; i++)); do
        for core_list in "${core_lists[@]}"; do
            core_array=($core_list)
            if (( i < ${#core_array[@]} )); then
                interleaved_cores+=("${core_array[i]}")
            fi
        done
    done

    # Form the interleaved core IDs into a comma-separated list
    interleaved_core_list=$(IFS=,; echo "${interleaved_cores[*]}")
    # echo "Interleaved core IDs: $interleaved_core_list"
    cpu_ids="--cpuids=$interleaved_core_list"
else
    cpu_ids=""
fi

avx-turbo --min-threads=1 --max-threads=$num_cores_per_socket --test scalar_iadd,avx256_fma,avx512_fma --iters=100000 $cpu_ids
`,
		Superuser:  true,
		Lkms:       []string{"msr"},
		Depends:    []string{"avx-turbo", "pcm-tpmi"},
		Sequential: true,
	},
	PowerBenchmarkScriptName: {
		Name:           PowerBenchmarkScriptName,
		Architectures:  []string{cpus.X86Architecture},
		ScriptTemplate: `((turbostat -i 2 2>/dev/null &) ; stress-ng --cpu 0 --bsearch 0 -t 60s >/dev/null 2>&1 ; pkill -9 -f turbostat)`,
		Superuser:      true,
		Lkms:           []string{"msr"},
		Depends:        []string{"turbostat", "stress-ng"},
		Sequential:     true,
	},
	IdlePowerBenchmarkScriptName: {
		Name:           IdlePowerBenchmarkScriptName,
		Architectures:  []string{cpus.X86Architecture},
		ScriptTemplate: `turbostat -i 2 -n 2 2>/dev/null`,
		Superuser:      true,
		Lkms:           []string{"msr"},
		Depends:        []string{"turbostat"},
		Sequential:     true,
	},
	StorageBenchmarkScriptName: {
		Name: StorageBenchmarkScriptName,
		ScriptTemplate: `
test_dir=$(mktemp -d --tmpdir="{{.StorageDir}}")
numjobs_bw=16
file_size_bw_g=1
space_needed_bw_k=$(( (file_size_bw_g + 1) * 1024 * 1024 * numjobs_bw )) # space needed in kilobytes: (file_size_bw_g + 1) GB per job
runtime=30s

# check if .StorageDir is a directory
if [[ ! -d "{{.StorageDir}}" ]]; then
        echo "ERROR: {{.StorageDir}} does not exist"
        exit 1
fi
# check if .StorageDir is writeable
if [[ ! -w "{{.StorageDir}}" ]]; then
        echo "ERROR: {{.StorageDir}} is not writeable"
        exit 1
fi
# check if .StorageDir has enough space
# example output for df -P /tmp:
# Filesystem     1024-blocks      Used Available Capacity Mounted on
# /dev/sdd        1055762868 196668944 805390452      20% /
available_space=$(df -P "{{.StorageDir}}" | awk 'NR==2 {print $4}')
if [[ $available_space -lt $space_needed_bw_k ]]; then
        echo "ERROR: {{.StorageDir}} has ${available_space}K available space. A minimum of ${space_needed_bw_k}K is required to run the IO bandwidth benchmark job."
        exit 1
fi

sync
/sbin/sysctl -w vm.drop_caches=3 || true

FIO_JOBFILE=$(mktemp $test_dir/fio-job-XXXXXX.fio)
cat > $FIO_JOBFILE <<EOF
[global]
ioengine=libaio
direct=1
size=5G
ramp_time=5s
time_based
create_on_open=1
unlink=1
directory=$test_dir

[iodepth_1_bs_4k_rand]
wait_for_previous
runtime=${runtime}
rw=randrw
iodepth=1
blocksize=4k
iodepth_batch_submit=1
iodepth_batch_complete_max=1

[iodepth_256_bs_4k_rand]
wait_for_previous
runtime=${runtime}
rw=randrw
iodepth=256
blocksize=4k
iodepth_batch_submit=256
iodepth_batch_complete_max=256

[iodepth_1_bs_1M_numjobs_${numjobs_bw}]
wait_for_previous
size=${file_size_bw_g}G
runtime=${runtime}
rw=readwrite
iodepth=1
iodepth_batch_submit=1
iodepth_batch_complete_max=1
blocksize=1M
numjobs=$numjobs_bw
group_reporting=1

[iodepth_64_bs_1M_numjobs_${numjobs_bw}]
wait_for_previous
size=${file_size_bw_g}G
runtime=${runtime}
rw=readwrite
iodepth=64
iodepth_batch_submit=64
iodepth_batch_complete_max=64
blocksize=1M
numjobs=$numjobs_bw
group_reporting=1
EOF

fio --output-format=json $FIO_JOBFILE

rm -rf $test_dir
`,
		Superuser:  true,
		Sequential: true,
		Depends:    []string{"fio"},
	},
	// telemetry scripts
	MpstatTelemetryScriptName: {
		Name: MpstatTelemetryScriptName,
		ScriptTemplate: `interval={{.Interval}}
duration={{.Duration}}
if [ $duration -ne 0 ] && [ $interval -ne 0 ]; then
    count=$((duration / interval))
fi
LC_TIME=C mpstat -u -T -I SCPU -P ALL $interval $count
`,
		Superuser: false,
		Lkms:      []string{},
		Depends:   []string{"mpstat"},
	},
	IostatTelemetryScriptName: {
		Name: IostatTelemetryScriptName,
		ScriptTemplate: `interval={{.Interval}}
duration={{.Duration}}
if [ $duration -ne 0 ] && [ $interval -ne 0 ]; then
    count=$((duration / interval))
fi
S_TIME_FORMAT=ISO iostat -d -t $interval $count | sed '/^loop/d'
`,
		Superuser: false,
		Lkms:      []string{},
		Depends:   []string{"iostat"},
	},
	MemoryTelemetryScriptName: {
		Name: MemoryTelemetryScriptName,
		ScriptTemplate: `interval={{.Interval}}
duration={{.Duration}}
if [ $duration -ne 0 ] && [ $interval -ne 0 ]; then
    count=$((duration / interval))
fi
LC_TIME=C sar -r $interval $count
`,
		Superuser: false,
		Lkms:      []string{},
		Depends:   []string{"sar", "sadc"},
	},
	NetworkTelemetryScriptName: {
		Name: NetworkTelemetryScriptName,
		ScriptTemplate: `interval={{.Interval}}
duration={{.Duration}}
if [ $duration -ne 0 ] && [ $interval -ne 0 ]; then
    count=$((duration / interval))
fi
LC_TIME=C sar -n DEV $interval $count
`,
		Superuser: false,
		Lkms:      []string{},
		Depends:   []string{"sar", "sadc"},
	},
	TurbostatTelemetryScriptName: {
		Name:          TurbostatTelemetryScriptName,
		Architectures: []string{cpus.X86Architecture},
		ScriptTemplate: `interval={{.Interval}}
duration={{.Duration}}
if [ $duration -ne 0 ] && [ $interval -ne 0 ]; then
    count=$((duration / interval))
    count="-n $count"
else
    count=""
fi
echo TIME: $(date +"%H:%M:%S")
echo INTERVAL: $interval
turbostat -i $interval $count
`,
		Superuser: true,
		Lkms:      []string{"msr"},
		Depends:   []string{"turbostat"},
	},
	InstructionTelemetryScriptName: {
		Name: InstructionTelemetryScriptName,
		ScriptTemplate: `interval={{.Interval}}
duration={{.Duration}}
pid={{.InstrMixPID}}

min_fd_limit=4096

cleanup_done=0

finalize() {
    if [ $cleanup_done -eq 1 ]; then
        return
    fi
    cleanup_done=1
    
    # Explicitly write to fd 2 to ensure it reaches stderr
    echo "Finalizing instruction mix telemetry (pw_pid=$pw_pid)..." 1>&2
    
    # kill the processwatch pipeline if it is still running
    if [ -n "${pw_pid:-}" ] && [ "$pw_pid" -gt 0 ]; then
        # Try SIGTERM first
        kill -TERM "$pw_pid" 2>/dev/null || true
        sleep 0.1
        # Then SIGKILL if needed
        kill -KILL "$pw_pid" 2>/dev/null || true
    fi
}
trap finalize INT TERM EXIT

# processwatch opens perf_event file descriptors per monitored CPU. On large
# systems, the default soft open-file limit can be too low and libbpf fails with
# "Too many open files" while attaching insn_collect.
cpu_count=$(getconf _NPROCESSORS_ONLN 2>/dev/null || nproc 2>/dev/null || echo 1)
required_fd_limit=$((cpu_count * 2 + 128))
if [ "$required_fd_limit" -lt "$min_fd_limit" ]; then
    required_fd_limit=$min_fd_limit
fi

current_fd_limit=$(ulimit -Sn)
if [ "$current_fd_limit" = "unlimited" ]; then
    current_fd_limit=$required_fd_limit
fi

if [ "$current_fd_limit" -lt "$required_fd_limit" ]; then
    hard_fd_limit=$(ulimit -Hn)
    if [ "$hard_fd_limit" = "unlimited" ] || [ "$hard_fd_limit" -ge "$required_fd_limit" ]; then
        ulimit -Sn "$required_fd_limit" 2>/dev/null || true
    fi
    current_fd_limit=$(ulimit -Sn)
fi

if [ "$current_fd_limit" = "unlimited" ]; then
    current_fd_limit=$required_fd_limit
fi

if [ "$current_fd_limit" -lt "$required_fd_limit" ]; then
    echo "instruction telemetry requires at least $required_fd_limit open files for $cpu_count CPUs, but the current soft limit is $current_fd_limit" 1>&2
    echo "increase the open file limit (ulimit -n) or reduce the number of monitored CPUs before retrying instruction telemetry" 1>&2
    exit 1
fi

if [ $duration -ne 0 ] && [ $interval -ne 0 ]; then
    count=$((duration / interval))
    arg_count="-n $count"
fi
if [ $interval -ne 0 ]; then
    arg_interval="-i $interval"
fi
echo TIME: "$(date +"%H:%M:%S")"
echo INTERVAL: $interval
# if no PID specified, increase the sampling interval (defaults to 100,000) to reduce overhead
if [ $pid -eq 0 ]; then
    arg_sampling_rate="-s {{.InstrMixFrequency}}"
else
    arg_pid="-p $pid"
fi
# -c: CSV output, -a: all categories, -p: PID, -s: sampling rate, -i: interval, -n: count
# example output:
# interval,pid,name,INVALID,ADOX_ADCX,AES
# 0,ALL,ALL,0.000000,0.000000,0.000000,0.000000
# 0,2038501,stress-ng-cpu,0.000000,0.000000,0.000000,0.000000
# We only need the header line and the subsequent "ALL" lines (for each interval)
# Filter output: keep header (NR==1) and lines where 2nd and 3rd columns are ALL
( processwatch -c -a "$arg_pid" "$arg_sampling_rate" "$arg_interval" "$arg_count" | awk -F',' 'NR==1 || ($2=="ALL" && $3=="ALL")' ) &
pw_pid=$!
# wait for processwatch subshell to finish. It will finish naturally if a duration is provided,
# otherwise it will be killed in the finalize() function upon receiving a signal.
wait $pw_pid 2>/dev/null || true
finalize
`,
		Superuser: true,
		Lkms:      []string{"msr"},
		Depends:   []string{"processwatch"},
	},
	GaudiTelemetryScriptName: {
		Name: GaudiTelemetryScriptName,
		ScriptTemplate: `
if command -v {{.GaudiHlsmiPath}} &> /dev/null; then
    {{.GaudiHlsmiPath}} --query-aip=timestamp,name,temperature.aip,module_id,utilization.aip,memory.total,memory.free,memory.used,power.draw --format=csv,nounits -l {{.Interval}} -d {{.Duration}}
else
    echo "hl-smi not found at {{.GaudiHlsmiPath}}" >&2
    exit 1
fi
`,
		Superuser: true,
	},
	PDUTelemetryScriptName: {
		Name: PDUTelemetryScriptName,
		ScriptTemplate: `
duration={{.Duration}}       # total duration in seconds
interval={{.Interval}}       # time between readings in seconds
pdu="{{.PDUHost}}"           # PDU hostname or IP address (must not start with protocol like http://, may include port)
pdu_ip=$(echo "$pdu" | awk -F/ '{print $NF}' | awk -F: '{print $1}') # remove http:// or https:// and port if present
pdu_username="{{.PDUUser}}"
pdu_password="{{.PDUPassword}}"
pdu_outletgroup="{{.PDUOutlet}}"
pdu_outletlist="{{.PDUOutletList}}"  # space separated outlet numbers, takes precedence over outlet group
count=$((duration / interval))
echo "Timestamp,ActivePower(W)"
expected=$(echo $pdu_outletlist | wc -w)  # number of outlets to sum
sum_readings() {
    if [ "$expected" -eq 1 ]; then
        cat
    else
        awk -v n="$expected" '{s+=$1; c++} END {if (c == n) printf "%.3f", s}'
    fi
}
trap 'exit 0' INT TERM
for ((i=0; duration == 0 || i < count; i++)); do  # duration 0 runs until interrupted
    timestamp=$(date +%H:%M:%S)
    # if no outletlist is provided, use the outlet group instead
    if [ -z "$pdu_outletlist" ]; then
        raw=$(no_proxy=$pdu_ip curl --max-time $interval -sS -k -u "$pdu_username:$pdu_password" \
            -d "{'jsonrpc':'2.0','method':'getReading'}" \
            "https://${pdu}/model/outletgroup/${pdu_outletgroup}/activePower")
    else
        # for each outlet in the outlet list, construct the bulk request
        bulk_requests=""
        for outlet in $pdu_outletlist; do
            rid="/model/outlet/$((outlet - 1))/activePower"  # PDU model index is 0-based, outlet labels are 1-based
            json="{\"id\":$outlet,\"jsonrpc\":\"2.0\",\"method\":\"getReading\"}"
            bulk_requests+="{\"rid\":\"$rid\",\"json\":$json},"
        done
        bulk_requests=${bulk_requests%,}  # remove trailing comma
        raw=$(no_proxy=$pdu_ip curl --max-time $interval -sS -k -u "$pdu_username:$pdu_password" -H 'Content-Type: application/json' \
            -d "{\"id\":1,\"jsonrpc\":\"2.0\",\"method\":\"performBulk\",\"params\":{\"requests\":[$bulk_requests]}}" \
            "https://${pdu}/bulk")
    fi
    # Check if curl succeeded, a timeout (curl exit 28) is logged as a blank sample
    rc=$?
    if [ $rc -eq 28 ]; then
        echo "$timestamp,"
        continue  # curl already waited the full interval
    fi
    if [ $rc -ne 0 ] || [ -z "$raw" ]; then
        echo "ERROR: Failed to retrieve data from PDU" >&2
        exit 1
    fi
    # Parse the value(s); bulk responses are summed and must include every outlet
    if [ -z "$pdu_outletlist" ]; then
        response=$(echo "$raw" | jq -r '.result._ret_.value // empty' 2> /dev/null)
    else
        response=$(echo "$raw" | jq -r '.result.responses[].json.result._ret_.value | numbers' 2> /dev/null | sum_readings)
    fi
    if [ -z "$response" ]; then
        echo "ERROR: Invalid response format or missing value" >&2
        exit 1
    fi
    # a zero reading is logged as a blank sample
    if awk -v v="$response" 'BEGIN {exit !(v == 0)}'; then
        response=""
    fi
    echo "$timestamp,$response"
    sleep $interval
done
`,
		Superuser: false,
	},
	KernelTelemetryScriptName: {
		Name: KernelTelemetryScriptName,
		ScriptTemplate: `interval={{.Interval}}
duration={{.Duration}}

START_TIME=$(date +%s)
PREV_STAT=()
PREV_VM=()

cleanup() {
  exit 0
}

trap cleanup SIGINT SIGTERM

echo "timestamp,\
ctx_switches_per_sec,\
minor_faults_per_sec,major_faults_per_sec,\
pgscan_per_sec,pgsteal_per_sec,\
swapin_per_sec,swapout_per_sec"

read_stat() {
  grep -E '^ctxt' /proc/stat
}

read_vm() {
  grep -E '^(pgfault|pgmajfault|pgscan_|pgsteal_|pswpin|pswpout)' /proc/vmstat
}

while true; do
  NOW=$(date +%s)
  TIMESTAMP=$(date +%H:%M:%S)

  STAT_NOW="$(read_stat)"
  VM_NOW="$(read_vm)"

  if [[ -n "$PREV_STAT" ]]; then

    ctx_prev=$(echo "$PREV_STAT" | awk '/ctxt/{print $2}')
    ctx_now=$(echo "$STAT_NOW" | awk '/ctxt/{print $2}')
    ctx_rate=$(awk "BEGIN {printf \"%.2f\", ($ctx_now-$ctx_prev)/$interval}")

    get_vm_delta() {
      local key="$1"
      local prev=$(echo "$PREV_VM" | awk -v k="$key" '$1==k {print $2}')
      local now=$(echo "$VM_NOW" | awk -v k="$key" '$1==k {print $2}')
      awk "BEGIN {printf \"%.2f\", ($now-$prev)/$interval}"
    }

    minflt=$(get_vm_delta pgfault)
    majflt=$(get_vm_delta pgmajfault)

    pgscan=$(awk "BEGIN {printf \"%.2f\", ( \
      $(echo "$VM_NOW" | awk '/pgscan_/{s+=$2} END{print s}') - \
      $(echo "$PREV_VM" | awk '/pgscan_/{s+=$2} END{print s}') \
      )/$interval}")

    pgsteal=$(awk "BEGIN {printf \"%.2f\", ( \
      $(echo "$VM_NOW" | awk '/pgsteal_/{s+=$2} END{print s}') - \
      $(echo "$PREV_VM" | awk '/pgsteal_/{s+=$2} END{print s}') \
      )/$interval}")

    swapin=$(get_vm_delta pswpin)
    swapout=$(get_vm_delta pswpout)

    echo "$TIMESTAMP,$ctx_rate,\
$minflt,$majflt,$pgscan,$pgsteal,\
$swapin,$swapout"
  fi

  PREV_STAT="$STAT_NOW"
  PREV_VM="$VM_NOW"

  [[ "$duration" -ne 0 && $((NOW - START_TIME)) -ge "$duration" ]] && exit 0

  sleep "$interval"
done
`,
		Superuser: false,
	},
	SyscallsTelemetryScriptName: {
		Name: SyscallsTelemetryScriptName,
		ScriptTemplate: `interval={{.Interval}}
duration={{.Duration}}

INTERVAL_MS=$((interval * 1000))
PERF_PID=""

cleanup() {
  if [[ -n "$PERF_PID" ]]; then
    kill -0 "$PERF_PID" 2>/dev/null && kill -INT "$PERF_PID" 2>/dev/null || true
  fi
  exit 0
}
trap cleanup INT TERM

# Enumerate syscall enter events dynamically.
#
# Uses 'perf list tracepoint' to enumerate events safely. Bare 'perf list' will fault the
# kernel on affected targets leaving it in D state and unreachable.
EVENTS=$(perf list tracepoint | awk '/^[[:space:]]*syscalls:sys_enter_/ {print $1}' | paste -sd,)

if [[ -z "$EVENTS" ]]; then
  echo "No syscalls:sys_enter_* events found" >&2
  exit 1
fi

# Count number of event types to know when an interval is complete
NUM_EVENTS=$(echo "$EVENTS" | tr ',' '\n' | wc -l)

echo "timestamp,syscalls_per_sec"

if [[ "$duration" -eq 0 ]]; then
  PERF_CMD=(sleep infinity)
else
  # Add one extra interval to ensure we get all data points
  PERF_CMD=(sleep "$((duration + interval))")
fi

perf stat -a \
  -e "$EVENTS" \
  --interval-print "$INTERVAL_MS" \
  "${PERF_CMD[@]}" 2>&1 | \
stdbuf -oL awk -v interval="$interval" -v num_events="$NUM_EVENTS" -v duration="$duration" '
  BEGIN {
    OFS = ","
    interval_total = 0
    event_count = 0
    intervals_printed = 0
    max_intervals = (duration > 0) ? int(duration / interval) : 0
  }

  /syscalls:sys_enter_/ {
    gsub(",", "", $2)
    interval_total += $2
    event_count++

    # When we have seen all events for this interval, print and reset
    if (event_count >= num_events) {
      cmd = "date +%H:%M:%S"
      cmd | getline timestamp
      close(cmd)
      rate = interval_total / interval
      printf "%s,%.2f\n", timestamp, rate
      fflush()
      intervals_printed++
      interval_total = 0
      event_count = 0

      # Exit after printing the expected number of intervals
      if (max_intervals > 0 && intervals_printed >= max_intervals) {
        exit 0
      }
    }
  }
' &
PERF_PID=$!
wait $PERF_PID
`,
		Superuser: true,
		Depends:   []string{"perf"},
	},
	// flamegraph scripts
	FlameGraphScriptName: {
		Name: FlameGraphScriptName,
		ScriptTemplate: `# Combined (perf record and async profiler) call stack collection
pids={{.PIDs}}
duration={{.Duration}}
frequency={{.Frequency}}
maxdepth={{.MaxDepth}}
perf_event={{.PerfEvent}}
dual_native_stacks={{.DualNativeStacks}}
read -r -a asprof_arguments <<< "{{.AsprofArguments}}"

ap_interval=0
if [ "$frequency" -ne 0 ]; then
    ap_interval=$((1000000000 / frequency))
fi

# Prefer system installed perf over bundled perf to avoid kernel incompatibilities as we're
# occasionally seeing crashes from perf script with the bundled perf that don't occur with 
# the system perf. This is likely due to the bundled perf being built on a different kernel
# version than the one it's running on.
PERF_CMD="perf"
# Search for all occurrences of perf in PATH
if type -P -a perf >/dev/null 2>&1; then
    for p in $(type -P -a perf); do
        # Exclude the bundled perf in the current working directory
        if [[ "$p" != "$PWD/"* ]] && [[ "$p" != "./"* ]] && [[ "$p" != "perf" ]]; then
            # Verify the found perf actually works. On some distros (e.g., Ubuntu),
            # /usr/bin/perf is a wrapper script that delegates to a kernel-version-specific
            # binary. If the matching linux-tools package isn't installed, the wrapper fails.
            if "$p" --version >/dev/null 2>&1; then
                PERF_CMD="$p"
                break
            else
                echo "Skipping $p (not functional, may be missing linux-tools for current kernel)" >&2
            fi
        fi
    done
fi
echo "Using perf at $PERF_CMD" >&2

# Adjust perf_event_paranoid and kptr_restrict for profiling, saving original values to restore later
adjust_and_save_settings() {
    perf_event_paranoid=$(cat /proc/sys/kernel/perf_event_paranoid)
    echo -1 >/proc/sys/kernel/perf_event_paranoid
    kptr_restrict=$(cat /proc/sys/kernel/kptr_restrict)
    echo 0 >/proc/sys/kernel/kptr_restrict
}

# Restore original settings
restore_settings() {
    echo "$perf_event_paranoid" > /proc/sys/kernel/perf_event_paranoid
    echo "$kptr_restrict" > /proc/sys/kernel/kptr_restrict
}

# Function to stop profiling
stop_profiling() {
    # stop perf (may already be stopped if stopped by signal)
    if [ -n "$perf_fp_pid" ]; then
        kill -0 "$perf_fp_pid" 2>/dev/null && kill -INT "$perf_fp_pid"
    fi
    if [ -n "$perf_dwarf_pid" ]; then
        kill -0 "$perf_dwarf_pid" 2>/dev/null && kill -INT "$perf_dwarf_pid"
    fi
    # stop async-profiler
    for pid in "${java_pids[@]}"; do
        # this call is synchronous and will wait until the profile is written to file before returning
        async-profiler/bin/asprof stop "${asprof_arguments[@]}" -o collapsed "$pid" | tee ap_folded_"$pid"
    done
    # wait for perf processes to finish and exit
    if [ -n "$perf_fp_pid" ]; then
        wait "$perf_fp_pid" || true
    fi
    if [ -n "$perf_dwarf_pid" ]; then
        wait "$perf_dwarf_pid" || true
    fi
    restore_settings
}

# Function to collapse perf data (pipe to stackcollapse-perf to avoid large intermediate stack files)
collapse_perf_data() {
    local dwarf_pid="" fp_pid=""
    if [ -f perf_fp_data ]; then
        ( set -o pipefail; "${PERF_CMD}" script -i perf_fp_data | stackcollapse-perf > perf_fp_folded ) &
        fp_pid=$!
    else
        echo "Error: perf_fp_data file not found" >&2
    fi
    if [ "$dual_native_stacks" = "true" ]; then
        if [ -f perf_dwarf_data ]; then
            ( set -o pipefail; "${PERF_CMD}" script -i perf_dwarf_data | stackcollapse-perf > perf_dwarf_folded ) &
            dwarf_pid=$!
        else
            echo "Error: perf_dwarf_data file not found" >&2
        fi
    fi
    if [ -n "$fp_pid" ]; then
        wait "$fp_pid" || echo "Error: failed to process perf_fp_data (perf script or stackcollapse-perf failed)" >&2
    fi
    if [ -n "$dwarf_pid" ]; then
        wait "$dwarf_pid" || echo "Error: failed to process perf_dwarf_data (perf script or stackcollapse-perf failed)" >&2
    fi
}

# Function to print results to stdout
print_results() {
    echo "########## maximum depth ##########"
    echo "$maxdepth"

    echo "########## perf_event ##########"
    echo "$perf_event"

    echo "########## asprof_arguments ##########"
    printf '%s\n' "${asprof_arguments[*]}"

    if [ -f perf_dwarf_folded ]; then
        echo "########## perf_dwarf ##########"
        cat perf_dwarf_folded
    fi
    if [ -f perf_fp_folded ]; then
        echo "########## perf_fp ##########"
        cat perf_fp_folded
    fi

    for idx in "${!java_pids[@]}"; do
        pid="${java_pids[$idx]}"
        cmd="${java_cmds[$idx]}"
        echo "########## async-profiler $pid $cmd ##########"
        if [ -f ap_folded_"$pid" ]; then
            cat ap_folded_"$pid"
        else
            echo "Error: async-profiler output file not found for PID $pid" >&2
        fi
    done
}

_finalize=0 # flag to indicate if finalize has been called

# Function to finalize profiling and output
finalize() {
    if [ $_finalize -eq 1 ]; then
        echo "Finalize has already been called, skipping..." >&2
        return
    fi
    _finalize=1
    echo "Finalizing profiling and outputting results..." >&2
    stop_profiling
    collapse_perf_data
    print_results
    rm -f controller.pid
    #exit 0
}

on_signal() {
    echo "Received signal to stop profiling..." >&2
    finalize
}

# trap signals - set flag instead of calling finalize directly to avoid bash exit race
trap on_signal INT TERM EXIT

# Adjust perf_event_paranoid and kptr_restrict
adjust_and_save_settings

# If pids specified, check if at least one of them is running
if [ -n "$pids" ]; then
    IFS=',' read -r -a pid_array <<< "$pids"
    for p in "${pid_array[@]}"; do
        if ps -p "$p" > /dev/null; then
            if tr '\000' ' ' < /proc/"$p"/cmdline | grep -q java; then
                java_pids+=("$p")
            fi
        else
            echo "Error: Process $p is not running." >&2
            restore_settings
            exit 1
        fi
    done
else
    mapfile -t java_pids < <(pgrep java)
fi

# Frame-pointer perf record (default native profile)
if [ -n "$pids" ]; then
    "${PERF_CMD}" record -e "$perf_event" -F "$frequency" -p "$pids" -g -o perf_fp_data -m 129 &
else
    "${PERF_CMD}" record -e "$perf_event" -F "$frequency" -a -g -o perf_fp_data -m 129 &
fi
perf_fp_pid=$!
if ! kill -0 $perf_fp_pid 2>/dev/null; then
    echo "Failed to start perf record in frame pointer mode" >&2
    stop_profiling
    exit 1
fi

# DWARF perf record (second native profile when dual_native_stacks is true)
perf_dwarf_pid=""
if [ "$dual_native_stacks" = "true" ]; then
    if [ -n "$pids" ]; then
        "${PERF_CMD}" record -e "$perf_event" -F "$frequency" -p "$pids" -g -o perf_dwarf_data -m 257 --call-graph dwarf,8192 &
    else
        "${PERF_CMD}" record -e "$perf_event" -F "$frequency" -a -g -o perf_dwarf_data -m 257 --call-graph dwarf,8192 &
    fi
    perf_dwarf_pid=$!
    if ! kill -0 $perf_dwarf_pid 2>/dev/null; then
        echo "Failed to start perf record in dwarf mode" >&2
        stop_profiling
        exit 1
    fi
fi

if [ ${#java_pids[@]} -eq 0 ]; then
    echo "Warning: Java sampling was requested, but no Java processes were found; skipping Java profiling." >&2
else
    # Start profiling Java with async-profiler for each Java PID
    for pid in "${java_pids[@]}"; do
        java_cmds+=("$(tr '\000' ' ' < /proc/"$pid"/cmdline)")
        # asprof start will return immediately after starting the profiler
        if ! async-profiler/bin/asprof start "${asprof_arguments[@]}" -i "$ap_interval" "$pid"; then
            echo "Failed to start async-profiler for PID $pid" >&2
            stop_profiling
            exit 1
        fi
    done
fi

# wait
if [ "$duration" -gt 0 ]; then
    # sleep for the specified duration (seconds)
    echo "Profiling for specified duration of $duration seconds..." >&2
    sleep "$duration"
else
    # wait indefinitely until child processes are killed or interrupted]
    echo "Profiling indefinitely until interrupted..." >&2
    wait
fi

finalize
exit 0
`,
		Superuser:  true,
		Sequential: true,
		Depends:    []string{"async-profiler", "perf", "stackcollapse-perf"},
	},
	// lock analysis scripts
	ProfileKernelLockScriptName: {
		Name: ProfileKernelLockScriptName,
		ScriptTemplate: `frequency={{.Frequency}}
duration={{.Duration}}
package={{.Package}}
# system-wide lock profile collection
# adjust perf_event_paranoid and kptr_restrict
PERF_EVENT_PARANOID=$( cat /proc/sys/kernel/perf_event_paranoid )
echo -1 >/proc/sys/kernel/perf_event_paranoid
KPTR_RESTRICT=$( cat /proc/sys/kernel/kptr_restrict )
echo 0 >/proc/sys/kernel/kptr_restrict

PERF_HOTSPOT_DATA=$(mktemp -d)/perf_hotspot.data
PERF_CONTENTION_DATA=$(mktemp -d)/perf_lock_contention.txt

# collect hotspot
perf record -m 256M --kcore -F $frequency -a -g --call-graph dwarf,512 -W -d --phys-data --sample-cpu -e cycles:pp,instructions:pp,cpu/mem-loads,ldlat=30/P,cpu/mem-stores/P -o ${PERF_HOTSPOT_DATA} -- sleep $duration &
PERF_HOTSPOT_PID=$!

# check the availability perf lock -b option 
perf lock contention -a -bv --max-stack 20 2>/dev/null -- sleep 0
PERF_LOCK_CONTENTION_BPF=$?

# collect lock
if [ ${PERF_LOCK_CONTENTION_BPF} -eq 0 ]; then
    perf lock contention -a -bv --max-stack 20 2>${PERF_CONTENTION_DATA} -- sleep $duration &
    PERF_LOCK_PID=$!
fi

wait ${PERF_HOTSPOT_PID}

if [ ${PERF_LOCK_CONTENTION_BPF} -eq 0 ]; then
    wait ${PERF_LOCK_PID}
fi

# restore perf_event_paranoid and kptr_restrict
echo "$PERF_EVENT_PARANOID" > /proc/sys/kernel/perf_event_paranoid
echo "$KPTR_RESTRICT" > /proc/sys/kernel/kptr_restrict

# collapse perf data
if [ -d "${PERF_HOTSPOT_DATA}" ]; then
    echo "########## perf_hotspot_no_children ##########"
    perf report -i ${PERF_HOTSPOT_DATA} --no-children --call-graph none --stdio
    echo "########## perf_hotspot_callgraph ##########"
    perf report -i ${PERF_HOTSPOT_DATA} --stdio
    echo "########## perf_c2c_no_children ##########"
    perf c2c report  -i ${PERF_HOTSPOT_DATA} --call-graph none --stdio
    echo "########## perf_c2c_callgraph ##########"
    perf c2c report  -i ${PERF_HOTSPOT_DATA} --stdio

    if [ "${package,,}" = "true" ]; then
        echo "########## perf_package_path ##########"
        PERF_HOTSPOT_DATA_DIR=$(dirname "${PERF_HOTSPOT_DATA}")
        ( cd ${PERF_HOTSPOT_DATA_DIR}; perf archive --all ${PERF_HOTSPOT_DATA} > /dev/null 2>&1; chown ${SUDO_UID}.${SUDO_UID} -R ${PERF_HOTSPOT_DATA_DIR} )
        ls ${PERF_HOTSPOT_DATA_DIR}/perf.all*.tar.bz2
    fi
fi
if [ -f "${PERF_CONTENTION_DATA}" ]; then
    echo "########## perf_lock_contention ##########"
    cat ${PERF_CONTENTION_DATA}
fi
`,
		Superuser: true,
		Depends:   []string{"perf", "perf-archive"},
	},
	// instruction analysis scripts
	HotCodeAnnotateScriptName: {
		Name: HotCodeAnnotateScriptName,
		ScriptTemplate: `# Hot-code collection for instruction analysis.
# Pass 1: perf record + perf report  -> the hot symbols
# Pass 2: perf annotate per symbol   -> sample-weighted disassembly
# Pass 3: objdump per stripped DSO   -> sampled instructions only
# Only text is emitted; all classification happens host-side.
duration={{.Duration}}
frequency={{.Frequency}}
pids={{.PIDs}}
top={{.TopSymbols}}
jobs={{.Jobs}}
include_kernel={{.IncludeKernel}}
jit={{.JIT}}
symfs={{.Symfs}}

# Prefer system installed perf over bundled perf to avoid kernel incompatibilities.
# See the flamegraph script for the full rationale.
PERF_CMD="perf"
if type -P -a perf >/dev/null 2>&1; then
    for p in $(type -P -a perf); do
        if [[ "$p" != "$PWD/"* ]] && [[ "$p" != "./"* ]] && [[ "$p" != "perf" ]]; then
            if "$p" --version >/dev/null 2>&1; then
                PERF_CMD="$p"
                break
            fi
        fi
    done
fi

# perf annotate disassembles with objdump, and without it prints nothing on stdout, so
# every symbol would look unannotatable. Stock Ubuntu cloud images do not ship binutils.
if ! command -v objdump >/dev/null 2>&1; then
    echo "########## objdump_missing ##########"
    echo "objdump not found"
fi

PERF_EVENT_PARANOID=$( cat /proc/sys/kernel/perf_event_paranoid )
echo -1 >/proc/sys/kernel/perf_event_paranoid
KPTR_RESTRICT=$( cat /proc/sys/kernel/kptr_restrict )
echo 0 >/proc/sys/kernel/kptr_restrict

restore_settings() {
    echo "$PERF_EVENT_PARANOID" > /proc/sys/kernel/perf_event_paranoid
    echo "$KPTR_RESTRICT" > /proc/sys/kernel/kptr_restrict
}
trap restore_settings EXIT

WORKDIR=$(mktemp -d)
PERF_DATA="$WORKDIR/perf.data"

# Pick the most precise cycles event the hardware will accept. Precise IP matters here:
# attributing samples to the wrong instruction would misattribute spill traffic.
# Userspace-only unless kernel symbols were requested.
BASE="cycles"
if [ "$include_kernel" = "true" ]; then
    SUFFIXES=":pp :p ''"
else
    SUFFIXES=":upp :up :u"
fi
# perf inject --jit correlates jitdump timestamps against sample timestamps, which
# requires the monotonic clock. Without -k 1 the injection silently resolves nothing.
JIT_CLOCK=""
if [ "$jit" = "true" ]; then
    JIT_CLOCK="-k 1"
fi

# A container's binaries are not at the recorded paths when viewed from the host, so
# perf is pointed at a filesystem root to resolve them under.
SYMFS_ARG=""
if [ -n "$symfs" ]; then
    SYMFS_ARG="--symfs $symfs"
    echo "########## symfs ##########"
    echo "$symfs"
fi

# Frequency mode retunes the period on every sample, which some kernels get badly wrong
# for precise events. A fixed period sized from the CPU's peak clock avoids that.
khz=$(cat /sys/devices/system/cpu/cpu0/cpufreq/cpuinfo_max_freq 2>/dev/null || true)
if ! [[ "$khz" =~ ^[0-9]+$ ]]; then
    khz=$(awk -F: '/^cpu MHz/ { printf "%d", $2 * 1000; exit }' /proc/cpuinfo 2>/dev/null || true)
fi
if ! [[ "$khz" =~ ^[0-9]+$ ]] || [ "$khz" -eq 0 ]; then
    khz=2000000
fi
SAMPLE_PERIOD=$(( khz * 1000 / frequency ))
[ "$SAMPLE_PERIOD" -gt 0 ] || SAMPLE_PERIOD=1
echo "########## sample_period ##########"
echo "$SAMPLE_PERIOD"

PERF_EVENT=""
for sfx in $SUFFIXES; do
    sfx="${sfx//\'/}"
    candidate="${BASE}${sfx}"
    if "$PERF_CMD" record -e "$candidate" -c "$SAMPLE_PERIOD" -o "$WORKDIR/probe.data" -- sleep 0.1 >/dev/null 2>&1; then
        PERF_EVENT="$candidate"
        break
    fi
done
if [ -z "$PERF_EVENT" ]; then
    rm -f "$WORKDIR/probe.data"
    echo "Error: no usable cycles event; cannot sample on this host" >&2
    exit 1
fi
echo "########## perf_event ##########"
echo "$PERF_EVENT"
# perf can accept a :pp modifier yet record with less precision, so read back what it
# got. evlist omits precise_ip when it is 0, which leaves the section empty.
echo "########## precise_ip ##########"
"$PERF_CMD" evlist -v -i "$WORKDIR/probe.data" 2>/dev/null | grep -oE 'precise_ip: [0-9]+' | head -1 | grep -oE '[0-9]+$' || true
rm -f "$WORKDIR/probe.data"

# Pass 1 - record
if [ -n "$pids" ]; then
    "$PERF_CMD" record -e "$PERF_EVENT" -c "$SAMPLE_PERIOD" $JIT_CLOCK -p "$pids" -o "$PERF_DATA" -- sleep "$duration" >/dev/null 2>&1 || true
else
    "$PERF_CMD" record -e "$PERF_EVENT" -c "$SAMPLE_PERIOD" $JIT_CLOCK -a -o "$PERF_DATA" -- sleep "$duration" >/dev/null 2>&1 || true
fi
if [ ! -s "$PERF_DATA" ]; then
    echo "Error: perf record produced no data" >&2
    exit 1
fi

# Fold JIT code into the recording as one annotatable ELF image per method. This needs a
# jitdump from the runtime (for the JVM, -agentpath:libperf-jvmti.so at launch).
if [ "$jit" = "true" ]; then
    INJECTED="$WORKDIR/perf.jit.data"
    echo "########## jit_inject ##########"
    if "$PERF_CMD" inject --jit -i "$PERF_DATA" -o "$INJECTED" >/dev/null 2>&1 && [ -s "$INJECTED" ]; then
        mv "$INJECTED" "$PERF_DATA"
        echo "ok"
    else
        rm -f "$INJECTED"
        echo "failed"
    fi
fi

# Pass 1 - hot symbols
REPORT_OUT="$WORKDIR/report.txt"
# -t '|' delimits fields explicitly: comm, dso and symbol can all contain spaces (JVM
# thread names, "[JIT] tid <n>", C++ signatures), so whitespace splitting mis-assigns them.
PERIOD_OUT="$WORKDIR/report_period.txt"
DROPPED_OUT="$WORKDIR/dropped.txt"
: > "$DROPPED_OUT"
"$PERF_CMD" report -i "$PERF_DATA" --stdio --no-children --sort comm,dso,sym -F period,sample,comm,dso,sym -t '|' $SYMFS_ARG > "$PERIOD_OUT" 2>/dev/null
# A corrupt PEBS record (instruction address 0, or kernel-mode under a user-only event) can
# carry a period large enough to swamp every real sample, so such rows are dropped and the
# rest are re-percented from their raw periods.
user_only=0
case "${PERF_EVENT#*:}" in
    "$PERF_EVENT" | *k*) ;;
    *u*) user_only=1 ;;
esac
LC_ALL=C awk -F'|' -v user_only="$user_only" -v dropped="$DROPPED_OUT" '
    function trim(s) { gsub(/^[[:space:]]+|[[:space:]]+$/, "", s); return s }
    function bogus(sym,  addr) {
        if (user_only && sym ~ /^[[:space:]]*\[k\]/) return 1
        addr = sym
        sub(/^[[:space:]]*\[[a-zA-Z.?]\][[:space:]]*/, "", addr)
        return trim(addr) ~ /^(0x)?0+$/
    }
    FNR == 1 { pass++ }
    /^#/ {
        if (!cp) for (i = 1; i <= NF; i++) {
            h = trim($i); sub(/^#[[:space:]]*/, "", h)
            col[h] = i
            if (h == "Period") cp = i
        }
        if (pass == 2 && $0 !~ /Period/) print
        next
    }
    !cp || !("Symbol" in col) || NF < 5 || trim($cp) !~ /^[0-9]+$/ { next }
    pass == 1 {
        p = trim($cp) + 0
        if (bogus($col["Symbol"])) { drop_p += p; drop_n += ("Samples" in col) ? trim($col["Samples"]) : 1 } else keep_p += p
        next
    }
    pass == 2 && keep_p > 0 && !bogus($col["Symbol"]) {
        if (!hdr++) print "# Overhead|Command|Shared Object|Symbol"
        printf " %.6f%%|%s|%s|%s\n", 100 * trim($cp) / keep_p, $col["Command"], $col["Shared Object"], $col["Symbol"]
    }
    END { if (drop_n > 0) printf "%d\t%.4f\n", drop_n, 100 * drop_p / (drop_p + keep_p) > dropped }
' "$PERIOD_OUT" "$PERIOD_OUT" > "$REPORT_OUT"
# Without a usable period column, fall back to perf's own percentages.
if ! grep -q '%|' "$REPORT_OUT"; then
    "$PERF_CMD" report -i "$PERF_DATA" --stdio --no-children --sort comm,dso,sym -t '|' $SYMFS_ARG > "$REPORT_OUT" 2>/dev/null
    : > "$DROPPED_OUT"
fi
if [ -s "$DROPPED_OUT" ]; then
    echo "########## dropped_samples ##########"
    cat "$DROPPED_OUT"
fi
echo "########## perf_report ##########"
cat "$REPORT_OUT"

# Select the top N symbols by HOT% summed across comms, as perf lists a symbol once per
# comm. Unresolved (stripped) symbols cannot be annotated but are reported with their
# weight, not dropped, so the user sees which binaries need symbols.
SYMLIST="$WORKDIR/symlist.tsv"
UNRESOLVED="$WORKDIR/unresolved.tsv"
: > "$SYMLIST"
: > "$UNRESOLVED"
LC_ALL=C awk -F'|' -v top="$top" -v unresolved="$UNRESOLVED" '
    # Fields from perf report -t "|" are: " <pct>% ", comm, dso, "[x] <symbol>".
    NF >= 4 && $1 ~ /[0-9]+\.[0-9]+%/ {
        pct = $1
        gsub(/[^0-9.]/, "", pct)

        dso = $3
        gsub(/^[[:space:]]+|[[:space:]]+$/, "", dso)

        # The symbol field keeps the perf level marker, e.g. "[.] main". Drop it.
        sym = $4
        sub(/^[[:space:]]*\[[a-zA-Z.?]\][[:space:]]*/, "", sym)
        gsub(/^[[:space:]]+|[[:space:]]+$/, "", sym)
        if (sym == "" || dso == "") next

        # Pseudo-DSOs with no on-disk image, mappings whose file is gone, and symbols
        # perf could not resolve. Kernel mappings are excluded: perf can annotate those
        # when kallsyms or a vmlinux is available.
        unannotatable = (dso == "[vdso]" || dso == "[vsyscall]" || dso == "[unknown]" || \
                         dso ~ /^\[JIT\]/ || dso ~ /\(deleted\)$/ || sym ~ /^0x[0-9a-fA-F]+$/)
        # Unannotatable rows (a JVM emits thousands) do not consume the --top budget, but
        # their weight is still recorded for coverage.
        if (unannotatable) {
            if (unres_n < top * 4) {
                print pct "\t" dso "\t" sym > unresolved
                unres_n++
            }
            next
        }
        k = dso "\t" sym
        if (!(k in hot)) order[++n] = k
        hot[k] += pct
    }
    END { for (i = 1; i <= n; i++) printf "%.4f\t%s\n", hot[order[i]], order[i] }
' "$REPORT_OUT" | LC_ALL=C sort -s -t "$(printf '\t')" -k1,1nr | head -n "$top" | cut -f2- > "$SYMLIST"

if [ -s "$UNRESOLVED" ]; then
    echo "########## unresolved ##########"
    cat "$UNRESOLVED"
fi

# Pass 2 - annotate each hot symbol. Workers write to their own file so that output
# cannot interleave, then results are emitted in rank order.
annotate_one() {
    local idx="$1" dso="$2" sym="$3"
    {
        echo "sym=$sym"
        echo "dso=$dso"
        DEBUGINFOD_URLS="" timeout 60 "$PERF_CMD" annotate -i "$PERF_DATA" --stdio --no-source \
            --symbol="$sym" --dso="$dso" $SYMFS_ARG 2>/dev/null || true
    } > "$WORKDIR/ann_$idx.txt"
}

i=0
while IFS=$'\t' read -r dso sym; do
    annotate_one "$i" "$dso" "$sym" &
    i=$((i+1))
    if [ "$jobs" -gt 0 ] && [ $((i % jobs)) -eq 0 ]; then
        wait
    fi
done < "$SYMLIST"
wait

total=$i
j=0
while [ "$j" -lt "$total" ]; do
    if [ -s "$WORKDIR/ann_$j.txt" ]; then
        echo "########## annotate_$j ##########"
        cat "$WORKDIR/ann_$j.txt"
    fi
    j=$((j+1))
done

# Pass 3 - stripped binaries. perf reports their samples as raw addresses, so each sampled
# instruction is looked up in a full disassembly instead.
STRIPPED_ADDRS="$WORKDIR/stripped_addrs.tsv"
LC_ALL=C awk -F'|' '
    NF >= 4 && $1 ~ /[0-9]+\.[0-9]+%/ {
        dso = $3
        gsub(/^[[:space:]]+|[[:space:]]+$/, "", dso)
        sym = $4
        sub(/^[[:space:]]*\[[a-zA-Z.?]\][[:space:]]*/, "", sym)
        gsub(/^[[:space:]]+|[[:space:]]+$/, "", sym)
        if (dso == "" || dso ~ /^\[/) next
        if (sym !~ /^0x[0-9a-fA-F]+$/) next
        addr = tolower(substr(sym, 3))
        sub(/^0+/, "", addr)
        if (addr == "") addr = "0"
        print dso "\t" addr
    }
' "$REPORT_OUT" | LC_ALL=C sort -u > "$STRIPPED_ADDRS"

if [ -s "$STRIPPED_ADDRS" ] && command -v objdump >/dev/null 2>&1; then
    # perf names a DSO by its basename; -v gives the full path. A basename shared by two
    # paths is ambiguous, so it is skipped and stays in the unannotatable list.
    STRIPPED_DSOS="$WORKDIR/stripped_dsos.tsv"
    "$PERF_CMD" report -v -i "$PERF_DATA" --stdio --no-children --sort dso -t '|' $SYMFS_ARG 2>/dev/null \
        | LC_ALL=C awk -F'|' -v addrs="$STRIPPED_ADDRS" '
            BEGIN { while ((getline l < addrs) > 0) { split(l, f, "\t"); want[f[1]] = 1 } }
            NF >= 2 && $1 ~ /[0-9]+\.[0-9]+%/ {
                p = $2
                gsub(/^[[:space:]]+|[[:space:]]+$/, "", p)
                if (p !~ /^\//) next
                b = p
                sub(/.*\//, "", b)
                if (!(b in want) || seen[b, p]++) next
                n[b]++
                path[b] = p
            }
            END { for (b in path) if (n[b] == 1) print b "\t" path[b] }
        ' > "$STRIPPED_DSOS"

    # A library unlinked after loading, as JNI loaders do, is still mapped by its process;
    # map_files hands back the original file while that process lives.
    : "${PROC_ROOT:=/proc}"
    copy_deleted() {
        local path="$1" out="$2" maps range
        for maps in "$PROC_ROOT"/[0-9]*/maps; do
            range=$(LC_ALL=C awk -v p="$path" '{ n = index($0, "/"); if (n && substr($0, n) == p) { print $1; exit } }' "$maps" 2>/dev/null)
            if [ -n "$range" ] && cp "${maps%/maps}/map_files/$range" "$out" 2>/dev/null; then
                return 0
            fi
        done
        return 1
    }

    # The frame-pointer walk is ported from the reference: a mov %rsp,%rbp opens a region,
    # and leave, ret or pop %rbp closes it. Only sampled addresses are emitted.
    disasm_one() {
        local idx="$1" dso="$2" path="$3"
        local file="${symfs}${path}"
        local segs="$WORKDIR/segs_$idx.txt"
        case "$path" in
            *" (deleted)")
                file="$WORKDIR/deleted_$idx.so"
                copy_deleted "$path" "$file" || return 0
                ;;
        esac
        [ -f "$file" ] || return 0
        # perf's raw addresses are file offsets; objdump's are link-time vaddrs. They differ
        # in a non-PIE executable, so objdump addresses are translated via LOAD segments.
        timeout 30 readelf -lW "$file" 2>/dev/null | awk '$1 == "LOAD" { print $2, $3, $5 }' > "$segs"
        {
            echo "dso=$dso"
            timeout 120 objdump -d --no-show-raw-insn "$file" 2>/dev/null | LC_ALL=C awk -v want="$dso" -v addrs="$STRIPPED_ADDRS" -v segs="$segs" '
                function hex2num(s,  n, i) {
                    s = tolower(s)
                    sub(/^0x/, "", s)
                    n = 0
                    for (i = 1; i <= length(s); i++) n = n * 16 + index("0123456789abcdef", substr(s, i, 1)) - 1
                    return n
                }
                function num2hex(n,  s) {
                    if (n == 0) return "0"
                    s = ""
                    while (n > 0) { s = substr("0123456789abcdef", n % 16 + 1, 1) s; n = int(n / 16) }
                    return s
                }
                BEGIN {
                    while ((getline l < addrs) > 0) {
                        split(l, f, "\t")
                        if (f[1] == want) hot[f[2]] = 1
                    }
                    while ((getline l < segs) > 0) {
                        split(l, f, " ")
                        nseg++
                        soff[nseg] = hex2num(f[1]); svaddr[nseg] = hex2num(f[2]); ssize[nseg] = hex2num(f[3])
                    }
                    fp = 0
                }
                /^[[:space:]]+[0-9a-f]+:/ {
                    line = $0
                    sub(/^[[:space:]]+/, "", line)
                    c = index(line, ":")
                    addr = substr(line, 1, c - 1)
                    insn = substr(line, c + 1)
                    gsub(/^[[:space:]]+|[[:space:]]+$/, "", insn)
                    if (insn == "") next
                    key = addr
                    sub(/^0+/, "", key)
                    if (key == "") key = "0"
                    a = hex2num(addr)
                    for (s = 1; s <= nseg; s++) {
                        if (a >= svaddr[s] && a < svaddr[s] + ssize[s]) { key = num2hex(a - svaddr[s] + soff[s]); break }
                    }
                    if (insn ~ /mov[bwlq]?[[:space:]]+%rsp,[[:space:]]*%rbp/) fp = 1
                    if (key in hot) print key "\t" fp "\t" insn
                    if (insn ~ /^(leave|ret)/ || insn ~ /pop[bwlq]?[[:space:]]+%rbp/) fp = 0
                }
            '
        } > "$WORKDIR/strip_$idx.txt"
    }

    i=0
    while IFS=$'\t' read -r dso path; do
        disasm_one "$i" "$dso" "$path" &
        i=$((i+1))
        if [ "$jobs" -gt 0 ] && [ $((i % jobs)) -eq 0 ]; then
            wait
        fi
    done < "$STRIPPED_DSOS"
    wait

    total=$i
    j=0
    while [ "$j" -lt "$total" ]; do
        if [ -s "$WORKDIR/strip_$j.txt" ]; then
            echo "########## stripped_$j ##########"
            cat "$WORKDIR/strip_$j.txt"
        fi
        j=$((j+1))
    done
fi

rm -rf "$WORKDIR"
`,
		Architectures: []string{"x86_64"},
		Superuser:     true,
		Sequential:    true,
		Depends:       []string{"perf"},
	},
}
