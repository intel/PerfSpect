// Copyright (C) 2021-2025 Intel Corporation
// SPDX-License-Identifier: BSD-3-Clause

package instructions

import (
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"

	"perfspect/internal/cpus"
	"perfspect/internal/instructions"
	"perfspect/internal/script"
	"perfspect/internal/table"
)

// instruction analysis table names
const (
	SamplingTableName            = "Sampling Precision"
	RegisterPressureTableName    = "Register Pressure"
	RegisterPressureBySymbolName = "Register Pressure by Symbol"
	RegisterPressureStrippedName = "Register Pressure (Stripped Binaries)"
	APXEstimateTableName         = "APX Benefit Estimate"
	CollectionInfoTableName      = "Instruction Analysis Collection"
)

// Menu labels
const (
	SamplingMenuLabel                 = "Sampling Precision"
	RegisterPressureMenuLabel         = "Register Pressure"
	RegisterPressureBySymbolMenuLabel = "Register Pressure by Symbol"
	RegisterPressureStrippedMenuLabel = "Stripped Binaries"
	APXEstimateMenuLabel              = "APX Benefit Estimate"
)

// hotInstructionsPerSymbol caps the hot stack instructions kept per symbol for display.
const hotInstructionsPerSymbol = 5

// maxUnannotatedListed caps how many unannotatable binaries are named individually. A JVM
// workload can produce dozens; beyond this they are summarized as a remainder so the
// field stays readable without hiding the total weight.
const maxUnannotatedListed = 15

var tableDefinitions = map[string]table.TableDefinition{
	SamplingTableName: {
		Name:          SamplingTableName,
		MenuLabel:     SamplingMenuLabel,
		Architectures: []string{cpus.X86Architecture},
		ScriptNames: []string{
			script.HotCodeAnnotateScriptName,
		},
		FieldsFunc:   samplingTableValues,
		InsightsFunc: samplingTableInsights,
	},
	RegisterPressureTableName: {
		Name:          RegisterPressureTableName,
		MenuLabel:     RegisterPressureMenuLabel,
		HasRows:       true,
		Architectures: []string{cpus.X86Architecture},
		ScriptNames: []string{
			script.HotCodeAnnotateScriptName,
		},
		NoDataFound: "No annotatable hot symbols were found. Stripped binaries are analyzed " +
			"per process in the stripped binaries table instead.",
		FieldsFunc: registerPressureTableValues,
	},
	RegisterPressureBySymbolName: {
		Name:          RegisterPressureBySymbolName,
		MenuLabel:     RegisterPressureBySymbolMenuLabel,
		HasRows:       true,
		Architectures: []string{cpus.X86Architecture},
		ScriptNames: []string{
			script.HotCodeAnnotateScriptName,
		},
		NoDataFound: "No annotatable hot symbols were found.",
		FieldsFunc:  registerPressureBySymbolTableValues,
	},
	RegisterPressureStrippedName: {
		Name:          RegisterPressureStrippedName,
		MenuLabel:     RegisterPressureStrippedMenuLabel,
		HasRows:       true,
		Architectures: []string{cpus.X86Architecture},
		ScriptNames: []string{
			script.HotCodeAnnotateScriptName,
		},
		NoDataFound: "No stripped binaries were found in the hot code.",
		FieldsFunc:  registerPressureStrippedTableValues,
	},
	APXEstimateTableName: {
		Name:          APXEstimateTableName,
		MenuLabel:     APXEstimateMenuLabel,
		Architectures: []string{cpus.X86Architecture},
		ScriptNames: []string{
			script.HotCodeAnnotateScriptName,
		},
		NoDataFound: "No annotatable hot symbols were found, so there is nothing to project.",
		FieldsFunc:  apxEstimateTableValues,
	},
	CollectionInfoTableName: {
		Name:          CollectionInfoTableName,
		Architectures: []string{cpus.X86Architecture},
		ScriptNames: []string{
			script.HotCodeAnnotateScriptName,
		},
		FieldsFunc:   collectionInfoTableValues,
		InsightsFunc: collectionInfoInsights,
	},
}

// analyzeCache holds the last target's result. Every table and insight calls analyze,
// and targets are processed one at a time, so one entry makes it run once per target.
var analyzeCache struct {
	sync.Mutex
	stdout string
	valid  bool
	result instructions.Result
}

// analyze runs the shared parse-and-classify step over the collection script's output.
// Callers must treat the returned Result as read-only, as it is shared between them.
func analyze(outputs map[string]script.ScriptOutput) instructions.Result {
	stdout := outputs[script.HotCodeAnnotateScriptName].Stdout
	analyzeCache.Lock()
	defer analyzeCache.Unlock()
	if analyzeCache.valid && analyzeCache.stdout == stdout {
		return analyzeCache.result
	}
	result, err := instructions.Analyze(stdout, hotInstructionsPerSymbol)
	if err != nil {
		slog.Error("failed to analyze hot code", slog.String("error", err.Error()))
		result = instructions.Result{}
	}
	analyzeCache.stdout, analyzeCache.valid, analyzeCache.result = stdout, true, result
	return result
}

// samplingTableValues reports how precisely samples were attributed to instructions. It
// comes first because it decides whether the spill shares that follow can be trusted.
func samplingTableValues(outputs map[string]script.ScriptOutput) []table.Field {
	result := analyze(outputs)
	p := result.Precision()
	return []table.Field{
		{Name: "Sampling Event", Values: []string{result.PerfEvent}},
		{Name: "Precision", Description: "perf's precise_ip for the sampling event: 2 is exact, 1 lands one instruction late, 0 is not precise", Values: []string{p.Label}},
		{Name: "Impact", Values: []string{p.Impact}},
	}
}

// samplingTableInsights flags imprecise sampling in the report's Insights table.
func samplingTableInsights(outputs map[string]script.ScriptOutput, _ table.TableValues) []table.Insight {
	result := analyze(outputs)
	p := result.Precision()
	if p.Trustworthy {
		return nil
	}
	return []table.Insight{{
		Recommendation: "Re-run on a host with precise sampling (PEBS), such as bare metal or a VM that exposes PEBS, before acting on SPILL%.",
		Justification:  fmt.Sprintf("Sampling used %s, which is %s. %s", result.PerfEvent, p.Label, p.Impact),
	}}
}

// collectionInfoInsights flags a target without objdump, which empties every analysis
// table while the collection itself appears to have succeeded.
func collectionInfoInsights(outputs map[string]script.ScriptOutput, _ table.TableValues) []table.Insight {
	if !analyze(outputs).ObjdumpMissing {
		return nil
	}
	return []table.Insight{{
		Recommendation: "Install binutils (objdump) on the target and re-run.",
		Justification: "perf annotate disassembles with objdump, which was not found on the " +
			"target, so no hot symbol could be annotated and the register pressure and APX " +
			"results are empty.",
	}}
}

// registerPressureTableValues renders one row per annotated symbol, ordered by GSTK%
// (HOT% x STACK% / 100): the share of total profile time spent on spill and reload.
func registerPressureTableValues(outputs map[string]script.ScriptOutput) []table.Field {
	result := analyze(outputs)

	var (
		gstk, hot, stack, spill, reload []string
		gp, simd, unknown, tier         []string
		symbol, dso, gpRegs, simdRegs   []string
		insnCount, hotInsns             []string
	)
	for _, s := range result.Analyzed {
		p := s.Pressure
		gstk = append(gstk, pct(s.GlobalStackPct))
		hot = append(hot, pct(s.HotPct))
		stack = append(stack, pct(p.StackPct))
		spill = append(spill, pct(p.SpillPct))
		reload = append(reload, pct(p.ReloadPct))
		gp = append(gp, pct(p.GPPct))
		simd = append(simd, pct(p.SIMDPct))
		unknown = append(unknown, pct(p.UnknownPct))
		tier = append(tier, p.Tier())
		symbol = append(symbol, s.Name)
		dso = append(dso, s.DSO)
		gpRegs = append(gpRegs, strconv.Itoa(p.GPRegsUsed))
		simdRegs = append(simdRegs, strconv.Itoa(p.SIMDRegsUsed))
		insnCount = append(insnCount, strconv.Itoa(p.InsnCount))
		hotInsns = append(hotInsns, formatHotInstructions(p.HotInstructions))
	}

	return []table.Field{
		{Name: "GSTK%", Description: "share of total profile weight this symbol spends on stack-memory instructions (HOT% x STACK% / 100)", Values: gstk},
		{Name: "HOT%", Description: "share of all profile samples in this symbol", Values: hot},
		{Name: "STACK%", Description: "share of this symbol's weight on stack-memory instructions; read-modify-write counts twice, so this can exceed 100%", Values: stack},
		{Name: "SPILL%", Description: "share of this symbol's weight storing registers to the frame", Values: spill},
		{Name: "RELD%", Description: "share of this symbol's weight loading registers back from the frame", Values: reload},
		{Name: "GP%", Description: "portion of stack traffic attributed to general-purpose registers", Values: gp},
		{Name: "SIMD%", Description: "portion of stack traffic attributed to vector registers", Values: simd},
		{Name: "UNK%", Description: "stack traffic whose direction could not be determined", Values: unknown},
		{Name: "PRES", Description: fmt.Sprintf("pressure tier: HIGH >= %.0f%% STACK, MED >= %.0f%%, else LOW", instructions.TierHighThreshold, instructions.TierMedThreshold), Values: tier},
		{Name: "Symbol", Values: symbol},
		{Name: "DSO", Values: dso},
		{Name: "GP Regs", Description: "distinct general-purpose registers referenced in this symbol", Values: gpRegs},
		{Name: "SIMD Regs", Description: "distinct vector registers referenced in this symbol", Values: simdRegs},
		{Name: "Instructions", Description: "instructions considered, excluding headers and stack-canary traffic", Values: insnCount},
		{Name: "Hot Stack Instructions", Description: "heaviest stack-memory instructions in this symbol", Values: hotInsns},
	}
}

// registerPressureStrippedTableValues renders one row per process and stripped binary.
// With no symbols, each row pools every sampled instruction in that binary.
func registerPressureStrippedTableValues(outputs map[string]script.ScriptOutput) []table.Field {
	result := analyze(outputs)

	var (
		gstk, hot, stack, spill, reload []string
		gp, simd, unknown, tier         []string
		comm, dso, insnCount, hotInsns  []string
	)
	for _, s := range result.Stripped {
		p := s.Pressure
		gstk = append(gstk, pct(s.GlobalStackPct))
		hot = append(hot, pct(s.HotPct))
		stack = append(stack, pct(p.StackPct))
		spill = append(spill, pct(p.SpillPct))
		reload = append(reload, pct(p.ReloadPct))
		gp = append(gp, pct(p.GPPct))
		simd = append(simd, pct(p.SIMDPct))
		unknown = append(unknown, pct(p.UnknownPct))
		tier = append(tier, p.Tier())
		comm = append(comm, s.Comm)
		dso = append(dso, s.DSO)
		insnCount = append(insnCount, strconv.Itoa(p.InsnCount))
		hotInsns = append(hotInsns, formatHotInstructions(p.HotInstructions))
	}

	return []table.Field{
		{Name: "GSTK%", Description: "share of total profile weight this binary spends on stack-memory instructions in this process (HOT% x STACK% / 100)", Values: gstk},
		{Name: "HOT%", Description: "share of all profile samples matched to an instruction in this binary, in this process", Values: hot},
		{Name: "STACK%", Description: "share of this row's weight on stack-memory instructions; read-modify-write counts twice, so this can exceed 100%", Values: stack},
		{Name: "SPILL%", Description: "share of this row's weight storing registers to the frame", Values: spill},
		{Name: "RELD%", Description: "share of this row's weight loading registers back from the frame", Values: reload},
		{Name: "GP%", Description: "portion of stack traffic attributed to general-purpose registers", Values: gp},
		{Name: "SIMD%", Description: "portion of stack traffic attributed to vector registers", Values: simd},
		{Name: "UNK%", Description: "stack traffic whose direction could not be determined", Values: unknown},
		{Name: "PRES", Description: fmt.Sprintf("pressure tier: HIGH >= %.0f%% STACK, MED >= %.0f%%, else LOW", instructions.TierHighThreshold, instructions.TierMedThreshold), Values: tier},
		{Name: "Process", Description: "command name (comm) of the sampled process", Values: comm},
		{Name: "DSO", Description: "stripped binary the samples landed in", Values: dso},
		{Name: "Instructions", Description: "distinct sampled instructions classified", Values: insnCount},
		{Name: "Hot Stack Instructions", Description: "heaviest stack-memory instructions in this binary", Values: hotInsns},
	}
}

// collectionInfoTableValues reports how the collection went, including any binaries that
// could not be annotated. A stripped binary yields no per-symbol detail at all, so it is
// surfaced explicitly rather than left to look like a thin result.
func collectionInfoTableValues(outputs map[string]script.ScriptOutput) []table.Field {
	result := analyze(outputs)

	strippedNote := "none"
	if lost := result.LostHotPct(); lost > 0 {
		// One entry per line, weight first: JVM workloads list dozens of binaries. Advice
		// is given per entry because the remedy differs per binary.
		lines := []string{fmt.Sprintf("%.2f%% of sampled weight could not be annotated:", lost)}
		dsos := result.UnannotatedDSOs()
		// Entries that round to 0.00% carry no information and would otherwise fill the
		// list: a JVM contributes one per thread that briefly ran JIT code. They are
		// folded into the remainder instead of being named.
		named := 0
		for _, d := range dsos {
			if d.HotPct < 0.005 {
				break // sorted descending, so everything after this is negligible too
			}
			named++
		}
		shown := dsos[:named]
		if len(shown) > maxUnannotatedListed {
			shown = shown[:maxUnannotatedListed]
		}
		for _, d := range shown {
			line := fmt.Sprintf("  %6.2f%%  %s", d.HotPct, d.DSO)
			if advice := d.Reason.Advice(); advice != "" {
				line += " - " + advice
			}
			lines = append(lines, line)
		}
		if rest := len(dsos) - len(shown); rest > 0 {
			var restPct float64
			for _, d := range dsos[len(shown):] {
				restPct += d.HotPct
			}
			lines = append(lines, fmt.Sprintf("  %6.2f%%  (+%d more binaries)", restPct, rest))
		}
		strippedNote = strings.Join(lines, "\n")
	}

	jitNote := "not requested"
	if result.JITInjected != nil {
		jitSeen, jitOK := result.JITMethods()
		switch {
		case !*result.JITInjected:
			// Almost always the runtime emitted no jitdump, which for the JVM means the
			// JVMTI agent was not loaded at launch. Say so, because the run otherwise
			// looks like a successful one that simply found no JIT code.
			jitNote = "perf inject --jit failed; JIT-compiled code was not analyzed"
		case jitSeen > 0 && jitOK == 0 && result.ObjdumpMissing:
			jitNote = fmt.Sprintf("%d JIT methods were found but none could be annotated: "+
				"objdump was not found on the target. Install binutils and re-run.", jitSeen)
		case jitSeen > 0 && jitOK == 0 && result.Symfs != "":
			// --jit and --symfs conflict: --symfs prefixes every lookup with its root, so
			// the JIT images outside it are never found, yet the run otherwise looks fine.
			jitNote = fmt.Sprintf("BROKEN BY --symfs: %d JIT methods were found but none "+
				"could be annotated. perf inject writes per-method images outside the "+
				"--symfs=%s root, where perf cannot find them. Re-run without --symfs to "+
				"analyze JIT code; the two cannot be combined in one collection.",
				jitSeen, result.Symfs)
		case jitSeen > 0 && jitOK == 0:
			jitNote = fmt.Sprintf("%d JIT methods were found but none could be annotated", jitSeen)
		case jitOK > 0:
			jitNote = fmt.Sprintf("%d JIT-compiled methods analyzed", jitOK)
		default:
			// inject succeeds trivially with nothing to fold in, so this is the common
			// case of the runtime never having emitted a jitdump.
			jitNote = "no JIT-compiled code was found. The runtime must emit a jitdump: " +
				"for the JVM, launch it with -agentpath:<linux-tools>/libperf-jvmti.so. " +
				"This cannot be enabled on an already-running process."
		}
	}

	return []table.Field{
		{Name: "Sampling Event", Values: []string{result.PerfEvent}},
		{Name: "Sampling Precision", Description: "how exactly samples were attributed to instructions; see the Sampling Precision table", Values: []string{result.Precision().Label}},
		{Name: "JIT Analysis", Description: "whether JIT-compiled code was folded into the recording for analysis", Values: []string{jitNote}},
		{Name: "Symbols Analyzed", Values: []string{strconv.Itoa(len(result.Analyzed))}},
		{Name: "Stripped Binaries Analyzed", Description: "process and stripped binary pairs classified from their sampled instructions", Values: []string{strconv.Itoa(len(result.Stripped))}},
		{Name: "Symbols Not Annotatable", Values: []string{strconv.Itoa(len(result.Unannotated))}},
		{Name: "Unannotatable Binaries", Values: []string{strippedNote}},
	}
}

func pct(v float64) string {
	return fmt.Sprintf("%.2f", v)
}

// cellListSeparator joins a list (hot instructions, DSOs) onto one line so txt, json and
// xlsx rows stay aligned; the HTML renderer splits on it. A pipe never appears in AT&T
// operands.
const cellListSeparator = " | "

// formatHotInstructions renders one symbol's hot stack instructions as a single-line cell.
func formatHotInstructions(hot []instructions.HotInstruction) string {
	if len(hot) == 0 {
		return ""
	}
	parts := make([]string, 0, len(hot))
	for _, h := range hot {
		// Collapse internal whitespace: perf pads mnemonics out to a fixed column, which
		// looks wrong once several instructions share a cell.
		text := strings.Join(strings.Fields(h.Text), " ")
		parts = append(parts, fmt.Sprintf("%.1f%% %s", h.Pct, text))
	}
	return strings.Join(parts, cellListSeparator)
}

// apxEstimateTableValues projects what Intel APX might recover from the profiled code.
func apxEstimateTableValues(outputs map[string]script.ScriptOutput) []table.Field {
	result := analyze(outputs)

	// Without precise sampling the spill costs the model starts from are noise, and a
	// headline number gets quoted without its caveat. Withhold it.
	if result.PreciseIP == 0 {
		return []table.Field{{
			Name: "Estimate",
			Values: []string{"not available: sampling is not precise (no PEBS), so spill " +
				"costs cannot be attributed to instructions. Re-run on bare metal or a VM " +
				"that exposes PEBS."},
		}}
	}

	// With nothing annotatable the model would report a 0.00% gain, which reads as "APX
	// would not help" rather than "no data". Say so instead.
	population := result.APXPopulation()
	if len(population) == 0 {
		return []table.Field{{
			Name: "Estimate",
			Values: []string{"not available: no annotatable hot symbols were found, so there " +
				"is nothing to project from. See the collection section for which binaries " +
				"could not be annotated."},
		}}
	}

	e := instructions.EstimateAPX(population)
	if e.SymbolsIncluded == 0 && e.SymbolsAPX > 0 {
		return []table.Field{{
			Name: "Estimate",
			Values: []string{fmt.Sprintf("not available: all %d hot symbols already use r16-r31 "+
				"(APX), so there is no register-file doubling left to project.", e.SymbolsAPX)},
		}}
	}

	headline := fmt.Sprintf("%.2f%%", e.RealisticPct)
	if e.AlreadyUsesAPX {
		headline = fmt.Sprintf("%.2f%% (covers only code not yet using APX: %d symbols "+
			"already using r16-r31 are left out)", e.RealisticPct, e.SymbolsAPX)
	}

	avgRegs := "n/a"
	if e.AvgGPRegistersUsed >= 0 {
		avgRegs = fmt.Sprintf("%.0f of %d", e.AvgGPRegistersUsed, e.MaxGPRegisters)
	}

	return []table.Field{
		{Name: "Estimated Gain (realistic)", Description: "headline projection: GP spill cost x realization factor x secondary-feature lift", Values: []string{headline}},
		{Name: "Estimated Gain (upper bound)", Description: "if every GP spill were eliminated", Values: []string{fmt.Sprintf("%.2f%%", e.UpperBoundPct)}},
		{Name: "GP Spill/Reload Cost", Description: "share of total profile weight spent on general-purpose spill and reload; the ceiling this model works from", Values: []string{fmt.Sprintf("%.2f%%", e.GPStackPct)}},
		{Name: "GP Register Utilization", Description: "spill-weighted mean of distinct GP registers per symbol", Values: []string{avgRegs}},
		{Name: "Realization Factor", Description: "assumed fraction of GP spill traffic APX recovers, interpolated from register-file utilization", Values: []string{fmt.Sprintf("%.3f", e.GPRFactor)}},
		{Name: "Secondary Feature Lift", Description: "multiplier from NDD, CCMP and PUSH2/POP2 together", Values: []string{fmt.Sprintf("%.3f", e.Lift)}},
		{Name: "Attribution", Description: "how the realistic estimate splits across features", Values: []string{fmt.Sprintf(
			"GP registers %.2f%%, NDD %.2f%%, CCMP %.2f%%, PUSH2 %.2f%%",
			e.GPRContribPct, e.NDDContribPct, e.CCMPContribPct, e.Push2ContribPct)}},
		{Name: "Symbols Included", Description: fmt.Sprintf("symbols, and stripped binaries per process, below %.1f%% HOT%% are excluded as too cold to be meaningful; code already using r16-r31 is excluded as it has nothing to gain", instructions.APXMinSamplePct), Values: []string{fmt.Sprintf("%d (%d too cold, %d already using APX)", e.SymbolsIncluded, e.SymbolsSkipped, e.SymbolsAPX)}},
		{Name: "Caveat", Values: []string{"This is a projection from a heuristic model, not a measurement. " +
			"Its coefficients are judgement calls inherited from the reference tool and have " +
			"not been validated on APX hardware with an APX toolchain. Treat it as an " +
			"indication of whether this workload is worth investigating, not as a predicted speedup."}},
	}
}

// maxDSOsListed caps how many DSOs are named per aggregated symbol.
const maxDSOsListed = 4

// registerPressureBySymbolTableValues collapses every instance of a symbol into one row.
// JIT profiles over-count otherwise: each process compiles its own copy and a tiered JIT
// recompiles hot methods, so one method can spread across a dozen unremarkable rows.
func registerPressureBySymbolTableValues(outputs map[string]script.ScriptOutput) []table.Field {
	result := analyze(outputs)
	aggregates := instructions.AggregateBySymbol(result.Analyzed)

	var (
		gstk, hot, stack, spill, reload []string
		gp, simd, unknown, tier         []string
		symbol, instances, dsos         []string
		gpRegs, insnCount               []string
	)
	for _, a := range aggregates {
		p := a.Pressure
		gstk = append(gstk, pct(a.GlobalStackPct))
		hot = append(hot, pct(a.HotPct))
		stack = append(stack, pct(p.StackPct))
		spill = append(spill, pct(p.SpillPct))
		reload = append(reload, pct(p.ReloadPct))
		gp = append(gp, pct(p.GPPct))
		simd = append(simd, pct(p.SIMDPct))
		unknown = append(unknown, pct(p.UnknownPct))
		tier = append(tier, p.Tier())
		symbol = append(symbol, a.Name)
		instances = append(instances, strconv.Itoa(a.Instances))
		dsos = append(dsos, formatDSOs(a.DSOs))
		gpRegs = append(gpRegs, strconv.Itoa(p.GPRegsUsed))
		insnCount = append(insnCount, strconv.Itoa(p.InsnCount))
	}

	return []table.Field{
		{Name: "GSTK%", Description: "combined share of total profile weight this symbol spends on stack-memory instructions, summed over every instance", Values: gstk},
		{Name: "HOT%", Description: "combined share of all profile samples in this symbol, summed over every instance", Values: hot},
		{Name: "STACK%", Description: "share of this symbol's weight on stack-memory instructions, averaged over instances weighted by how hot each one was", Values: stack},
		{Name: "SPILL%", Description: "weighted-average share of weight storing registers to the frame", Values: spill},
		{Name: "RELD%", Description: "weighted-average share of weight loading registers back from the frame", Values: reload},
		{Name: "GP%", Description: "weighted-average portion of stack traffic attributed to general-purpose registers", Values: gp},
		{Name: "SIMD%", Description: "weighted-average portion of stack traffic attributed to vector registers", Values: simd},
		{Name: "UNK%", Description: "weighted-average stack traffic whose direction could not be determined", Values: unknown},
		{Name: "PRES", Description: "pressure tier, recomputed from the combined STACK%", Values: tier},
		{Name: "Symbol", Values: symbol},
		{Name: "Instances", Description: "compiled copies analyzed. Greater than one when several processes each compiled the method, or a tiered JIT recompiled it", Values: instances},
		{Name: "DSOs", Description: "binaries the instances came from, heaviest first", Values: dsos},
		{Name: "GP Regs", Description: "largest number of distinct general-purpose registers seen in any instance", Values: gpRegs},
		{Name: "Instructions", Description: "largest instruction count seen in any instance", Values: insnCount},
	}
}

// formatDSOs renders the contributing binaries on one line, capped so a method compiled
// across many processes does not produce an unreadable cell.
func formatDSOs(names []string) string {
	if len(names) == 0 {
		return ""
	}
	if len(names) <= maxDSOsListed {
		return strings.Join(names, cellListSeparator)
	}
	shown := append([]string{}, names[:maxDSOsListed]...)
	shown = append(shown, fmt.Sprintf("(+%d more)", len(names)-maxDSOsListed))
	return strings.Join(shown, cellListSeparator)
}
