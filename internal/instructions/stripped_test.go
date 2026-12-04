// Copyright (C) 2021-2025 Intel Corporation
// SPDX-License-Identifier: BSD-3-Clause

package instructions

import (
	"math"
	"strings"
	"testing"
)

// strippedCollection is a stripped binary sampled under two comms, plus one address with
// no disassembly. 0x1010 is rbp-relative inside a frame-pointer region; 0x2000 is
// rbp-relative outside one, so rbp is a general register there and it is not stack traffic.
var strippedCollection = strings.Join([]string{
	"########## perf_report ##########",
	" 40.00% |app|app|[.] 0x0000000000001000",
	" 20.00% |app|app|[.] 0x0000000000001010",
	" 10.00% |app|app|[.] 0x0000000000002000",
	"  5.00% |helper|app|[.] 0x0000000000001000",
	"  3.00% |app|app|[.] 0x0000000000009999",
	"  2.00% |app|libc.so.6|[.] memcpy",
	"########## unresolved ##########",
	"40.00\tapp\t0x0000000000001000",
	"20.00\tapp\t0x0000000000001010",
	"10.00\tapp\t0x0000000000002000",
	"5.00\tapp\t0x0000000000001000",
	"3.00\tapp\t0x0000000000009999",
	"########## stripped_0 ##########",
	"dso=app",
	"1000\t0\tmov    -0x8(%rsp),%rax",
	"1010\t1\tmov    %rbx,-0x10(%rbp)",
	"2000\t0\tmov    %rbx,-0x10(%rbp)",
	"",
}, "\n")

func TestAnalyzeStrippedPerCommAndDSO(t *testing.T) {
	result, err := Analyze(strippedCollection, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Stripped) != 2 {
		t.Fatalf("Stripped = %d rows, want 2: %+v", len(result.Stripped), result.Stripped)
	}

	app := result.Stripped[0]
	if app.Comm != "app" || app.DSO != "app" {
		t.Fatalf("first row = %s/%s, want app/app", app.Comm, app.DSO)
	}
	// 40 reload + 20 spill out of 70 matched; the 0x2000 store is not stack traffic.
	near := func(got, want float64) bool { return math.Abs(got-want) < 1e-9 }
	if !near(app.HotPct, 70) {
		t.Errorf("HotPct = %v, want 70", app.HotPct)
	}
	if !near(app.Pressure.StackPct, 60.0/70*100) || !near(app.Pressure.ReloadPct, 40.0/70*100) ||
		!near(app.Pressure.SpillPct, 20.0/70*100) || !near(app.Pressure.GPPct, 60.0/70*100) {
		t.Errorf("Pressure = %+v", app.Pressure)
	}
	if !near(app.GlobalStackPct, 60) {
		t.Errorf("GlobalStackPct = %v, want 60", app.GlobalStackPct)
	}
	if app.Pressure.InsnCount != 3 {
		t.Errorf("InsnCount = %d, want 3", app.Pressure.InsnCount)
	}
	if len(app.Pressure.HotInstructions) != 2 {
		t.Errorf("HotInstructions = %+v, want the two stack accesses", app.Pressure.HotInstructions)
	}

	if helper := result.Stripped[1]; helper.Comm != "helper" || !near(helper.HotPct, 5) {
		t.Errorf("second row = %+v, want helper at 5%%", helper)
	}

	// Only the address with no disassembly is still lost.
	if len(result.Unannotated) != 1 || result.Unannotated[0].Name != "0x0000000000009999" {
		t.Errorf("Unannotated = %+v, want only 0x...9999", result.Unannotated)
	}
}

func TestAPXPopulationIncludesStripped(t *testing.T) {
	result, err := Analyze(strippedCollection, 0)
	if err != nil {
		t.Fatal(err)
	}
	pop := result.APXPopulation()
	if len(pop) != len(result.Analyzed)+len(result.Stripped) {
		t.Fatalf("population = %d, want %d", len(pop), len(result.Analyzed)+len(result.Stripped))
	}
	for _, s := range pop[len(result.Analyzed):] {
		if s.Pressure.GPRegsUsed != -1 {
			t.Errorf("%s: GPRegsUsed = %d, want -1 (unknown)", s.Comm, s.Pressure.GPRegsUsed)
		}
	}
	// 60% of profile weight is GP spill/reload in the app row; helper adds 5%.
	if e := EstimateAPX(pop); math.Abs(e.GPStackPct-65) > 1e-9 {
		t.Errorf("GPStackPct = %v, want 65", e.GPStackPct)
	}
}

func TestNormalizeAddr(t *testing.T) {
	for in, want := range map[string]string{
		"0x0000000000001600": "1600",
		"0X00ABC":            "abc",
		"401126":             "401126",
		"0x0":                "0",
	} {
		if got := normalizeAddr(in); got != want {
			t.Errorf("normalizeAddr(%q) = %q, want %q", in, got, want)
		}
	}
}
