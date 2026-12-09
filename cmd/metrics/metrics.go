// Copyright (C) 2021-2025 Intel Corporation
// SPDX-License-Identifier: BSD-3-Clause

// Package metrics is a subcommand of the root command. It provides functionality to collect performance metrics from target(s).
package metrics

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"perfspect/internal/app"
	"perfspect/internal/workflow"

	"perfspect/internal/cpus"
	"perfspect/internal/progress"
	"perfspect/internal/script"
	"perfspect/internal/target"
	"perfspect/internal/util"

	"slices"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

const cmdName = "metrics"

var examples = []string{
	fmt.Sprintf("  Metrics from local host:                  $ %s %s --duration 30", app.Name, cmdName),
	fmt.Sprintf("  Metrics from local host in CSV format:    $ %s %s --format csv", app.Name, cmdName),
	fmt.Sprintf("  Metrics from remote host:                 $ %s %s --target 192.168.1.1 --user fred --key fred_key", app.Name, cmdName),
	fmt.Sprintf("  Metrics for \"hot\" processes:              $ %s %s --scope process", app.Name, cmdName),
	fmt.Sprintf("  Metrics for specified processes:          $ %s %s --scope process --pids 1234,6789", app.Name, cmdName),
	fmt.Sprintf("  Metrics for \"hot\" containers:             $ %s %s --scope container", app.Name, cmdName),
	fmt.Sprintf("  Metrics for filtered containers:          $ %s %s --scope container --filter \"(nginx|webapp|postgres)\"", app.Name, cmdName),
	fmt.Sprintf("  Metrics for containers via crictl:        $ %s %s --scope container --container-runtime crictl --filter \"(nginx|webapp)\"", app.Name, cmdName),
	fmt.Sprintf("  Start workload and collect metrics:       $ %s %s -- /path/to/workload arg1 arg2", app.Name, cmdName),
	fmt.Sprintf("  Metrics adjusted for transaction rate:    $ %s %s --txnrate 100", app.Name, cmdName),
	fmt.Sprintf("  \"Live\" metrics:                           $ %s %s --live", app.Name, cmdName),
}

var Cmd = &cobra.Command{
	Use:           cmdName,
	Short:         "Collect performance metrics from target(s)",
	Long:          "",
	Example:       strings.Join(examples, "\n"),
	RunE:          runCmd,
	PreRunE:       validateFlags,
	GroupID:       "primary",
	Args:          cobra.ArbitraryArgs,
	SilenceErrors: true,
}

//go:embed resources
var resources embed.FS

// Signal manager for coordinated shutdown
type signalManager struct {
	ctx        context.Context
	cancel     context.CancelFunc
	sigChannel chan os.Signal
}

func newSignalManager() *signalManager {
	ctx, cancel := context.WithCancel(context.Background())
	sigChannel := make(chan os.Signal, 1)

	sm := &signalManager{
		ctx:        ctx,
		cancel:     cancel,
		sigChannel: sigChannel,
	}

	// Setup signal handling
	signal.Notify(sigChannel, syscall.SIGINT, syscall.SIGTERM)

	// Start signal handler goroutine
	go sm.handleSignals()

	return sm
}

func (sm *signalManager) signalKillChildren() {
	if err := util.SignalChildren(syscall.SIGKILL); err != nil {
		slog.Error("failed to send kill signal to children", slog.String("error", err.Error()))
	}
}

func (sm *signalManager) handleSignals() {
	defer signal.Stop(sm.sigChannel)

	for {
		select {
		case sig := <-sm.sigChannel:
			slog.Debug("received signal", slog.String("signal", sig.String()))
			// Cancel context for graceful shutdown
			sm.cancel()
			// Kill child processes
			sm.signalKillChildren()
			return
		case <-sm.ctx.Done():
			// Context cancelled internally, kill child processes
			sm.signalKillChildren()
			return
		}
	}
}

func (sm *signalManager) shouldStop() bool {
	select {
	case <-sm.ctx.Done():
		return true
	default:
		return false
	}
}

func (sm *signalManager) triggerShutdown() {
	sm.cancel()
}

var (
	// collection options
	flagDuration         int
	flagScope            string
	flagPidList          []string
	flagCidList          []string
	flagContainerRuntime string
	flagFilter           string
	flagCount            int
	flagRefresh          int
	flagCpuRange         string
	// output format options
	flagGranularity     string
	flagOutputFormat    []string
	flagLive            bool
	flagTransactionRate float64
	// advanced options
	flagShowMetricNames      bool
	flagMetricsList          []string
	flagEventFilePath        string
	flagMetricFilePath       string
	flagPerfPrintInterval    int
	flagPerfMuxInterval      int
	flagNoRoot               bool
	flagWriteEventsToFile    bool
	flagInput                string
	flagNoSystemSummary      bool
	flagPrometheusServer     bool
	flagPrometheusServerAddr string

	// positional arguments
	argsWorkload []string
)

const (
	flagDurationName         = "duration"
	flagScopeName            = "scope"
	flagPidListName          = "pids"
	flagCidListName          = "cids"
	flagContainerRuntimeName = "container-runtime"
	flagFilterName           = "filter"
	flagCountName            = "count"
	flagRefreshName          = "refresh"
	flagCpuRangeName         = "cpus"

	flagGranularityName     = "granularity"
	flagOutputFormatName    = "format"
	flagLiveName            = "live"
	flagTransactionRateName = "txnrate"

	flagShowMetricNamesName      = "list"
	flagMetricsListName          = "metrics"
	flagEventFilePathName        = "eventfile"
	flagMetricFilePathName       = "metricfile"
	flagPerfPrintIntervalName    = "interval"
	flagPerfMuxIntervalName      = "muxinterval"
	flagNoRootName               = "noroot"
	flagWriteEventsToFileName    = "raw"
	flagInputName                = "input"
	flagNoSystemSummaryName      = "no-summary"
	flagPrometheusServerName     = "prometheus-server"
	flagPrometheusServerAddrName = "prometheus-server-addr"
)

const (
	granularitySystem = "system"
	granularitySocket = "socket"
	granularityCPU    = "cpu"
)

var granularityOptions = []string{granularitySystem, granularitySocket, granularityCPU}

const (
	scopeSystem    = "system"
	scopeProcess   = "process"
	scopeCgroup    = "cgroup"
	scopeContainer = "container"
)

var scopeOptions = []string{scopeSystem, scopeProcess, scopeCgroup, scopeContainer}

func isCgroupBasedScope(scope string) bool {
	return scope == scopeCgroup || scope == scopeContainer
}

const (
	formatTxt  = "txt"
	formatCSV  = "csv"
	formatJSON = "json"
	formatWide = "wide"
)

var formatOptions = []string{formatTxt, formatCSV, formatJSON, formatWide}

func init() {
	registerMetricsFlags(Cmd)
	Cmd.SetUsageFunc(usageFunc)
}

func registerMetricsFlags(cmd *cobra.Command) {
	cmd.Flags().IntVar(&flagDuration, flagDurationName, 0, "")
	cmd.Flags().StringVar(&flagScope, flagScopeName, scopeSystem, "")
	cmd.Flags().StringSliceVar(&flagPidList, flagPidListName, []string{}, "")
	cmd.Flags().StringSliceVar(&flagCidList, flagCidListName, []string{}, "")
	cmd.Flags().StringVar(&flagContainerRuntime, flagContainerRuntimeName, containerRuntimeAuto, "")
	cmd.Flags().StringVar(&flagFilter, flagFilterName, "", "")
	cmd.Flags().IntVar(&flagCount, flagCountName, 5, "")
	cmd.Flags().IntVar(&flagRefresh, flagRefreshName, 30, "")
	cmd.Flags().StringVar(&flagCpuRange, flagCpuRangeName, "", "")

	cmd.Flags().StringVar(&flagGranularity, flagGranularityName, granularitySystem, "")
	cmd.Flags().StringSliceVar(&flagOutputFormat, flagOutputFormatName, []string{formatCSV}, "")
	cmd.Flags().BoolVar(&flagLive, flagLiveName, false, "")
	cmd.Flags().Float64Var(&flagTransactionRate, flagTransactionRateName, 0, "")

	cmd.Flags().BoolVar(&flagShowMetricNames, flagShowMetricNamesName, false, "")
	cmd.Flags().StringSliceVar(&flagMetricsList, flagMetricsListName, []string{}, "")
	cmd.Flags().StringVar(&flagEventFilePath, flagEventFilePathName, "", "")
	cmd.Flags().StringVar(&flagMetricFilePath, flagMetricFilePathName, "", "")
	cmd.Flags().IntVar(&flagPerfPrintInterval, flagPerfPrintIntervalName, 5, "")
	cmd.Flags().IntVar(&flagPerfMuxInterval, flagPerfMuxIntervalName, 125, "")
	cmd.Flags().BoolVar(&flagNoRoot, flagNoRootName, false, "")
	cmd.Flags().BoolVar(&flagWriteEventsToFile, flagWriteEventsToFileName, false, "")
	cmd.Flags().StringVar(&flagInput, flagInputName, "", "")
	cmd.Flags().BoolVar(&flagNoSystemSummary, flagNoSystemSummaryName, false, "")
	cmd.Flags().BoolVar(&flagPrometheusServer, flagPrometheusServerName, false, "")
	cmd.Flags().StringVar(&flagPrometheusServerAddr, flagPrometheusServerAddrName, ":9090", "")

	workflow.AddTargetFlags(cmd)
}

func usageFunc(cmd *cobra.Command) error {
	cmd.Printf("Usage: %s [flags] [-- application args]\n\n", cmd.CommandPath())
	cmd.Printf("Examples:\n%s\n\n", cmd.Example)
	cmd.Println("Arguments:")
	cmd.Printf("  application (optional): path to an application to run and collect metrics for\n\n")
	cmd.Println("Flags:")
	for _, group := range getFlagGroups() {
		cmd.Printf("  %s:\n", group.GroupName)
		for _, flag := range group.Flags {
			flagDefault := ""
			if cmd.Flags().Lookup(flag.Name).DefValue != "" {
				flagDefault = fmt.Sprintf(" (default: %s)", cmd.Flags().Lookup(flag.Name).DefValue)
			}
			cmd.Printf("    --%-20s %s%s\n", flag.Name, flag.Help, flagDefault)
		}
	}
	cmd.Printf("\nSubcommands:\n")
	for _, subCmd := range cmd.Commands() {
		cmd.Printf("  %s: %s\n", subCmd.Name(), subCmd.Short)
	}
	cmd.Println("\nGlobal Flags:")
	cmd.Parent().PersistentFlags().VisitAll(func(pf *pflag.Flag) {
		flagDefault := ""
		if cmd.Parent().PersistentFlags().Lookup(pf.Name).DefValue != "" {
			flagDefault = fmt.Sprintf(" (default: %s)", cmd.Flags().Lookup(pf.Name).DefValue)
		}
		cmd.Printf("  --%-20s %s%s\n", pf.Name, pf.Usage, flagDefault)
	})
	return nil
}

func getFlagGroups() []app.FlagGroup {
	var groups []app.FlagGroup
	// collection options
	flags := []app.Flag{
		{
			Name: flagDurationName,
			Help: "number of seconds to run the collection. If 0, the collection will run indefinitely.",
		},
		{
			Name: flagScopeName,
			Help: fmt.Sprintf("scope of collection, options: %s", strings.Join(scopeOptions, ", ")),
		},
		{
			Name: flagPidListName,
			Help: "comma separated list of process ids. If not provided while collecting in process scope, \"hot\" processes will be monitored.",
		},
		{
			Name: flagCidListName,
			Help: "comma separated list of cids. If not provided while collecting at cgroup scope, \"hot\" cgroups will be monitored.",
		},
		{
			Name: flagContainerRuntimeName,
			Help: "container runtime CLI to use in container scope, options: auto, docker, crictl, ctr, nerdctl, or /path/to/<binary>",
		},
		{
			Name: flagFilterName,
			Help: "regular expression used to match process names, cgroup IDs, or container names when in process, cgroup, or container scope and when --pids or --cids are not specified",
		},
		{
			Name: flagCountName,
			Help: "maximum number of \"hot\" or \"filtered\" processes, cgroups, or containers to monitor",
		},
		{
			Name: flagRefreshName,
			Help: "number of seconds to run before refreshing the \"hot\" or \"filtered\" process, cgroup, or container list. If 0, the list will not be refreshed.",
		},
		{
			Name: flagCpuRangeName,
			Help: "range of CPUs to monitor. If not provided, all cores will be monitored.",
		},
	}
	groups = append(groups, app.FlagGroup{
		GroupName: "Collection Options",
		Flags:     flags,
	})
	// output options
	flags = []app.Flag{
		{
			Name: flagGranularityName,
			Help: fmt.Sprintf("level of metric granularity. Only valid when collecting at system scope. Options: %s.", strings.Join(granularityOptions, ", ")),
		},
		{
			Name: flagOutputFormatName,
			Help: fmt.Sprintf("output formats, options: %s", strings.Join(formatOptions, ", ")),
		},
		{
			Name: flagLiveName,
			Help: fmt.Sprintf("print metrics to stdout in one output format specified with the --%s flag. No metrics files will be written.", flagOutputFormatName),
		},
		{
			Name: flagTransactionRateName,
			Help: "number of transactions per second. Will divide relevant metrics by transactions/second.",
		},
		{
			Name: flagPrometheusServerName,
			Help: "enable prometheus metrics server",
		},
		{
			Name: flagPrometheusServerAddrName,
			Help: "address (e.g., host:port) to start Prometheus metrics server on (implies --prometheus-server true)",
		},
	}
	groups = append(groups, app.FlagGroup{
		GroupName: "Output Options",
		Flags:     flags,
	})
	// advanced options
	flags = []app.Flag{
		{
			Name: flagShowMetricNamesName,
			Help: "show metric names available on this platform and exit",
		},
		{
			Name: flagMetricsListName,
			Help: "a comma separated list of quoted metric names to include in output",
		},
		{
			Name: flagEventFilePathName,
			Help: "perf event definition file. Will override default event definitions. Must be used with --metricfile.",
		},
		{
			Name: flagMetricFilePathName,
			Help: "metric definition file. Will override default metric definitions. Must be used with --eventfile.",
		},
		{
			Name: flagPerfPrintIntervalName,
			Help: "event collection interval in seconds",
		},
		{
			Name: flagPerfMuxIntervalName,
			Help: "multiplexing interval in milliseconds",
		},
		{
			Name: flagNoRootName,
			Help: "do not elevate to root",
		},
		{
			Name: flagWriteEventsToFileName,
			Help: "write raw perf events to file",
		},
		{
			Name: flagInputName,
			Help: "path to a file or directory with json file containing raw perf events. Will skip data collection and use raw data for reports.",
		},
		{
			Name: flagNoSystemSummaryName,
			Help: "do not include system summary table in report",
		},
	}
	groups = append(groups, app.FlagGroup{
		GroupName: "Advanced Options",
		Flags:     flags,
	})
	groups = append(groups, workflow.GetTargetFlagGroup())
	return groups
}

func validateFlags(cmd *cobra.Command, args []string) error {
	// some flags will not be valid if a workload is provided
	if len(args) > 0 {
		argsWorkload = args
		if cmd.Flags().Lookup(flagScopeName).Changed {
			return workflow.FlagValidationError(cmd, "scope is not supported with a workload")
		}
		if cmd.Flags().Lookup(flagDurationName).Changed {
			return workflow.FlagValidationError(cmd, "duration is not supported with a workload")
		}
		if cmd.Flags().Lookup(flagPidListName).Changed {
			return workflow.FlagValidationError(cmd, "pids are not supported with a workload")
		}
		if cmd.Flags().Lookup(flagCidListName).Changed {
			return workflow.FlagValidationError(cmd, "cids are not supported with a workload")
		}
		if cmd.Flags().Lookup(flagContainerRuntimeName).Changed {
			return workflow.FlagValidationError(cmd, "container-runtime is not supported with a workload")
		}
		if cmd.Flags().Lookup(flagFilterName).Changed {
			return workflow.FlagValidationError(cmd, "filter is not supported with a workload")
		}
		if cmd.Flags().Lookup(flagRefreshName).Changed {
			return workflow.FlagValidationError(cmd, "refresh is not supported with a workload")
		}
		if cmd.Flags().Lookup(flagCountName).Changed {
			return workflow.FlagValidationError(cmd, "count is not supported with a workload")
		}
		if cmd.Flags().Lookup(flagCpuRangeName).Changed {
			return workflow.FlagValidationError(cmd, "CPU range is not supported with a workload")
		}
	}
	// confirm valid duration
	if cmd.Flags().Lookup(flagDurationName).Changed && flagDuration != 0 && flagDuration < flagPerfPrintInterval {
		return workflow.FlagValidationError(cmd, fmt.Sprintf("duration must be greater than or equal to the event collection interval (%d)", flagPerfPrintInterval))
	}
	// confirm valid scope
	if cmd.Flags().Lookup(flagScopeName).Changed && !slices.Contains(scopeOptions, flagScope) {
		return workflow.FlagValidationError(cmd, fmt.Sprintf("invalid scope: %s, valid options are: %s", flagScope, strings.Join(scopeOptions, ", ")))
	}
	// confirm valid container runtime
	if _, err := parseContainerRuntimeSpec(flagContainerRuntime); err != nil {
		return workflow.FlagValidationError(cmd, err.Error())
	}
	// pids and cids are mutually exclusive
	if len(flagPidList) > 0 && len(flagCidList) > 0 {
		return workflow.FlagValidationError(cmd, "cannot specify both pids and cids")
	}
	// pid list changed
	if len(flagPidList) > 0 {
		// if scope was set and it wasn't set to process, error
		if cmd.Flags().Changed(flagScopeName) && flagScope != scopeProcess {
			return workflow.FlagValidationError(cmd, fmt.Sprintf("cannot specify pids when scope is not %s", scopeProcess))
		}
		// if scope wasn't set, set it to process
		flagScope = scopeProcess
		// verify PIDs are integers
		for _, pid := range flagPidList {
			if _, err := strconv.Atoi(pid); err != nil {
				return workflow.FlagValidationError(cmd, "pids must be integers")
			}
		}
	}
	// cid list changed
	if len(flagCidList) > 0 {
		// if scope was set and it wasn't set to cgroup, error
		if cmd.Flags().Changed(flagScopeName) && flagScope != scopeCgroup {
			return workflow.FlagValidationError(cmd, fmt.Sprintf("cannot specify cids when scope is not %s", scopeCgroup))
		}
		// if scope wasn't set, set it to cgroup
		flagScope = scopeCgroup
	}
	// container runtime changed
	if cmd.Flags().Changed(flagContainerRuntimeName) {
		if len(flagPidList) > 0 || len(flagCidList) > 0 {
			return workflow.FlagValidationError(cmd, "cannot specify container-runtime when pids or cids are specified")
		}
		if cmd.Flags().Changed(flagScopeName) && flagScope != scopeContainer {
			return workflow.FlagValidationError(cmd, fmt.Sprintf("cannot specify %s when scope is not %s", flagContainerRuntimeName, scopeContainer))
		}
		// if scope wasn't set, set it to container
		flagScope = scopeContainer
	}
	// filter changed
	if flagFilter != "" {
		// if scope isn't process, cgroup, or container, error
		if flagScope != scopeProcess && !isCgroupBasedScope(flagScope) {
			return workflow.FlagValidationError(cmd, fmt.Sprintf("cannot specify filter when scope is not %s, %s, or %s", scopeProcess, scopeCgroup, scopeContainer))
		}
		// if pids or cids are specified, error
		if len(flagPidList) > 0 || len(flagCidList) > 0 {
			return workflow.FlagValidationError(cmd, "cannot specify filter when pids or cids are specified")
		}
		if _, err := regexp.Compile(flagFilter); err != nil {
			return workflow.FlagValidationError(cmd, fmt.Sprintf("invalid filter regular expression: %v", err))
		}
	}
	// count changed
	if cmd.Flags().Lookup(flagCountName).Changed {
		// if scope isn't process, cgroup, or container, error
		if flagScope != scopeProcess && !isCgroupBasedScope(flagScope) {
			return workflow.FlagValidationError(cmd, fmt.Sprintf("cannot specify count when scope is not %s, %s, or %s", scopeProcess, scopeCgroup, scopeContainer))
		}
		// if count is less than 1, error
		if flagCount < 1 {
			return workflow.FlagValidationError(cmd, "count must be greater than 0")
		}
		// if pids or cids are specified, error
		if len(flagPidList) > 0 || len(flagCidList) > 0 {
			return workflow.FlagValidationError(cmd, "cannot specify count when pids or cids are specified")
		}
	}
	// refresh changed
	if cmd.Flags().Lookup(flagRefreshName).Changed {
		// if scope isn't process, cgroup, or container, error
		if flagScope != scopeProcess && !isCgroupBasedScope(flagScope) {
			return workflow.FlagValidationError(cmd, fmt.Sprintf("cannot specify refresh when scope is not %s, %s, or %s", scopeProcess, scopeCgroup, scopeContainer))
		}
		// if pidlist or cidlist is set, error
		if len(flagPidList) > 0 || len(flagCidList) > 0 {
			return workflow.FlagValidationError(cmd, "cannot specify refresh when pids or cids are specified")
		}
		// if duration is set, error
		if flagDuration > 0 {
			return workflow.FlagValidationError(cmd, "cannot specify refresh when duration is set")
		}
		// if refresh is less than 0, error
		if flagRefresh < 0 {
			return workflow.FlagValidationError(cmd, "refresh must be greater than or equal to 0")
		}
		// if refresh is less than perf print interval, error
		if flagRefresh != 0 && flagRefresh < flagPerfPrintInterval {
			return workflow.FlagValidationError(cmd, fmt.Sprintf("refresh must be greater than or equal to the event collection interval (%d)", flagPerfPrintInterval))
		}
	}
	// cpu range changed
	if flagCpuRange != "" {
		// error if granularity specifically set to other than CPU
		// only CPU granularity is allowed when specifying a CPU range
		if cmd.Flags().Lookup(flagGranularityName).Changed && flagGranularity != granularityCPU {
			return workflow.FlagValidationError(cmd, fmt.Sprintf("cpu range can only be specified when granularity is %s. Current granularity is %s.", granularityCPU, flagGranularity))
		}

		// set granularity to cpu if cpu range is specified and granularity not explicitly set
		flagGranularity = granularityCPU

		// treat "all" as empty
		if flagCpuRange == "all" {
			flagCpuRange = ""
		} else {
			// some basic validation on CPU range
			cpuList, err := util.SelectiveIntRangeToIntList(flagCpuRange)
			if err != nil {
				return workflow.FlagValidationError(cmd, fmt.Sprintf("invalid cpu range: %s", flagCpuRange))
			}
			numCpus := len(cpuList)
			if numCpus == 0 {
				return workflow.FlagValidationError(cmd, fmt.Sprintf("cpu range must contain at least one CPU, got: %s", flagCpuRange))
			}
			// check if any entries in the cpu range are duplicates
			// error if so, since perf will not accept this input
			seen := make(map[int]bool)
			for _, cpu := range cpuList {
				if seen[cpu] {
					return workflow.FlagValidationError(cmd, fmt.Sprintf("duplicate CPU in cpu range: %s", flagCpuRange))
				}
				seen[cpu] = true
			}
		}
	}
	// output options
	// confirm valid granularity
	if cmd.Flags().Lookup(flagGranularityName).Changed && !slices.Contains(granularityOptions, flagGranularity) {
		return workflow.FlagValidationError(cmd, fmt.Sprintf("invalid granularity: %s, valid options are: %s", flagGranularity, strings.Join(granularityOptions, ", ")))
	}
	// if scope is not system, granularity must be system
	if flagGranularity != granularitySystem && flagScope != scopeSystem {
		return workflow.FlagValidationError(cmd, fmt.Sprintf("granularity option must be %s when collecting at a scope other than %s", granularitySystem, scopeSystem))
	}
	// confirm valid output format
	for _, format := range flagOutputFormat {
		if !slices.Contains(formatOptions, format) {
			return workflow.FlagValidationError(cmd, fmt.Sprintf("invalid output format: %s, valid options are: %s", format, strings.Join(formatOptions, ", ")))
		}
	}
	// if live is set, output format must be only one of the formats
	if flagLive {
		if len(flagOutputFormat) != 1 {
			return workflow.FlagValidationError(cmd, fmt.Sprintf("when --%s is set, only one output format can be specified with --%s", flagLiveName, flagOutputFormatName))
		}
	}
	// prometheus server address
	if cmd.Flags().Changed(flagPrometheusServerAddrName) {
		flagPrometheusServer = true
		_, port, err := net.SplitHostPort(flagPrometheusServerAddr)
		if err != nil {
			slog.Error(err.Error())
			err = fmt.Errorf("invalid prometheus server address format: %s, expected host:port", flagPrometheusServerAddr)
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			return err
		}
		if _, err := strconv.Atoi(port); err != nil {
			slog.Error(err.Error())
			err = fmt.Errorf("invalid port in prometheus server address: %s, port must be an integer", flagPrometheusServerAddr)
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			return err
		}
	}
	// advanced options
	// confirm valid perf print interval
	if cmd.Flags().Lookup(flagPerfPrintIntervalName).Changed {
		if flagPerfPrintInterval < 1 {
			return workflow.FlagValidationError(cmd, "event collection interval must be at least 1 second")
		}
		// if perf print interval is greater than duration, error
		if flagDuration > 0 && flagPerfPrintInterval > flagDuration {
			return workflow.FlagValidationError(cmd, fmt.Sprintf("event collection interval must be less than or equal to the duration (%d)", flagDuration))
		}
		// if refresh is relevant, perf print interval must be less than refresh
		relevant := flagRefresh > 0 && flagScope != scopeSystem && len(flagPidList) == 0 && len(flagCidList) == 0
		if relevant && flagPerfPrintInterval > flagRefresh {
			return workflow.FlagValidationError(cmd, fmt.Sprintf("event collection interval must be less than or equal to the refresh interval (%d)", flagRefresh))
		}
	}
	// confirm valid perf mux interval
	if cmd.Flags().Lookup(flagPerfMuxIntervalName).Changed && flagPerfMuxInterval < 10 {
		return workflow.FlagValidationError(cmd, "mux interval must be at least 10 milliseconds")
	}
	// print events to file
	if flagWriteEventsToFile && flagLive {
		return workflow.FlagValidationError(cmd, fmt.Sprintf("cannot write raw perf events to file when --%s is set", flagLiveName))
	}
	// only one output format if live
	if flagLive && len(flagOutputFormat) > 1 {
		return workflow.FlagValidationError(cmd, fmt.Sprintf("specify one output format with --%s <format> when --%s is set", flagOutputFormatName, flagLiveName))
	}
	// event file path
	if flagEventFilePath != "" {
		if _, err := os.Stat(flagEventFilePath); err != nil {
			if os.IsNotExist(err) {
				return workflow.FlagValidationError(cmd, fmt.Sprintf("event file path does not exist: %s", flagEventFilePath))
			}
			return workflow.FlagValidationError(cmd, fmt.Sprintf("failed to access event file path: %s, error: %v", flagEventFilePath, err))
		}
	}
	// metric file path
	if flagMetricFilePath != "" {
		if _, err := os.Stat(flagMetricFilePath); err != nil {
			if os.IsNotExist(err) {
				return workflow.FlagValidationError(cmd, fmt.Sprintf("metric file path does not exist: %s", flagMetricFilePath))
			}
			return workflow.FlagValidationError(cmd, fmt.Sprintf("failed to access metric file path: %s, error: %v", flagMetricFilePath, err))
		}
	}
	if (flagMetricFilePath != "" && flagEventFilePath == "") || (flagMetricFilePath == "" && flagEventFilePath != "") {
		return workflow.FlagValidationError(cmd, "both --metricfile and --eventfile must be specified together")
	}
	// input file path
	if flagInput != "" {
		if _, err := os.Stat(flagInput); err != nil {
			if os.IsNotExist(err) {
				return workflow.FlagValidationError(cmd, fmt.Sprintf("input file path does not exist: %s", flagInput))
			}
			return workflow.FlagValidationError(cmd, fmt.Sprintf("failed to access input file path: %s, error: %v", flagInput, err))
		}
	}
	// common target flags
	if err := workflow.ValidateTargetFlags(cmd); err != nil {
		return workflow.FlagValidationError(cmd, err.Error())
	}
	return nil
}

type targetContext struct {
	target              target.Target
	err                 error
	metadata            Metadata
	containerRuntimes   []DetectedRuntime
	nmiDisabled         bool
	perfMuxIntervalsSet bool
	perfMuxIntervals    map[string]int
	groupDefinitions    []GroupDefinition
	metricDefinitions   []MetricDefinition
	printedFiles        []string
	perfStartTime       time.Time
}

type targetError struct {
	target target.Target
	err    error
}

func readRawData(directory string) (metadata Metadata, eventFile *os.File, err error) {
	var metadataPath string
	var eventPath string
	fileInfo, err := os.Stat(directory)
	if err != nil {
		err = fmt.Errorf("failed to get file info: %v", err)
		return
	}
	if !fileInfo.IsDir() {
		err = fmt.Errorf("input must be a directory")
		return
	}
	var files []os.DirEntry
	files, err = os.ReadDir(directory)
	if err != nil {
		err = fmt.Errorf("failed to read raw file directory: %v", err)
		return
	}
	for _, file := range files {
		if file.IsDir() {
			continue
		}
		if strings.HasSuffix(file.Name(), "_metadata.json") {
			metadataPath = directory + "/" + file.Name()
		} else if strings.HasSuffix(file.Name(), "_events.jsonl") {
			eventPath = directory + "/" + file.Name()
		}
	}
	if metadataPath == "" {
		err = fmt.Errorf("metadata file not found in %s", directory)
		return
	}
	if eventPath == "" {
		err = fmt.Errorf("events file not found in %s", directory)
		return
	}
	metadata, err = ReadJSONFromFile(metadataPath)
	if err != nil {
		err = fmt.Errorf("failed to read metadata from file: %v", err)
		return
	}
	eventFile, err = os.Open(eventPath) // #nosec G304
	if err != nil {
		err = fmt.Errorf("failed to open events file: %v", err)
		return
	}
	return
}
func readLine(file *os.File) ([]byte, error) {
	var line []byte
	buf := make([]byte, 1)
	for {
		_, err := file.Read(buf)
		if err != nil {
			return line, err
		}
		if buf[0] == '\n' {
			break
		}
		line = append(line, buf[0])
	}
	return line, nil
}
func readNextEventFrame(file *os.File) ([][]byte, error) {
	// read one line at a time
	// line looks like this:
	// {"interval" : 5.005070723, "counter-value" ...
	// if the interval value changes, we're done until the next call so need to back up one line in the file
	re := regexp.MustCompile(`"interval" : ([0-9.]+)`)
	var section [][]byte
	var lastInterval string
	for {
		// Get the current offset
		offset, _ := file.Seek(0, io.SeekCurrent)
		line, err := readLine(file)
		if err != nil {
			if err == io.EOF {
				return section, nil
			}
			return nil, err
		}
		match := re.FindSubmatch(line)
		if len(match) < 2 {
			err = fmt.Errorf("failed to find interval in line: %s", line)
			return nil, err
		}
		// if the interval changes, we're done with this section
		if lastInterval != "" && lastInterval != string(match[1]) {
			// seek back to the beginning of the last line
			_, err := file.Seek(offset, io.SeekStart)
			if err != nil {
				return nil, err
			}
			return section, nil
		}

		// Append the line to the section
		section = append(section, line)

		// Save the interval
		lastInterval = string(match[1])
	}
}

func getLoaderConfig(loader Loader, selectedMetrics []string, metadata Metadata, metricsOverride string, eventsOverride string) LoaderConfig {
	loaderConfig := LoaderConfig{
		SelectedMetrics: selectedMetrics,
		Metadata:        metadata,
	}
	if _, ok := loader.(*LegacyLoader); ok {
		loaderConfig.EventDefinitionOverride = eventsOverride
		loaderConfig.MetricDefinitionOverride = metricsOverride
	}
	return loaderConfig
}

func resolveRawReplayFlags(metadata Metadata, scopeChanged bool, currentScope string, granularityChanged bool, currentGranularity string) (scope string, granularity string) {
	scope = currentScope
	if !scopeChanged {
		switch {
		case metadata.Scope != "":
			scope = metadata.Scope
		case len(metadata.ContainerNames) > 0 || len(metadata.ContainerInfo) > 0:
			scope = scopeContainer
		case len(metadata.CgroupConfigs) > 0:
			scope = scopeCgroup
		}
	}
	granularity = currentGranularity
	if !granularityChanged && metadata.Granularity != "" {
		granularity = metadata.Granularity
	}
	return scope, granularity
}

func processRawData(cmd *cobra.Command, localOutputDir string) error {
	metadata, eventsFile, err := readRawData(flagInput)
	if err != nil {
		return err
	}
	defer eventsFile.Close()
	scopeChanged := cmd != nil && cmd.Flags().Changed(flagScopeName)
	granularityChanged := cmd != nil && cmd.Flags().Changed(flagGranularityName)
	flagScope, flagGranularity = resolveRawReplayFlags(metadata, scopeChanged, flagScope, granularityChanged, flagGranularity)
	// load metric and event group definitions
	loader, err := NewLoader(metadata.Microarchitecture, flagMetricFilePath != "" && flagEventFilePath != "")
	if err != nil {
		err = fmt.Errorf("failed to create metric and event loader: %w", err)
		return err
	}
	metricDefinitions, eventGroupDefinitions, err := loader.Load(getLoaderConfig(loader, flagMetricsList, metadata, flagMetricFilePath, flagEventFilePath))
	if err != nil {
		err = fmt.Errorf("failed to load metric and event definitions: %w", err)
		return err
	}

	var filesWritten []string

	var frameTimestamp float64
	frameCount := 1
	for {
		bytes, err := readNextEventFrame(eventsFile)
		if err != nil {
			return err
		}
		if len(bytes) == 0 {
			break
		}
		var metricFrames []MetricFrame
		metricFrames, frameTimestamp, err = ProcessEvents(bytes, eventGroupDefinitions, metricDefinitions, []Process{}, frameTimestamp, metadata)
		if err != nil {
			return err
		}
		filesWritten = printMetrics(metricFrames, frameCount, metricDefinitions, metadata.Hostname, metadata.CollectionStartTime, localOutputDir)
		frameCount += len(metricFrames)
	}
	summaryFiles, err := summarizeMetrics(localOutputDir, metadata.Hostname, metadata, metricDefinitions)
	if err != nil {
		return err
	}
	filesWritten = append(filesWritten, summaryFiles...)
	printOutputFileNames([][]string{filesWritten})
	return nil
}

func needsOutputDir(cmd *cobra.Command) bool {
	return !flagLive && !flagPrometheusServer && !cmd.Flags().Changed("prometheus-server-addr") && !flagShowMetricNames
}

func runCmd(cmd *cobra.Command, args []string) error {
	// appContext is the application context that holds common data and resources.
	appContext := cmd.Parent().Context().Value(app.Context{}).(app.Context)
	localTempDir := appContext.LocalTempDir
	localOutputDir := appContext.OutputDir
	// Setup signal manager for coordinated shutdown
	signalMgr := newSignalManager()
	// create output directory if needed
	if needsOutputDir(cmd) {
		err := util.CreateDirectoryIfNotExists(localOutputDir, 0755) // #nosec G301
		if err != nil {
			err = fmt.Errorf("failed to create output directory: %w", err)
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			slog.Error(err.Error())
			cmd.SilenceUsage = true
			return err
		}
	}
	// short circuit when --input flag is set
	if flagInput != "" {
		// skip data collection and use raw data for reports
		err := processRawData(cmd, localOutputDir)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			slog.Error(err.Error())
			cmd.SilenceUsage = true
			return err
		}
		return nil
	}
	// round up to next perfPrintInterval second (the collection interval used by perf stat)
	if flagDuration != 0 {
		qf := float64(flagDuration) / float64(flagPerfPrintInterval)
		qi := flagDuration / flagPerfPrintInterval
		if qf > float64(qi) {
			flagDuration = (qi + 1) * flagPerfPrintInterval
		}
	}
	// get the targets
	myTargets, targetErrs, err := workflow.GetTargets(cmd, !flagNoRoot, !flagNoRoot, localTempDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		slog.Error(err.Error())
		cmd.SilenceUsage = true
		return err
	}
	// schedule the cleanup of the temporary directory on each target (if not debugging)
	if cmd.Parent().PersistentFlags().Lookup("debug").Value.String() != "true" {
		for _, myTarget := range myTargets {
			if myTarget.GetTempDirectory() != "" {
				deferTarget := myTarget // create a new variable to capture the current value
				defer func(deferTarget target.Target) {
					err := myTarget.RemoveTempDirectory()
					if err != nil {
						slog.Error("error removing target temporary directory", slog.String("error", err.Error()))
					}
				}(deferTarget)
			}
		}
	}
	// check for live mode with multiple targets
	if flagLive && len(myTargets) > 1 {
		err := fmt.Errorf("live mode is only supported for a single target")
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		slog.Error(err.Error())
		cmd.SilenceUsage = true
		return err
	}
	// only one target currently supported for prometheus server
	if flagPrometheusServer && len(myTargets) > 1 {
		err := fmt.Errorf("prometheus server is only supported for a single target")
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		slog.Error(err.Error())
		cmd.SilenceUsage = true
		return err
	}
	// create progress spinner
	multiSpinner := progress.NewMultiSpinner()
	for _, myTarget := range myTargets {
		err := multiSpinner.AddSpinner(myTarget.GetName())
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			slog.Error(err.Error())
			cmd.SilenceUsage = true
			return err
		}
	}
	multiSpinner.Start()
	defer multiSpinner.Finish()
	// check for errors in target creation
	for i := range targetErrs {
		if targetErrs[i] != nil {
			_ = multiSpinner.Status(myTargets[i].GetName(), fmt.Sprintf("Error: %v", targetErrs[i]))
			// remove target from targets list
			myTargets = slices.Delete(myTargets, i, i+1)
		}
	}
	// check if any targets remain
	if len(myTargets) == 0 {
		multiSpinner.Finish() // force print the spinner before printing the error
		err := fmt.Errorf("no targets remain")
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		slog.Error(err.Error())
		cmd.SilenceUsage = true
		return err
	}
	// check if all targets have the same architecture
	for _, target := range myTargets {
		tArch, err := workflow.GetTargetArchitecture(target)
		if err != nil {
			err = fmt.Errorf("failed to get architecture: %w", err)
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			slog.Error(err.Error())
			cmd.SilenceUsage = true
			return err
		}
		tArch0, err := workflow.GetTargetArchitecture(myTargets[0])
		if err != nil {
			err = fmt.Errorf("failed to get architecture: %w", err)
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			slog.Error(err.Error())
			cmd.SilenceUsage = true
			return err
		}
		if tArch != tArch0 {
			err := fmt.Errorf("all targets must have the same architecture")
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			slog.Error(err.Error())
			cmd.SilenceUsage = true
			return err
		}
	}
	// prepare the targets
	channelTargetError := make(chan targetError)
	var targetContexts []targetContext
	for _, myTarget := range myTargets {
		targetContexts = append(targetContexts, targetContext{target: myTarget})
	}
	for i := range targetContexts {
		go prepareTarget(&targetContexts[i], localTempDir, channelTargetError, multiSpinner.Status, !cmd.Flags().Lookup(flagPerfMuxIntervalName).Changed)
	}
	// wait for all targets to be prepared
	numPreparedTargets := 0
	for range targetContexts {
		targetError := <-channelTargetError
		if targetError.err != nil {
			slog.Error("failed to prepare target", slog.String("target", targetError.target.GetName()), slog.String("error", targetError.err.Error()))
		} else {
			numPreparedTargets++
		}
	}
	// schedule NMI watchdog reset
	defer func() {
		for _, targetContext := range targetContexts {
			if targetContext.nmiDisabled {
				err := EnableNMIWatchdog(targetContext.target, localTempDir)
				if err != nil {
					slog.Error("failed to re-enable NMI watchdog", slog.String("target", targetContext.target.GetName()), slog.String("error", err.Error()))
				}
			}
		}
	}()
	// schedule mux interval reset
	defer func() {
		for _, targetContext := range targetContexts {
			if targetContext.perfMuxIntervalsSet {
				err := SetMuxIntervals(targetContext.target, targetContext.perfMuxIntervals, localTempDir)
				if err != nil {
					slog.Error("failed to reset perf mux intervals", slog.String("target", targetContext.target.GetName()), slog.String("error", err.Error()))
				}
			}
		}
	}()
	// check if any targets were successfully prepared
	if numPreparedTargets == 0 {
		err := fmt.Errorf("no targets were successfully prepared")
		slog.Error(err.Error())
		cmd.SilenceUsage = true
		return err
	}
	// prepare the metrics for each target
	for i := range targetContexts {
		go prepareMetrics(&targetContexts[i], localTempDir, channelTargetError, multiSpinner.Status)
	}
	// wait for all metrics to be prepared
	numTargetsWithPreparedMetrics := 0
	for range targetContexts {
		targetError := <-channelTargetError
		if targetError.err != nil {
			slog.Error("failed to prepare metrics", slog.String("target", targetError.target.GetName()), slog.String("error", targetError.err.Error()))
			_ = multiSpinner.Status(targetError.target.GetName(), fmt.Sprintf("Error: %v", targetError.err))
		} else {
			numTargetsWithPreparedMetrics++
		}
	}
	if numTargetsWithPreparedMetrics == 0 {
		err := fmt.Errorf("no targets had metrics successfully prepared")
		slog.Error(err.Error())
		cmd.SilenceUsage = true
		return err
	}
	// show metric names and exit, if requested
	if flagShowMetricNames {
		// stop the multiSpinner
		multiSpinner.Finish()
		for _, targetContext := range targetContexts {
			fmt.Printf("\nMetrics available on %s:\n", targetContext.target.GetName())
			for _, metric := range targetContext.metricDefinitions {
				name, _ := strings.CutPrefix(metric.LegacyName, "metric_")
				fmt.Printf("\"%s\"\n", name)
			}
		}
		return nil
	}
	if flagPrometheusServer {
		for _, targetContext := range targetContexts {
			createPrometheusMetrics(targetContext.metricDefinitions)
		}
	}
	// start the metric production for each target
	collectOnTargetWG := sync.WaitGroup{}
	for i := range targetContexts {
		if targetContexts[i].err == nil {
			finalMessage := "collecting metrics"
			if len(argsWorkload) > 0 {
				finalMessage += ", press Ctrl+c to stop or wait for workload to exit"
			} else if flagDuration == 0 {
				finalMessage += ", press Ctrl+c to stop"
			} else {
				finalMessage += fmt.Sprintf(" for %d seconds", flagDuration)
			}
			_ = multiSpinner.Status(targetContexts[i].target.GetName(), finalMessage)
		}
		collectOnTargetWG.Add(1)
		go collectOnTarget(&targetContexts[i], localTempDir, localOutputDir, &collectOnTargetWG, multiSpinner.Status, signalMgr)
	}
	if flagLive {
		multiSpinner.Finish()
	}
	// Start Prometheus server if requested
	if flagPrometheusServer {
		multiSpinner.Finish()
		fmt.Printf("starting metrics server on %s\n", flagPrometheusServerAddr)
		startPrometheusServer(flagPrometheusServerAddr)
		cmd.SilenceUsage = true
	}
	// wait for all collectOnTarget goroutines to finish
	collectOnTargetWG.Wait()
	// finalize the spinner status, capture any errors, and create output files
	var exitErrs []error
	allPrintedFileNames := make([][]string, 0)
	for i, targetContext := range targetContexts {
		if targetContext.err == nil {
			if !flagLive {
				_ = multiSpinner.Status(targetContext.target.GetName(), "collection complete")
				csvMetricsFile := filepath.Join(localOutputDir, targetContext.target.GetName()+"_metrics.csv")
				exists, _ := util.FileExists(csvMetricsFile)
				if !exists {
					_ = multiSpinner.Status(targetContext.target.GetName(), "no metrics collected")
					exitErrs = append(exitErrs, fmt.Errorf("no metrics collected on target %s, see the log file for details", targetContext.target.GetName()))
				} else {
					targetContext.metadata.PerfSpectVersion = appContext.Version
					summaryFiles, err := summarizeMetrics(localOutputDir, targetContext.target.GetName(), targetContext.metadata, targetContext.metricDefinitions)
					if err != nil {
						err = fmt.Errorf("failed to summarize metrics: %w", err)
						exitErrs = append(exitErrs, err)
					}
					targetContexts[i].printedFiles = append(targetContexts[i].printedFiles, summaryFiles...)
				}
			}
		} else {
			err := fmt.Errorf("failed to collect on target %s: %w", targetContext.target.GetName(), targetContext.err)
			exitErrs = append(exitErrs, err)
		}
		allPrintedFileNames = append(allPrintedFileNames, targetContexts[i].printedFiles)
		// write metadata to file
		if flagWriteEventsToFile {
			if err = targetContext.metadata.WriteJSONToFile(localOutputDir + "/" + targetContext.target.GetName() + "_" + "metadata.json"); err != nil {
				err = fmt.Errorf("failed to write metadata to file: %w", err)
				exitErrs = append(exitErrs, err)
			}
		}
	}
	if !flagLive && !flagPrometheusServer {
		multiSpinner.Finish()
		printOutputFileNames(allPrintedFileNames)
	}
	// join the errors and print them
	err = errors.Join(exitErrs...)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		slog.Error(err.Error())
		cmd.SilenceUsage = true
	}
	return err
}

func prepareTarget(targetContext *targetContext, localTempDir string, channelError chan targetError, statusUpdate progress.MultiSpinnerUpdateFunc, useDefaultMuxInterval bool) {
	myTarget := targetContext.target
	var err error
	_ = statusUpdate(myTarget.GetName(), "configuring target")
	// are PMUs being used on target?
	if !flagNoRoot {
		if family, err := workflow.GetTargetFamily(myTarget); err == nil && cpus.IsIntelCPUFamilyStr(family) {
			output, err := workflow.RunScript(myTarget, script.GetScriptByName(script.PMUBusyScriptName), localTempDir, flagNoRoot)
			if err != nil {
				err = fmt.Errorf("failed to check if PMUs are in use: %w", err)
				_ = statusUpdate(myTarget.GetName(), fmt.Sprintf("Error: %v", err))
				targetContext.err = err
				channelError <- targetError{target: myTarget, err: err}
				return
			}
			for line := range strings.SplitSeq(output.Stdout, "\n") {
				// if one of the PMU MSR registers is active, then the PMU is in use (ignore cpu_cycles)
				if strings.Contains(line, "Active") && !strings.Contains(line, "0x30a") {
					slog.Warn("PMU is in use on target", slog.String("target", myTarget.GetName()), slog.String("line", line))
					_ = statusUpdate(myTarget.GetName(), "Warning: PMU in use, see log for details")
				}
			}
		}
	}
	// check if NMI watchdog is enabled and disable it if necessary
	if !flagNoRoot {
		var nmiWatchdogEnabled bool
		if nmiWatchdogEnabled, err = NMIWatchdogEnabled(myTarget); err != nil {
			err = fmt.Errorf("failed to retrieve NMI watchdog status: %w", err)
			_ = statusUpdate(myTarget.GetName(), fmt.Sprintf("Error: %s", err.Error()))
			targetContext.err = err
			channelError <- targetError{target: myTarget, err: err}
			return
		}
		if nmiWatchdogEnabled {
			if err = DisableNMIWatchdog(myTarget, localTempDir); err != nil {
				err = fmt.Errorf("failed to disable NMI watchdog: %w", err)
				_ = statusUpdate(myTarget.GetName(), fmt.Sprintf("Error: %s", err.Error()))
				targetContext.err = err
				channelError <- targetError{target: myTarget, err: err}
				return
			}
			targetContext.nmiDisabled = true
		}
	}
	// set perf mux interval to desired value
	if !flagNoRoot {
		if targetContext.perfMuxIntervals, err = GetMuxIntervals(myTarget, localTempDir); err != nil {
			err = fmt.Errorf("failed to get perf mux intervals: %w", err)
			_ = statusUpdate(myTarget.GetName(), fmt.Sprintf("Error: %s", err.Error()))
			targetContext.err = err
			channelError <- targetError{target: myTarget, err: err}
			return
		}
		perfMuxInterval := flagPerfMuxInterval
		if useDefaultMuxInterval {
			// set the default mux interval to 16ms for AMD architecture
			vendor, err := workflow.GetTargetVendor(myTarget)
			if err == nil && vendor == cpus.AMDVendor {
				perfMuxInterval = 16
			}
		}
		if err = SetAllMuxIntervals(myTarget, perfMuxInterval, localTempDir); err != nil {
			err = fmt.Errorf("failed to set all perf mux intervals: %w", err)
			_ = statusUpdate(myTarget.GetName(), fmt.Sprintf("Error: %s", err.Error()))
			targetContext.err = err
			channelError <- targetError{target: myTarget, err: err}
			return
		}
		targetContext.perfMuxIntervalsSet = true
	}
	channelError <- targetError{target: myTarget, err: nil}
}

func prepareMetrics(targetContext *targetContext, localTempDir string, channelError chan targetError, statusUpdate progress.MultiSpinnerUpdateFunc) {
	myTarget := targetContext.target
	if targetContext.err != nil {
		channelError <- targetError{target: myTarget, err: nil}
		return
	}
	// load metadata
	var err error
	skipSystemSummary := flagNoSystemSummary
	if flagLive {
		skipSystemSummary = true // no system summary when live, it doesn't get used/printed
	}
	if targetContext.metadata, err = LoadMetadata(myTarget, flagNoRoot, skipSystemSummary, localTempDir, statusUpdate); err != nil {
		_ = statusUpdate(myTarget.GetName(), fmt.Sprintf("Error: %s", err.Error()))
		targetContext.err = err
		channelError <- targetError{target: myTarget, err: err}
		return
	}
	// set the collection interval before loading metrics so that metric expressions using duration_time are compiled with the correct value
	targetContext.metadata.CollectionInterval = time.Duration(flagPerfPrintInterval) * time.Second
	targetContext.metadata.Scope = flagScope
	targetContext.metadata.Granularity = flagGranularity
	slog.Debug("metadata: " + targetContext.metadata.String())
	if !targetContext.metadata.SupportsInstructions {
		slog.Error("Target does not support instructions event collection", slog.String("target", myTarget.GetName()))
		targetContext.err = fmt.Errorf("target not supported, does not support instructions event collection")
		channelError <- targetError{target: myTarget, err: targetContext.err}
		return
	}
	// load metric and event groups
	loader, err := NewLoader(targetContext.metadata.Microarchitecture, flagMetricFilePath != "" && flagEventFilePath != "")
	if err != nil {
		err = fmt.Errorf("failed to create metric and event loader: %w", err)
		_ = statusUpdate(myTarget.GetName(), fmt.Sprintf("Error: %s", err.Error()))
		targetContext.err = err
		channelError <- targetError{target: myTarget, err: err}
		return
	}
	targetContext.metricDefinitions, targetContext.groupDefinitions, err = loader.Load(getLoaderConfig(loader, flagMetricsList, targetContext.metadata, flagMetricFilePath, flagEventFilePath))
	if err != nil {
		err = fmt.Errorf("failed to load metric and event definitions: %w", err)
		_ = statusUpdate(myTarget.GetName(), fmt.Sprintf("Error: %s", err.Error()))
		targetContext.err = err
		channelError <- targetError{target: myTarget, err: err}
		return
	}
	channelError <- targetError{target: myTarget, err: nil}
}

func getProcessesForPerf(myTarget target.Target, pidList []string, count int, filter string) ([]Process, error) {
	var processes []Process
	if len(pidList) > 0 {
		var err error
		processes, err = GetProcesses(myTarget, pidList)
		if err != nil {
			return nil, fmt.Errorf("failed to get processes: %w", err)
		}
	} else {
		var err error
		processes, err = GetHotProcesses(myTarget, count, filter)
		if err != nil {
			return nil, fmt.Errorf("failed to get hot processes: %w", err)
		}
		if len(processes) == 0 {
			return nil, fmt.Errorf("no processes found")
		}
	}
	return processes, nil
}

func getCidsForPerf(myTarget target.Target, cidList []string, count int, filter string, localTempDir string) ([]string, error) {
	var cids []string
	if len(cidList) > 0 {
		var err error
		cids, err = GetCgroups(myTarget, cidList, localTempDir)
		if err != nil {
			return nil, fmt.Errorf("failed to get cgroups: %w", err)
		}
	} else {
		var err error
		cids, err = GetHotCgroups(myTarget, count, filter, localTempDir)
		if err != nil {
			return nil, fmt.Errorf("failed to get hot cgroups: %w", err)
		}
		if len(cids) == 0 {
			return nil, fmt.Errorf("no cgroups found")
		}
	}
	return cids, nil
}

func applyResolvedContainers(targetContext *targetContext, containers []Container) []string {
	containers = assignContainerDisplayNames(containers, targetContext.metadata.ContainerNames)
	if targetContext.metadata.ContainerNames == nil {
		targetContext.metadata.ContainerNames = make(map[string]string, len(containers))
	}
	if targetContext.metadata.ContainerInfo == nil {
		targetContext.metadata.ContainerInfo = make(map[string]ContainerMetadata, len(containers))
	}
	cids := make([]string, 0, len(containers))
	for _, c := range containers {
		cids = append(cids, c.CgroupPath)
		targetContext.metadata.ContainerNames[c.CgroupPath] = c.DisplayName
		workload := inferKubernetesWorkload(c.PodName)
		targetContext.metadata.ContainerInfo[c.DisplayName] = ContainerMetadata{
			ID:          c.ID,
			DisplayName: c.DisplayName,
			Name:        c.Name,
			PodName:     c.PodName,
			ShortPod:    shortenKubernetesPodName(c.PodName, workload),
			Namespace:   c.Namespace,
			Workload:    workload,
			Runtime:     c.Runtime,
			CgroupPath:  c.CgroupPath,
		}
	}
	return cids
}

func collectOnTarget(targetContext *targetContext, localTempDir string, localOutputDir string, wg *sync.WaitGroup, statusUpdate progress.MultiSpinnerUpdateFunc, signalMgr *signalManager) {
	defer wg.Done()
	myTarget := targetContext.target
	if targetContext.err != nil {
		return
	}
	if flagScope == scopeContainer {
		var runtimeErr error
		targetContext.containerRuntimes, runtimeErr = DetectContainerRuntimes(myTarget, flagContainerRuntime, localTempDir, flagNoRoot)
		if runtimeErr != nil {
			slog.Error("failed to detect container runtimes", slog.String("target", myTarget.GetName()), slog.String("error", runtimeErr.Error()))
			_ = statusUpdate(myTarget.GetName(), fmt.Sprintf("Error: %s", runtimeErr.Error()))
			targetContext.err = runtimeErr
			return
		}
	}
	// only refresh if duration is 0, i.e., no timeout, refresh > 0, and pids/cids are not specified
	var needsRefresh bool
	if flagDuration == 0 && flagRefresh > 0 {
		switch flagScope {
		case scopeProcess:
			if len(flagPidList) == 0 {
				needsRefresh = true
			}
		case scopeCgroup:
			if len(flagCidList) == 0 {
				needsRefresh = true
			}
		case scopeContainer:
			needsRefresh = true
		}
	}
	errorChannel := make(chan error)
	frameChannel := make(chan []MetricFrame)
	printCompleteChannel := make(chan []string)
	// get current time for use in setting timestamps on output
	targetContext.metadata.CollectionStartTime = time.Now() // save the start time in the metadata for use when using the --input option to process raw data
	targetContext.metadata.WithWorkload = len(argsWorkload) > 0
	go printMetricsAsync(targetContext, localOutputDir, frameChannel, printCompleteChannel)
	var err error
	for !signalMgr.shouldStop() {
		var processes []Process
		var pids []string
		var cids []string
		if flagScope == scopeProcess {
			// get the list of pids to collect
			processes, err = getProcessesForPerf(myTarget, flagPidList, flagCount, flagFilter)
			if err != nil {
				err = fmt.Errorf("failed to get processes: %w", err)
				slog.Error("failed to get processes", slog.String("error", err.Error()))
				_ = statusUpdate(myTarget.GetName(), fmt.Sprintf("Error: %s", err.Error()))
				break
			}
			// get pids from processes
			for _, process := range processes {
				pids = append(pids, process.pid)
			}
		} else if flagScope == scopeCgroup {
			// get the list of cids to collect
			cids, err = getCidsForPerf(myTarget, flagCidList, flagCount, flagFilter, localTempDir)
			if err != nil {
				if targetContext.perfStartTime.Equal((time.Time{})) {
					targetContext.perfStartTime = time.Now()
				}
				exceededDuration := flagDuration != 0 && time.Since(targetContext.perfStartTime) > time.Duration(flagDuration)*time.Second
				if !exceededDuration && len(flagCidList) == 0 && strings.Contains(err.Error(), "no cgroups found") {
					err = nil // ignore this error, we'll try again
					slog.Debug("no cgroups found, will try again in 5 seconds")
					time.Sleep(5 * time.Second) // wait for 5 seconds before trying again
					continue
				}
				err = fmt.Errorf("failed to get cgroups: %w", err)
				_ = statusUpdate(myTarget.GetName(), fmt.Sprintf("Error: %s", err.Error()))
				break
			}
			// the cgroups' static configuration, for context in the report. The monitored
			// set can change on refresh, so accumulate across refreshes.
			cgroupConfigs, configErr := GetCgroupConfigs(myTarget, cids, localTempDir, flagNoRoot)
			if configErr != nil {
				// supplementary information, so don't fail the collection
				slog.Warn("failed to get cgroup configuration", slog.String("error", configErr.Error()))
			}
			targetContext.metadata.CgroupConfigs = mergeCgroupConfigs(targetContext.metadata.CgroupConfigs, cgroupConfigs)
		} else if flagScope == scopeContainer {
			var containers []Container
			containers, err = GetHotContainers(myTarget, targetContext.containerRuntimes, flagCount, flagFilter, localTempDir, flagNoRoot)
			if err != nil {
				if targetContext.perfStartTime.Equal((time.Time{})) {
					targetContext.perfStartTime = time.Now()
				}
				exceededDuration := flagDuration != 0 && time.Since(targetContext.perfStartTime) > time.Duration(flagDuration)*time.Second
				if !exceededDuration && errors.Is(err, errNoContainersFound) {
					err = nil // ignore this error, we'll try again
					slog.Debug("no containers found, will try again in 5 seconds")
					time.Sleep(5 * time.Second) // wait for 5 seconds before trying again
					continue
				}
				err = fmt.Errorf("failed to get containers: %w", err)
				_ = statusUpdate(myTarget.GetName(), fmt.Sprintf("Error: %s", err.Error()))
				break
			}
			cids = applyResolvedContainers(targetContext, containers)
			// the containers' cgroup static configuration, for context in the report. The monitored
			// set can change on refresh, so accumulate across refreshes.
			cgroupConfigs, configErr := GetCgroupConfigs(myTarget, cids, localTempDir, flagNoRoot)
			if configErr != nil {
				// supplementary information, so don't fail the collection
				slog.Warn("failed to get cgroup configuration", slog.String("error", configErr.Error()))
			}
			for idx := range cgroupConfigs {
				if name, ok := targetContext.metadata.ContainerNames[cgroupConfigs[idx].Name]; ok {
					cgroupConfigs[idx].ContainerName = name
				}
			}
			targetContext.metadata.CgroupConfigs = mergeCgroupConfigs(targetContext.metadata.CgroupConfigs, cgroupConfigs)
		}
		perfCommand, err := getPerfCommand(targetContext.groupDefinitions, pids, cids, flagCpuRange)
		if err != nil {
			err = fmt.Errorf("failed to get perf command: %w", err)
			_ = statusUpdate(myTarget.GetName(), fmt.Sprintf("Error: %s", err.Error()))
			break
		}
		// this timestamp is used to determine if we need to exit the loop, i.e., we've run long enough
		targetContext.perfStartTime = time.Now()
		metaSnapshot := targetContext.metadata
		metaSnapshot.ContainerNames = maps.Clone(targetContext.metadata.ContainerNames)
		metaSnapshot.ContainerInfo = maps.Clone(targetContext.metadata.ContainerInfo)
		go runPerf(myTarget, flagNoRoot, processes, perfCommand, targetContext.groupDefinitions, targetContext.metricDefinitions, metaSnapshot, localTempDir, localOutputDir, frameChannel, errorChannel, signalMgr)
		// wait for runPerf to finish
		perfErr := <-errorChannel // capture and return all errors
		if perfErr != nil {
			if !signalMgr.shouldStop() {
				err = perfErr
				_ = statusUpdate(myTarget.GetName(), fmt.Sprintf("Error: %s", err.Error()))
			}
			slog.Debug("perf error", slog.String("error", perfErr.Error()))
			break
		}
		// perf exited with no errors
		if !needsRefresh {
			slog.Debug("we're done, no refresh needed")
			break
		}
	}
	close(frameChannel) // we're done writing frames so shut it down
	// wait for printing to complete
	targetContext.printedFiles = <-printCompleteChannel
	close(printCompleteChannel)
	// keep track of the error
	targetContext.err = err
}

// runPerf starts Linux perf using the provided command, then reads perf's output
// until perf stops. When collecting for cgroups, perf will be manually terminated if/when the
// run duration exceeds the collection time or the time when the cgroup list needs
// to be refreshed.
func runPerf(myTarget target.Target, noRoot bool, processes []Process, perfCommand string, eventGroupDefinitions []GroupDefinition, metricDefinitions []MetricDefinition, metadata Metadata, localTempDir string, outputDir string, frameChannel chan []MetricFrame, errorChannel chan error, signalMgr *signalManager) {
	// start perf
	stdoutChannel := make(chan []byte)
	stderrChannel := make(chan []byte)
	exitcodeChannel := make(chan int)
	scriptErrorChannel := make(chan error)
	cmdChannel := make(chan *exec.Cmd)
	slog.Debug("running perf stat", slog.String("command", perfCommand))
	perfStatScript := script.ScriptDefinition{
		Name:           "perf stat",
		ScriptTemplate: "exec " + perfCommand,
		Superuser:      !noRoot,
	}
	// start goroutine to run perf, output will be streamed back in provided channels
	go workflow.RunScriptStream(myTarget, perfStatScript, localTempDir, stdoutChannel, stderrChannel, exitcodeChannel, scriptErrorChannel, cmdChannel, noRoot)
	// Drain stdout to avoid blocking if the workload writes to stdout.
	// perf stat emits event lines on stderr; stdout is not used by our pipeline.
	go func() {
		for range stdoutChannel {
			// discard
		}
	}()
	var localCmd *exec.Cmd
	select {
	case localCmd = <-cmdChannel:
	case err := <-scriptErrorChannel:
		if err != nil {
			errorChannel <- err // error running the script
			return
		}
	}
	var stopOnce sync.Once
	stopIteration := func() {
		stopOnce.Do(func() {
			if localCmd == nil || localCmd.Process == nil {
				return
			}
			if children, err := util.GetChildren(localCmd.Process.Pid); err == nil {
				for _, childPID := range children {
					if err := util.SignalProcess(childPID, syscall.SIGKILL); err != nil {
						slog.Debug("failed to kill child process", slog.Int("pid", childPID), slog.String("error", err.Error()))
					}
				}
			} else {
				slog.Debug("failed to get child processes", slog.Int("pid", localCmd.Process.Pid), slog.String("error", err.Error()))
			}
			if err := localCmd.Process.Kill(); err != nil {
				slog.Debug("failed to kill iteration command", slog.Int("pid", localCmd.Process.Pid), slog.String("error", err.Error()))
			}
		})
	}
	// must manually terminate perf in cgroup/container scope when a timeout is specified and/or need to refresh cgroups
	startPerfTimestamp := time.Now()
	cgroupTimeout := 0 // default to 0, which means no timeout
	if isCgroupBasedScope(flagScope) {
		// if cids are specified, we don't need to refresh, but we do need to set a timeout
		if len(flagCidList) > 0 {
			cgroupTimeout = flagDuration
		} else { // no cids are specified
			// if duration is specified, use that as the timeout
			if flagDuration != 0 {
				cgroupTimeout = flagDuration
			} else {
				cgroupTimeout = flagRefresh
			}
		}
	}
	// Start a goroutine to wait for and then process perf output
	const perfEventWaitTime = time.Duration(100 * time.Millisecond) // fallback timer for final interval
	perfProcessingContext, cancelPerfProcessing := context.WithCancel(context.Background())
	intervalBatchChannel := make(chan [][]byte, 10)  // channel to send interval batches (all events for a particular interval) for processing
	donePerfProcessingChannel := make(chan struct{}) // channel to wait for processPerfOutput to finish
	go processPerfOutput(
		perfProcessingContext,
		myTarget,
		metadata,
		eventGroupDefinitions,
		metricDefinitions,
		outputDir,
		processes,
		cgroupTimeout,
		startPerfTimestamp,
		intervalBatchChannel,
		frameChannel,
		donePerfProcessingChannel,
		signalMgr,
		stopIteration,
	)

	// receive perf output and batch by interval
	var currentInterval float64 = -1
	const initialBatchSize = 1000 // initial size of the batch
	currentBatch := make([][]byte, 0, initialBatchSize)
	done := false
	for !done {
		select {
		case lineBytes := <-stderrChannel: // perf output comes in on this channel, one line at a time
			interval := extractInterval(lineBytes)
			if interval < 0 {
				// If the interval is negative, it means the line is not a valid perf event line, skip it
				slog.Warn("skipping invalid perf event line", slog.String("line", string(lineBytes)))
				continue
			}
			// Handle interval change or first line
			if interval != currentInterval {
				// If we have accumulated lines from a previous interval, send them for processing
				if len(currentBatch) > 0 {
					// Send the batch and create a new one to avoid race conditions
					batchToSend := currentBatch
					currentBatch = make([][]byte, 0, len(currentBatch)) // batch sizes are typically the same
					select {
					case intervalBatchChannel <- batchToSend:
					case <-perfProcessingContext.Done():
						done = true
						continue
					}
				}
				// Start a new batch for the new interval
				currentInterval = interval
			}
			// Add the line to the current batch
			currentBatch = append(currentBatch, lineBytes)
		case exitCode := <-exitcodeChannel: // when perf exits, the exit code comes to this channel
			slog.Debug("perf exited", slog.Int("exit code", exitCode))
			// Send the final batch if we have accumulated lines
			if len(currentBatch) > 0 {
				batchToSend := currentBatch
				currentBatch = nil // clear reference since we're done
				select {
				case intervalBatchChannel <- batchToSend:
				case <-time.After(perfEventWaitTime): // timeout to avoid blocking
				}
			}
			done = true // exit the loop
		case err := <-scriptErrorChannel: // if there is an error running perf, it comes here
			if err != nil {
				slog.Error("error from perf", slog.String("error", err.Error()))
			}
			done = true // exit the loop
		}
	}
	// Close the interval batch channel to signal no more batches
	close(intervalBatchChannel)
	// cancel the context to stop processPerfOutput
	cancelPerfProcessing()
	// wait for processPerfOutput to finish
	<-donePerfProcessingChannel
	errorChannel <- nil
}

// processPerfOutput processes perf output in a goroutine and supports cancellation via context.
// This function must not return until the context is cancelled.
// When context is cancelled, this function will close the done channel to signal that processing is complete.
// there are two scenarios where this function will terminate perf:
//  1. when the number of consecutive errors processing events exceeds the maximum (2), triggering a full shutdown
//  2. when the cgroup refresh timeout is reached (in cgroup/container scope), stopping only this iteration's perf command
func processPerfOutput(
	ctx context.Context,
	myTarget target.Target,
	metadata Metadata,
	eventGroupDefinitions []GroupDefinition,
	metricDefinitions []MetricDefinition,
	outputDir string,
	processes []Process,
	cgroupTimeout int,
	startPerfTimestamp time.Time,
	intervalBatchChannel chan [][]byte,
	frameChannel chan []MetricFrame,
	doneChannel chan struct{},
	signalMgr *signalManager,
	stopIteration func(),
) {
	defer close(doneChannel) // close the done channel when the function returns to signal completion
	var frameTimestamp float64
	contextCancelled := false
	var numConsecutiveProcessEventErrors int
	const maxConsecutiveProcessEventErrors = 2
	for !contextCancelled {
		select {
		case batchLines, ok := <-intervalBatchChannel:
			if !ok {
				// Channel closed, no more batches
				contextCancelled = true
				break
			}
			// Process the interval batch
			if len(batchLines) > 0 {
				// write the events to a file
				if flagWriteEventsToFile {
					if err := writeEventsToFile(outputDir+"/"+myTarget.GetName()+"_"+"events.jsonl", batchLines); err != nil {
						slog.Error("failed to write events to file", slog.String("error", err.Error()))
					}
				}
				// process the events
				var metricFrames []MetricFrame
				var err error
				metricFrames, frameTimestamp, err = ProcessEvents(batchLines, eventGroupDefinitions, metricDefinitions, processes, frameTimestamp, metadata)
				if err != nil {
					slog.Warn(err.Error())
					numConsecutiveProcessEventErrors++
					if numConsecutiveProcessEventErrors > maxConsecutiveProcessEventErrors {
						slog.Error("too many consecutive errors processing events, triggering shutdown", slog.Int("max errors", maxConsecutiveProcessEventErrors))
						signalMgr.triggerShutdown()
					}
				} else {
					// send the metrics frames out to be printed
					frameChannel <- metricFrames
					// reset the error count
					numConsecutiveProcessEventErrors = 0
				}
			}
		case <-ctx.Done(): // context cancellation
			contextCancelled = true
		}
		if contextCancelled {
			break
		}
		// for cgroup/container scope, terminate perf if refresh timeout is reached
		if isCgroupBasedScope(flagScope) && cgroupTimeout != 0 {
			if int(time.Since(startPerfTimestamp).Seconds()) >= cgroupTimeout {
				slog.Debug("cgroup refresh timeout reached")
				if stopIteration != nil {
					stopIteration()
				}
			}
		}
	}
	// Drain any remaining batches from the channel
	for {
		select {
		case batchLines, ok := <-intervalBatchChannel:
			if !ok {
				return // Channel closed and drained
			}
			// Process final batches if they exist
			if len(batchLines) > 0 {
				if metricFrames, _, err := ProcessEvents(batchLines, eventGroupDefinitions, metricDefinitions, processes, frameTimestamp, metadata); err == nil {
					select {
					case frameChannel <- metricFrames:
					default: // Don't block if frameChannel is full
					}
				}
			}
		default:
			return // No more batches
		}
	}
}
