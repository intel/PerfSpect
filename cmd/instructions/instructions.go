// Copyright (C) 2021-2025 Intel Corporation
// SPDX-License-Identifier: BSD-3-Clause

// Package instructions is a subcommand of the root command. It analyzes the
// sample-weighted disassembly of hot code on target(s) to report register pressure and
// other instruction-level characteristics.
package instructions

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"perfspect/internal/app"
	"perfspect/internal/progress"
	"perfspect/internal/report"
	"perfspect/internal/script"
	"perfspect/internal/table"
	"perfspect/internal/target"
	"perfspect/internal/util"
	"perfspect/internal/workflow"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

const cmdName = "instructions"

var examples = []string{
	fmt.Sprintf("  Instruction analysis of local host:    $ %s %s", app.Name, cmdName),
	fmt.Sprintf("  Instruction analysis of remote target: $ %s %s --target 192.168.1.1 --user fred --key fred_key", app.Name, cmdName),
	fmt.Sprintf("  Analyze specific processes:            $ %s %s --pids 1234,5678", app.Name, cmdName),
	fmt.Sprintf("  Register pressure only:                $ %s %s --register-pressure", app.Name, cmdName),
	fmt.Sprintf("  Java / JIT-compiled code:              $ %s %s --jit --pids $(pgrep -x java)", app.Name, cmdName),
}

var Cmd = &cobra.Command{
	Use:     cmdName,
	Aliases: []string{"insn"},
	Short:   "Analyze instructions in hot code on target(s)",
	Long: `Analyze the instructions in hot code on target(s).

Samples the target with perf, then disassembles the hottest symbols and classifies each
instruction. Reports register spill and reload traffic, split by general-purpose versus
vector registers.

Stripped binaries have no symbols to annotate. Their sampled instructions are disassembled
with objdump and reported per process instead, so they appear in the APX estimate but
not in the per-symbol tables.`,
	Example:       strings.Join(examples, "\n"),
	RunE:          runCmd,
	PreRunE:       validateFlags,
	GroupID:       "primary",
	Args:          cobra.NoArgs,
	SilenceErrors: true,
}

var (
	flagInput            string
	flagFormat           []string
	flagDuration         int
	flagFrequency        int
	flagPids             []int
	flagTopSymbols       int
	flagJobs             int
	flagIncludeKernel    bool
	flagJIT              bool
	flagSymfs            string
	flagNoSystemSummary  bool
	flagRegisterPressure bool
	flagAll              bool
)

const (
	flagDurationName         = "duration"
	flagFrequencyName        = "frequency"
	flagPidsName             = "pids"
	flagTopSymbolsName       = "top"
	flagJobsName             = "jobs"
	flagIncludeKernelName    = "kernel"
	flagJITName              = "jit"
	flagSymfsName            = "symfs"
	flagNoSystemSummaryName  = "no-summary"
	flagRegisterPressureName = "register-pressure"
	flagAllName              = "all"
)

// analysisTables are always reported together. The APX estimate derives from the same
// per-symbol spill figures as the register-pressure tables, so it is not opt-in.
var analysisTables = []table.TableDefinition{
	tableDefinitions[SamplingTableName],
	tableDefinitions[RegisterPressureTableName],
	tableDefinitions[RegisterPressureBySymbolName],
	tableDefinitions[RegisterPressureStrippedName],
	tableDefinitions[APXEstimateTableName],
}

func init() {
	// Both are accepted and inert: every analysis is currently reported unconditionally.
	// They are kept so the selection surface does not have to change when further
	// analyses are added, and their help text says as much.
	Cmd.Flags().BoolVar(&flagRegisterPressure, flagRegisterPressureName, false, "")
	Cmd.Flags().BoolVar(&flagAll, flagAllName, true, "")
	Cmd.Flags().StringVar(&flagInput, app.FlagInputName, "", "")
	Cmd.Flags().StringSliceVar(&flagFormat, app.FlagFormatName, []string{report.FormatAll}, "")
	Cmd.Flags().IntVar(&flagDuration, flagDurationName, 10, "")
	// 500 Hz follows the reference implementation. Precise attribution matters here: too
	// sparse a profile makes the per-symbol instruction weights unreliable.
	Cmd.Flags().IntVar(&flagFrequency, flagFrequencyName, 500, "")
	Cmd.Flags().IntSliceVar(&flagPids, flagPidsName, nil, "")
	Cmd.Flags().IntVar(&flagTopSymbols, flagTopSymbolsName, 50, "")
	Cmd.Flags().IntVar(&flagJobs, flagJobsName, 4, "")
	Cmd.Flags().BoolVar(&flagIncludeKernel, flagIncludeKernelName, false, "")
	Cmd.Flags().BoolVar(&flagJIT, flagJITName, false, "")
	Cmd.Flags().StringVar(&flagSymfs, flagSymfsName, "", "")
	Cmd.Flags().BoolVar(&flagNoSystemSummary, flagNoSystemSummaryName, false, "")

	workflow.AddTargetFlags(Cmd)

	Cmd.SetUsageFunc(usageFunc)
}

func usageFunc(cmd *cobra.Command) error {
	cmd.Printf("Usage: %s [flags]\n\n", cmd.CommandPath())
	cmd.Printf("Examples:\n%s\n\n", cmd.Example)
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

	analysisFlags := []app.Flag{
		{Name: flagAllName, Help: "run all analyses. Reserved: every analysis already runs unconditionally"},
		{Name: flagRegisterPressureName, Help: "register spill/reload pressure, and the Intel APX benefit it implies. Reserved: this already runs unconditionally"},
	}
	groups = append(groups, app.FlagGroup{GroupName: "Analyses", Flags: analysisFlags})

	groups = append(groups, app.FlagGroup{
		GroupName: "Options",
		Flags: []app.Flag{
			{
				Name: flagDurationName,
				Help: "number of seconds to run the collection",
			},
			{
				Name: flagFrequencyName,
				Help: "approximate samples per second on a busy CPU, applied as a fixed period of peak clock / frequency cycles",
			},
			{
				Name: flagPidsName,
				Help: "comma separated list of PIDs. If not specified, the whole system is sampled",
			},
			{
				Name: flagTopSymbolsName,
				Help: "number of hottest symbols to disassemble and analyze",
			},
			{
				Name: flagJobsName,
				Help: "number of parallel disassembly workers",
			},
			{
				Name: flagIncludeKernelName,
				Help: "include kernel symbols (userspace only by default)",
			},
			{
				Name: flagJITName,
				Help: "analyze JIT-compiled code (Java, Node.js). The runtime must emit a jitdump; for the JVM add -agentpath:<path>/libperf-jvmti.so. Cannot be combined with --symfs",
			},
			{
				Name: app.FlagFormatName,
				Help: fmt.Sprintf("choose output format(s) from: %s", strings.Join(append([]string{report.FormatAll}, report.FormatHtml, report.FormatTxt, report.FormatJson), ", ")),
			},
			{
				Name: flagNoSystemSummaryName,
				Help: "do not include system summary table in report",
			},
		},
	})
	groups = append(groups, workflow.GetTargetFlagGroup())
	groups = append(groups, app.FlagGroup{
		GroupName: "Advanced Options",
		Flags: []app.Flag{
			{
				Name: flagSymfsName,
				Help: "filesystem root to resolve binaries under, such as a sysroot holding unstripped copies at the same paths. Every lookup goes under this root, so system libraries must be there too. Cannot be combined with --jit",
			},
			{
				Name: app.FlagInputName,
				Help: "\".raw\" file, or directory containing \".raw\" files. Will skip data collection and use raw data for reports.",
			},
		},
	})
	return groups
}

func validateFlags(cmd *cobra.Command, args []string) error {
	formatOptions := append([]string{report.FormatAll}, report.FormatHtml, report.FormatTxt, report.FormatJson)
	for _, format := range flagFormat {
		if !slices.Contains(formatOptions, format) {
			return workflow.FlagValidationError(cmd, fmt.Sprintf("format options are: %s", strings.Join(formatOptions, ", ")))
		}
	}
	if flagInput != "" {
		if _, err := os.Stat(flagInput); os.IsNotExist(err) {
			return workflow.FlagValidationError(cmd, fmt.Sprintf("input file %s does not exist", flagInput))
		}
	}
	if flagDuration <= 0 {
		return workflow.FlagValidationError(cmd, "duration must be greater than 0")
	}
	if flagFrequency <= 0 {
		return workflow.FlagValidationError(cmd, "frequency must be greater than 0")
	}
	if flagTopSymbols <= 0 {
		return workflow.FlagValidationError(cmd, "top must be greater than 0")
	}
	if flagJobs <= 0 {
		return workflow.FlagValidationError(cmd, "jobs must be greater than 0")
	}
	for _, pid := range flagPids {
		if pid < 0 {
			return workflow.FlagValidationError(cmd, "PID must be 0 or greater")
		}
	}
	if err := workflow.ValidateTargetFlags(cmd); err != nil {
		return workflow.FlagValidationError(cmd, err.Error())
	}
	return nil
}

// selectedTables resolves which tables to include. Every analysis table is reported today;
// --all and --register-pressure are reserved for when there are analyses to choose between.
func selectedTables() []table.TableDefinition {
	var tables []table.TableDefinition
	if !flagNoSystemSummary {
		tables = append(tables, app.TableDefinitions[app.SystemSummaryTableName])
	}
	tables = append(tables, analysisTables...)
	tables = append(tables, tableDefinitions[CollectionInfoTableName])
	return tables
}

func runCmd(cmd *cobra.Command, args []string) error {
	reportingCommand := workflow.ReportingCommand{
		Cmd:            cmd,
		ReportNamePost: "insn",
		ScriptParams: map[string]string{
			"Duration":      strconv.Itoa(flagDuration),
			"Frequency":     strconv.Itoa(flagFrequency),
			"PIDs":          strings.Join(util.IntSliceToStringSlice(flagPids), ","),
			"TopSymbols":    strconv.Itoa(flagTopSymbols),
			"Jobs":          strconv.Itoa(flagJobs),
			"IncludeKernel": strconv.FormatBool(flagIncludeKernel),
			"JIT":           strconv.FormatBool(flagJIT),
			"Symfs":         flagSymfs,
		},
		Tables:       selectedTables(),
		InsightsFunc: insightsTableValues,
		AdhocFunc:    reportSamplingPrecision,
		Input:        flagInput,
		Formats:      flagFormat,
	}

	// Warn before collecting rather than only in the report: the two are mutually
	// exclusive and the failure is silent, yielding a plausible-looking table of
	// whatever cold symbols happened to resolve.
	if flagJIT && flagSymfs != "" {
		cmd.PrintErrln("WARNING: --jit and --symfs cannot be combined. perf inject writes " +
			"per-method JIT images outside the --symfs root, where perf cannot find them, " +
			"so no JIT-compiled code will be analyzed. Drop --symfs to analyze JIT code, or " +
			"drop --jit to resolve binaries under the --symfs root.")
	}

	report.RegisterHTMLRenderer(RegisterPressureTableName, registerPressureHTMLRenderer)
	report.RegisterHTMLRenderer(RegisterPressureBySymbolName, registerPressureBySymbolHTMLRenderer)
	report.RegisterHTMLRenderer(RegisterPressureStrippedName, registerPressureHTMLRenderer)
	report.RegisterHTMLRenderer(CollectionInfoTableName, collectionInfoHTMLRenderer)

	return reportingCommand.Run()
}

// insightsTableValues gathers the tables' insights, saying so when there are none rather
// than showing the generic no-data message.
func insightsTableValues(allTableValues []table.TableValues, outputs map[string]script.ScriptOutput) table.TableValues {
	tv := workflow.DefaultInsightsFunc(allTableValues, outputs)
	tv.NoDataFound = "No sampling caveats."
	return tv
}

// reportSamplingPrecision puts each target's sampling precision on the console after the
// report paths, so an untrustworthy SPILL% is flagged without opening the report.
func reportSamplingPrecision(_ app.Context, outputs map[string]script.ScriptOutput, t target.Target, status progress.MultiSpinnerUpdateFunc) error {
	result := analyze(outputs)
	p := result.Precision()
	msg := fmt.Sprintf("sampling %s with %s", p.Label, result.PerfEvent)
	if !p.Trustworthy {
		msg = fmt.Sprintf("WARNING: %s; see the %s table", msg, SamplingTableName)
		if p.Level == 0 {
			msg += " (SPILL% is not trustworthy)"
		} else {
			msg += " (SPILL% is overstated)"
		}
	}
	// Checked last so it leads: without objdump nothing was annotated at all.
	if result.ObjdumpMissing {
		msg = "WARNING: objdump not found on target, nothing could be annotated (install binutils); " + msg
	}
	return status(t.GetName(), msg)
}
