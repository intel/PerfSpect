// Copyright (C) 2021-2025 Intel Corporation
// SPDX-License-Identifier: BSD-3-Clause

package instructions

import (
	"regexp"
	"sort"
	"strings"
)

// Pressure tier thresholds, expressed as a percentage of annotated sample weight landing
// on stack-memory instructions.
const (
	TierHighThreshold = 15.0
	TierMedThreshold  = 5.0
)

// Pressure tier labels.
const (
	TierHigh = "HIGH"
	TierMed  = "MED"
	TierLow  = "LOW"
)

// HotInstruction is a stack-memory instruction and the sample weight attributed to it.
type HotInstruction struct {
	Mnemonic string
	Text     string
	Pct      float64
}

// RegPressure is the register-pressure profile of one symbol, as shares of its annotated
// sample weight. StackPct can exceed 100: a read-modify-write such as "xor %r15,-0x50(%rbp)"
// both spills and reloads, so it counts twice, matching the reference implementation.
type RegPressure struct {
	StackPct   float64 // share of weight on stack-memory instructions
	SpillPct   float64 // share of weight on stores to the frame
	ReloadPct  float64 // share of weight on loads from the frame
	GPPct      float64 // share of weight on GP-register spill/reload
	SIMDPct    float64 // share of weight on vector-register spill/reload
	UnknownPct float64 // share of weight where the access direction is ambiguous

	GPRegsUsed   int // distinct GP registers referenced anywhere in the symbol
	SIMDRegsUsed int // distinct vector registers referenced anywhere in the symbol
	InsnCount    int // instructions considered (excludes headers, blanks, canary traffic)

	// UsesFramePointer records whether rbp was detected as a frame pointer. When false,
	// rbp-relative accesses are not treated as stack traffic.
	UsesFramePointer bool

	// HotInstructions lists the heaviest stack-memory instructions, descending by weight.
	HotInstructions []HotInstruction
}

// Tier classifies the symbol's register pressure for display.
func (p RegPressure) Tier() string {
	switch {
	case p.StackPct >= TierHighThreshold:
		return TierHigh
	case p.StackPct >= TierMedThreshold:
		return TierMed
	default:
		return TierLow
	}
}

var (
	reSkipHeader  = regexp.MustCompile(`^[[:space:]]*(Percent|Disassembly|/\*)`)
	reSectionHead = regexp.MustCompile(`^[[:space:]]*<`)
	reBlank       = regexp.MustCompile(`^[[:space:]]*$`)
)

// analyzeInstructions derives the register-pressure profile and APX signals in one pass,
// so both agree on which lines count as instructions, the population both divide by.
func analyzeInstructions(insns []Instruction, maxHot int) (RegPressure, APXSignals) {
	useRBP := detectFramePointer(insns)
	apx := newAPXState()

	var (
		tally     stackTally
		insnCount int
	)
	gpSeen := make(map[string]struct{})
	simdSeen := make(map[string]struct{})
	hotWeight := make(map[HotInstruction]float64)

	// Stack-canary state. The canary is loaded via a segment override, stashed at a fixed
	// frame slot, and compared on exit. None of that is allocator spill traffic, so the
	// slot is identified and then excluded.
	canarySlotKey := ""
	sawCanaryLoad := false

	for _, in := range insns {
		raw := in.Raw
		if reSectionHead.MatchString(raw) {
			// A new function or section header. Multi-instruction APX patterns must not
			// straddle it, so the lookahead is cleared.
			apx.reset()
			continue
		}
		if skipLine(in) {
			continue
		}

		// Canary detection runs against the raw line: deriving Text strips through the
		// final colon, which removes the "%fs:" that identifies the load.
		if isCanaryLine(raw) {
			sawCanaryLoad = true
			continue
		}

		text := in.Text
		mn := mnemonic(text)
		if mn == unknownMnemonic {
			continue
		}

		// The store right after the first canary load names its frame slot (rsp- or, with a
		// frame pointer, rbp-based). Later accesses to that slot are excluded.
		if sawCanaryLoad {
			sawCanaryLoad = false
			if slot := canarySlot(text, useRBP); slot != "" && canarySlotKey == "" {
				canarySlotKey = slot
				continue
			}
		}
		if isCanarySlotAccess(text, canarySlotKey, useRBP) {
			continue
		}

		w := in.Pct
		insnCount++
		collectRegs(text, useRBP, gpSeen, simdSeen)
		apx.observe(text, mn, w, in.Addr, in.HasAddr)

		if tally.add(text, mn, w, useRBP) && maxHot > 0 {
			hotWeight[HotInstruction{Mnemonic: mn, Text: text}] += w
		}
	}

	p := tally.pressure()
	p.GPRegsUsed = len(gpSeen)
	p.SIMDRegsUsed = len(simdSeen)
	p.InsnCount = insnCount
	p.UsesFramePointer = useRBP
	if maxHot > 0 {
		p.HotInstructions = rankHot(hotWeight, tally.total, maxHot)
	}
	return p, apx.signals(tally.total, insnCount)
}

// stackTally accumulates instruction weight, split by stack-memory direction and register
// class. Its shares are relative to the total weight added.
type stackTally struct {
	total, stack, spill, reload, gp, simd, unk float64
}

// add folds in one instruction of weight w and reports whether it touched the stack frame.
func (t *stackTally) add(text, mn string, w float64, useRBP bool) bool {
	t.total += w
	// Spills and reloads target the stack frame. Heap and global accesses are ordinary
	// data traffic, so only stack-relative instructions are classified below.
	if !hasStackMem(text, useRBP) {
		return false
	}

	dir := memDir(text, useRBP)
	simd := isSIMD(text)
	gp := hasGPReg(text, dir)

	switch {
	case isRMW(mn) && dir != memNone:
		// Read-modify-write: one instruction, both a reload and a spill.
		t.stack += w * 2
		t.spill += w
		t.reload += w
		if simd {
			t.simd += w * 2
		} else if gp {
			t.gp += w * 2
		}
	case dir == memStore:
		t.stack += w
		t.spill += w
		if simd {
			t.simd += w
		} else if gp {
			t.gp += w
		}
	case dir == memLoad:
		t.stack += w
		t.reload += w
		if simd {
			t.simd += w
		} else if gp {
			t.gp += w
		}
	default:
		t.stack += w
		t.unk += w
	}
	return true
}

// pressure converts the tally into shares of its total weight.
func (t stackTally) pressure() RegPressure {
	base := t.total
	if base <= 0 {
		base = 1
	}
	return RegPressure{
		StackPct:   t.stack / base * 100,
		SpillPct:   t.spill / base * 100,
		ReloadPct:  t.reload / base * 100,
		GPPct:      t.gp / base * 100,
		SIMDPct:    t.simd / base * 100,
		UnknownPct: t.unk / base * 100,
	}
}

// rankHot returns the heaviest instructions, descending by weight, with percentages
// relative to the symbol's total annotated weight.
func rankHot(weights map[HotInstruction]float64, annTotal float64, limit int) []HotInstruction {
	if len(weights) == 0 {
		return nil
	}
	hot := make([]HotInstruction, 0, len(weights))
	for h, w := range weights {
		if annTotal > 0 {
			h.Pct = w / annTotal * 100
		}
		hot = append(hot, h)
	}
	// Sort by weight descending, then by text so equal weights order deterministically.
	sort.Slice(hot, func(i, j int) bool {
		if hot[i].Pct != hot[j].Pct {
			return hot[i].Pct > hot[j].Pct
		}
		return hot[i].Text < hot[j].Text
	})
	if len(hot) > limit {
		hot = hot[:limit]
	}
	return hot
}

// detectFramePointer reports whether the symbol establishes rbp as a frame pointer, by
// looking for "push %rbp" followed by "mov %rsp,%rbp". Without that prologue, rbp is an
// ordinary general-purpose register and rbp-relative accesses are not stack traffic.
func detectFramePointer(insns []Instruction) bool {
	sawPush := false
	for _, in := range insns {
		line := in.Text
		if line == "" || startsWithComment(line) {
			continue
		}
		if rePushRBP.MatchString(line) {
			sawPush = true
			continue
		}
		if sawPush && reMovRSPRBP.MatchString(line) {
			return true
		}
	}
	return false
}

// collectRegs records every distinct register the instruction references. rsp is always
// excluded, and rbp is excluded when it serves as the frame pointer, since neither is
// available to the register allocator in that role.
func collectRegs(s string, useRBP bool, gpSeen, simdSeen map[string]struct{}) {
	for _, m := range reAnyReg.FindAllStringSubmatch(s, -1) {
		r := m[1]
		if sm := reSIMDNo.FindStringSubmatch(r); sm != nil {
			simdSeen[sm[1]] = struct{}{}
			continue
		}
		norm := normalizeGPReg(r)
		if norm == "" || norm == "rsp" {
			continue
		}
		if useRBP && norm == "rbp" {
			continue
		}
		gpSeen[norm] = struct{}{}
	}
}

// skipLine reports whether an annotate line carries no instruction: blank lines,
// perf headers, lines without an address colon, and comments or labels.
func skipLine(in Instruction) bool {
	if reBlank.MatchString(in.Raw) || reSkipHeader.MatchString(in.Raw) {
		return true
	}
	if !strings.Contains(in.Raw, ":") {
		return true
	}
	return in.Text == "" || startsWithComment(in.Text)
}

// startsWithComment reports whether the text is a comment or label rather than an
// instruction.
func startsWithComment(s string) bool {
	if s == "" {
		return false
	}
	switch s[0] {
	case '#', '<', ';':
		return true
	case '/':
		return strings.HasPrefix(s, "//")
	}
	return false
}
