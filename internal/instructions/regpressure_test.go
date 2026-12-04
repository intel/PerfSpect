// Copyright (C) 2021-2025 Intel Corporation
// SPDX-License-Identifier: BSD-3-Clause

package instructions

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tolerance for comparing against the reference implementation, which prints 4 decimals.
const tolerance = 1e-4

// TestAnalyzeRegPressureAgainstReference diffs against regpressure.awk's full-precision
// output on fixtures of known pressure: gp_pressure spills GP registers, simd_pressure
// spills vector registers, and light_loop has no stack traffic.
func TestAnalyzeRegPressureAgainstReference(t *testing.T) {
	tests := []struct {
		fixture   string
		stack     float64
		spill     float64
		reload    float64
		gp        float64
		simd      float64
		unknown   float64
		gpRegs    int
		simdRegs  int
		insnCount int
		tier      string
	}{
		{
			fixture: "annotate_gp_pressure.stdio",
			stack:   91.3791, spill: 33.3433, reload: 58.0358,
			gp: 91.3791, simd: 0.0000, unknown: 0.0000,
			gpRegs: 14, simdRegs: 0, insnCount: 148, tier: TierHigh,
		},
		{
			fixture: "annotate_simd_pressure.stdio",
			stack:   3.5200, spill: 3.5200, reload: 0.0000,
			gp: 0.0000, simd: 3.5200, unknown: 0.0000,
			gpRegs: 6, simdRegs: 16, insnCount: 192, tier: TierLow,
		},
		{
			fixture: "annotate_light_loop.stdio",
			stack:   0.0000, spill: 0.0000, reload: 0.0000,
			gp: 0.0000, simd: 0.0000, unknown: 0.0000,
			gpRegs: 8, simdRegs: 0, insnCount: 26, tier: TierLow,
		},
	}

	for _, tc := range tests {
		t.Run(tc.fixture, func(t *testing.T) {
			insns := loadFixture(t, tc.fixture)
			got := analyzeRegPressure(insns, 5)

			checkPct(t, "StackPct", got.StackPct, tc.stack)
			checkPct(t, "SpillPct", got.SpillPct, tc.spill)
			checkPct(t, "ReloadPct", got.ReloadPct, tc.reload)
			checkPct(t, "GPPct", got.GPPct, tc.gp)
			checkPct(t, "SIMDPct", got.SIMDPct, tc.simd)
			checkPct(t, "UnknownPct", got.UnknownPct, tc.unknown)

			if got.GPRegsUsed != tc.gpRegs {
				t.Errorf("GPRegsUsed = %d, want %d", got.GPRegsUsed, tc.gpRegs)
			}
			if got.SIMDRegsUsed != tc.simdRegs {
				t.Errorf("SIMDRegsUsed = %d, want %d", got.SIMDRegsUsed, tc.simdRegs)
			}
			if got.InsnCount != tc.insnCount {
				t.Errorf("InsnCount = %d, want %d", got.InsnCount, tc.insnCount)
			}
			if got.Tier() != tc.tier {
				t.Errorf("Tier() = %q, want %q", got.Tier(), tc.tier)
			}
		})
	}
}

// TestAnalyzeRegPressureEdgeCases differentially tests classifier branches the real
// workload never reaches, on synthetic fixtures scored by the reference implementation.
// Regenerate the fixtures with: testdata/make-edge-fixtures.sh testdata
func TestAnalyzeRegPressureEdgeCases(t *testing.T) {
	tests := []struct {
		fixture   string
		stack     float64
		spill     float64
		reload    float64
		gp        float64
		simd      float64
		unknown   float64
		gpRegs    int
		simdRegs  int
		insnCount int
		note      string
	}{
		{
			fixture: "edge_nofp.stdio",
			stack:   60.0000, spill: 40.0000, reload: 20.0000,
			gp: 60.0000, simd: 0, unknown: 0,
			gpRegs: 4, simdRegs: 0, insnCount: 8,
			note: "no frame-pointer prologue: rbp-relative access must not count as stack traffic",
		},
		{
			fixture: "edge_canary.stdio",
			stack:   100.0000, spill: 50.0000, reload: 50.0000,
			gp: 100.0000, simd: 0, unknown: 0,
			gpRegs: 2, simdRegs: 0, insnCount: 6,
			note: "canary load, its store and the exit compare are all excluded",
		},
		{
			fixture: "edge_pushpop_lea.stdio",
			stack:   50.0000, spill: 25.0000, reload: 25.0000,
			gp: 50.0000, simd: 0, unknown: 0,
			gpRegs: 4, simdRegs: 0, insnCount: 8,
			note: "push is a spill and pop a reload; lea on a stack address is neither",
		},
		{
			fixture: "edge_rmw_cmp.stdio",
			stack:   150.0000, spill: 50.0000, reload: 100.0000,
			gp: 150.0000, simd: 0, unknown: 0,
			gpRegs: 2, simdRegs: 0, insnCount: 8,
			note: "RMW counts as both spill and reload, so StackPct exceeds 100; cmp/test are loads",
		},
		{
			fixture: "edge_simd.stdio",
			stack:   100.0000, spill: 60.0000, reload: 40.0000,
			gp: 0, simd: 100.0000, unknown: 0,
			gpRegs: 1, simdRegs: 5, insnCount: 9,
			note: "xmm/ymm/zmm all attribute to SIMD; a GP index register does not make it GP",
		},
		{
			fixture: "edge_widths.stdio",
			stack:   100.0000, spill: 100.0000, reload: 0,
			gp: 100.0000, simd: 0, unknown: 0,
			gpRegs: 7, simdRegs: 0, insnCount: 11,
			note: "8/16/32-bit sources normalize onto 7 distinct 64-bit registers",
		},
		{
			fixture: "edge_imm.stdio",
			stack:   175.0000, spill: 100.0000, reload: 75.0000,
			gp: 0, simd: 0, unknown: 0,
			gpRegs: 0, simdRegs: 0, insnCount: 8,
			note: "immediate sources are not registers, so stack traffic has no GP attribution",
		},
		{
			fixture: "edge_zero.stdio",
			stack:   0, spill: 0, reload: 0,
			gp: 0, simd: 0, unknown: 0,
			gpRegs: 1, simdRegs: 0, insnCount: 5,
			note: "all weights zero: exercises the denominator guard",
		},
		{
			fixture: "edge_ccmp.stdio",
			stack:   10.0000, spill: 0, reload: 10.0000,
			gp: 10.0000, simd: 0, unknown: 0,
			gpRegs: 6, simdRegs: 0, insnCount: 17,
			note: "cmp against a stack slot is a load; branches touch no stack",
		},
		{
			fixture: "edge_prefix.stdio",
			stack:   140.0000, spill: 60.0000, reload: 60.0000,
			gp: 80.0000, simd: 0, unknown: 20.0000,
			gpRegs: 3, simdRegs: 0, insnCount: 9,
			note: "lock does not hide the RMW mnemonic; a stack prefetch has no direction",
		},
		{
			fixture: "edge_aliases.stdio",
			stack:   100.0000, spill: 90.0000, reload: 10.0000,
			gp: 100.0000, simd: 0, unknown: 0,
			gpRegs: 4, simdRegs: 0, insnCount: 14,
			note: "al/ah/ax/eax merge into rax; bpl and spl are dropped with a frame pointer",
		},
	}

	for _, tc := range tests {
		t.Run(tc.fixture, func(t *testing.T) {
			got := analyzeRegPressure(loadFixture(t, tc.fixture), 0)

			checkPct(t, "StackPct", got.StackPct, tc.stack)
			checkPct(t, "SpillPct", got.SpillPct, tc.spill)
			checkPct(t, "ReloadPct", got.ReloadPct, tc.reload)
			checkPct(t, "GPPct", got.GPPct, tc.gp)
			checkPct(t, "SIMDPct", got.SIMDPct, tc.simd)
			checkPct(t, "UnknownPct", got.UnknownPct, tc.unknown)

			if got.GPRegsUsed != tc.gpRegs {
				t.Errorf("GPRegsUsed = %d, want %d (%s)", got.GPRegsUsed, tc.gpRegs, tc.note)
			}
			if got.SIMDRegsUsed != tc.simdRegs {
				t.Errorf("SIMDRegsUsed = %d, want %d (%s)", got.SIMDRegsUsed, tc.simdRegs, tc.note)
			}
			if got.InsnCount != tc.insnCount {
				t.Errorf("InsnCount = %d, want %d (%s)", got.InsnCount, tc.insnCount, tc.note)
			}
		})
	}
}

// TestCanaryThroughFramePointer deliberately diverges from the reference, which misses an
// rbp-based canary slot and reports 75/50/25 stack/spill/reload over 14 instructions.
func TestCanaryThroughFramePointer(t *testing.T) {
	got := analyzeRegPressure(loadFixture(t, "edge_canary_rbp.stdio"), 0)
	checkPct(t, "StackPct", got.StackPct, 40.0/60*100)
	checkPct(t, "SpillPct", got.SpillPct, 30.0/60*100)
	checkPct(t, "ReloadPct", got.ReloadPct, 10.0/60*100)
	checkPct(t, "GPPct", got.GPPct, 40.0/60*100)
	if got.InsnCount != 12 {
		t.Errorf("InsnCount = %d, want 12 (canary load, store, exit load and compare dropped)", got.InsnCount)
	}
	if got.GPRegsUsed != 5 {
		t.Errorf("GPRegsUsed = %d, want 5 (rbx, r12, r13, rcx, rax)", got.GPRegsUsed)
	}
}

func TestCanarySlot(t *testing.T) {
	tests := []struct {
		insn   string
		useRBP bool
		want   string
	}{
		{"mov    %rax,-0x8(%rsp)", false, "-0x8sp"},
		{"mov    %rax,0x48(%rsp)", false, "0x48sp"},
		{"mov    %rax,-0x18(%rbp)", true, "-0x18bp"},
		{"mov    %rax,-0x18(%rbp)", false, ""}, // rbp is not the frame pointer
		{"mov    -0x18(%rbp),%rdx", true, ""},  // a load, not the canary store
		{"mov    %rax,(%rsp,%rbx,8)", false, ""},
	}
	for _, tc := range tests {
		if got := canarySlot(tc.insn, tc.useRBP); got != tc.want {
			t.Errorf("canarySlot(%q, %v) = %q, want %q", tc.insn, tc.useRBP, got, tc.want)
		}
	}

	// Whole operands are compared: the 0x8 slot must not also match -0x8 or 0x18.
	if isCanarySlotAccess("mov    -0x8(%rsp),%rdx", "0x8sp", false) {
		t.Error("slot 0x8 on rsp matched -0x8")
	}
	if isCanarySlotAccess("mov    0x18(%rsp),%rdx", "0x8sp", false) {
		t.Error("slot 0x8 on rsp matched 0x18")
	}
	if !isCanarySlotAccess("sub    0x8(%esp),%eax", "0x8sp", false) {
		t.Error("slot 0x8 on rsp did not match the same slot addressed via esp")
	}
	if isCanarySlotAccess("mov    -0x18(%rbp),%rdx", "-0x18bp", false) {
		t.Error("rbp-based slot matched although rbp is not the frame pointer")
	}
}

// TestGPSIMDDiscrimination asserts the property the fixtures were built to verify: the
// GP-heavy symbol must attribute its pressure entirely to GP registers and the SIMD-heavy
// symbol entirely to vector registers, with no leakage either way.
func TestGPSIMDDiscrimination(t *testing.T) {
	gp := analyzeRegPressure(loadFixture(t, "annotate_gp_pressure.stdio"), 0)
	if gp.SIMDPct != 0 {
		t.Errorf("gp_pressure leaked %.4f%% into SIMDPct, want 0", gp.SIMDPct)
	}
	if gp.GPPct <= 0 {
		t.Errorf("gp_pressure GPPct = %.4f, want > 0", gp.GPPct)
	}

	simd := analyzeRegPressure(loadFixture(t, "annotate_simd_pressure.stdio"), 0)
	if simd.GPPct != 0 {
		t.Errorf("simd_pressure leaked %.4f%% into GPPct, want 0", simd.GPPct)
	}
	if simd.SIMDPct <= 0 {
		t.Errorf("simd_pressure SIMDPct = %.4f, want > 0", simd.SIMDPct)
	}
}

// TestHotInstructionsAreSpills checks that the heaviest stack instructions are
// the expected spill forms: GP spills through rbp for one symbol, movsd of xmm registers
// for the other.
func TestHotInstructionsAreSpills(t *testing.T) {
	gp := analyzeRegPressure(loadFixture(t, "annotate_gp_pressure.stdio"), 5)
	if len(gp.HotInstructions) == 0 {
		t.Fatal("gp_pressure returned no HotInstructions")
	}
	for _, h := range gp.HotInstructions {
		if !strings.Contains(h.Text, "(%rbp)") {
			t.Errorf("gp_pressure hot instruction %q does not reference the frame", h.Text)
		}
		if strings.Contains(h.Text, "xmm") {
			t.Errorf("gp_pressure hot instruction %q references a vector register", h.Text)
		}
	}
	// Weights must be ordered descending.
	for i := 1; i < len(gp.HotInstructions); i++ {
		if gp.HotInstructions[i].Pct > gp.HotInstructions[i-1].Pct {
			t.Errorf("HotInstructions not sorted descending at %d: %.4f > %.4f",
				i, gp.HotInstructions[i].Pct, gp.HotInstructions[i-1].Pct)
		}
	}

	simd := analyzeRegPressure(loadFixture(t, "annotate_simd_pressure.stdio"), 5)
	if len(simd.HotInstructions) == 0 {
		t.Fatal("simd_pressure returned no HotInstructions")
	}
	for _, h := range simd.HotInstructions {
		if !strings.Contains(h.Text, "xmm") {
			t.Errorf("simd_pressure hot instruction %q does not reference a vector register", h.Text)
		}
	}
}

// TestLightLoopHasNoStackTraffic is the negative control: a loop with few live values must
// report no stack traffic and no HotInstructions at all.
func TestLightLoopHasNoStackTraffic(t *testing.T) {
	got := analyzeRegPressure(loadFixture(t, "annotate_light_loop.stdio"), 5)
	if got.StackPct != 0 {
		t.Errorf("StackPct = %.4f, want 0", got.StackPct)
	}
	if len(got.HotInstructions) != 0 {
		t.Errorf("HotInstructions = %v, want none", got.HotInstructions)
	}
}

// TestFramePointerDetection verifies the prologue is recognized in the fixtures, which is
// a precondition for rbp-relative accesses being counted as stack traffic at all.
func TestFramePointerDetection(t *testing.T) {
	for _, f := range []string{"annotate_gp_pressure.stdio", "annotate_simd_pressure.stdio"} {
		if !detectFramePointer(loadFixture(t, f)) {
			t.Errorf("%s: frame pointer not detected, but the binary is built -fno-omit-frame-pointer", f)
		}
	}
}

func TestAnalyzeRegPressureEmptyInput(t *testing.T) {
	got := analyzeRegPressure(nil, 5)
	if got.StackPct != 0 || got.InsnCount != 0 {
		t.Errorf("empty input produced %+v, want zero value", got)
	}
	if got.Tier() != TierLow {
		t.Errorf("Tier() = %q, want %q", got.Tier(), TierLow)
	}
}

func checkPct(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > tolerance {
		t.Errorf("%s = %.4f, want %.4f (delta %.6f)", name, got, want, math.Abs(got-want))
	}
}

func loadFixture(t *testing.T, name string) []Instruction {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("open fixture: %v", err)
	}
	defer f.Close()
	insns, err := ParseAnnotate(f)
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	return insns
}

// readFixture returns a testdata file's contents as a string.
func readFixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	return string(b)
}

// newFixtureReader wraps inline annotate text for tests that do not need a file.
func newFixtureReader(s string) *strings.Reader {
	return strings.NewReader(s)
}

// analyzeRegPressure runs the shared pass and keeps only the register-pressure profile.
func analyzeRegPressure(insns []Instruction, maxHot int) RegPressure {
	p, _ := analyzeInstructions(insns, maxHot)
	return p
}

// analyzeAPX runs the shared pass and keeps only the APX signals.
func analyzeAPX(insns []Instruction) APXSignals {
	_, a := analyzeInstructions(insns, 0)
	return a
}
