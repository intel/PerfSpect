// Copyright (C) 2021-2025 Intel Corporation
// SPDX-License-Identifier: BSD-3-Clause

package instructions

import (
	"regexp"
	"sort"
	"strings"
)

// sectionStrippedPrefix names the per-DSO disassembly sections the collection script emits
// for stripped binaries.
const sectionStrippedPrefix = "stripped_"

// reRawAddr matches the symbol name perf gives a sample it could not resolve.
var reRawAddr = regexp.MustCompile(`^0x[0-9a-fA-F]+$`)

// StrippedBinary is the register-pressure profile of one stripped binary within one
// process. With no symbols to annotate, its sampled instructions are classified as a pool,
// as the reference tool's stripped fallback does.
type StrippedBinary struct {
	Comm string
	DSO  string
	// HotPct is the share of all profile samples matched to an instruction in this binary.
	HotPct float64
	// Pressure shares are relative to HotPct. InsnCount is the distinct sampled addresses;
	// register counts are not computed, since the pool spans unrelated functions.
	Pressure       RegPressure
	GlobalStackPct float64
	// UsesEGPR reports whether any sampled instruction references r16-r31.
	UsesEGPR bool
}

// strippedInsn is one sampled instruction from a stripped binary's disassembly.
type strippedInsn struct {
	text string
	// framePointer records whether the instruction lies in an rbp frame-pointer region.
	framePointer bool
}

// parseStripped reads the stripped_<n> sections into per-DSO maps keyed by normalized
// address (lowercase hex, no 0x, no leading zeros).
func parseStripped(sections map[string]string) map[string]map[string]strippedInsn {
	out := make(map[string]map[string]strippedInsn)
	for name, body := range sections {
		if !strings.HasPrefix(name, sectionStrippedPrefix) {
			continue
		}
		var dso string
		for _, line := range strings.Split(body, "\n") {
			// The script's "dso=<name>" header names the binary; only the first one counts.
			if d, ok := strings.CutPrefix(line, "dso="); ok && dso == "" {
				dso = d
				continue
			}
			parts := strings.SplitN(line, "\t", 3)
			if dso == "" || len(parts) < 3 {
				continue
			}
			if out[dso] == nil {
				out[dso] = make(map[string]strippedInsn)
			}
			out[dso][normalizeAddr(parts[0])] = strippedInsn{
				text:         strings.TrimSpace(parts[2]),
				framePointer: parts[1] == "1",
			}
		}
	}
	return out
}

// normalizeAddr puts a hex address into the form the collection script keys on.
func normalizeAddr(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(s, "0x")
	s = strings.TrimLeft(s, "0")
	if s == "" {
		return "0"
	}
	return s
}

// analyzeStripped joins perf report's raw-address rows to the stripped disassembly and
// classifies them per (comm, DSO). It also returns the (DSO, symbol) pairs it matched, so
// they can be dropped from the unannotatable list.
func analyzeStripped(reported []Symbol, disasm map[string]map[string]strippedInsn, maxHot int) ([]StrippedBinary, map[[2]string]bool) {
	type key struct{ comm, dso string }
	type acc struct {
		tally   stackTally
		addrs   map[string]struct{}
		hot     map[HotInstruction]float64
		usesEGP bool
	}
	accs := make(map[key]*acc)
	matched := make(map[[2]string]bool)

	for _, s := range reported {
		insns := disasm[s.DSO]
		if insns == nil || !reRawAddr.MatchString(s.Name) {
			continue
		}
		addr := normalizeAddr(s.Name)
		in, ok := insns[addr]
		if !ok {
			continue
		}
		mn := mnemonic(in.text)
		if mn == unknownMnemonic {
			continue
		}
		matched[[2]string{s.DSO, s.Name}] = true
		k := key{s.Comm, s.DSO}
		a := accs[k]
		if a == nil {
			a = &acc{addrs: make(map[string]struct{}), hot: make(map[HotInstruction]float64)}
			accs[k] = a
		}
		a.addrs[addr] = struct{}{}
		if reEGPR.MatchString(in.text) {
			a.usesEGP = true
		}
		if a.tally.add(in.text, mn, s.HotPct, in.framePointer) && maxHot > 0 {
			a.hot[HotInstruction{Mnemonic: mn, Text: in.text}] += s.HotPct
		}
	}

	out := make([]StrippedBinary, 0, len(accs))
	for k, a := range accs {
		p := a.tally.pressure()
		p.InsnCount = len(a.addrs)
		if maxHot > 0 {
			p.HotInstructions = rankHot(a.hot, a.tally.total, maxHot)
		}
		out = append(out, StrippedBinary{
			Comm:           k.comm,
			DSO:            k.dso,
			HotPct:         a.tally.total,
			Pressure:       p,
			GlobalStackPct: GlobalStackPct(a.tally.total, p),
			UsesEGPR:       a.usesEGP,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.GlobalStackPct != b.GlobalStackPct {
			return a.GlobalStackPct > b.GlobalStackPct
		}
		if a.HotPct != b.HotPct {
			return a.HotPct > b.HotPct
		}
		if a.Comm != b.Comm {
			return a.Comm < b.Comm
		}
		return a.DSO < b.DSO
	})
	return out, matched
}
