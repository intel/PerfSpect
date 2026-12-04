// Copyright (C) 2021-2025 Intel Corporation
// SPDX-License-Identifier: BSD-3-Clause

package instructions

import "testing"

func TestParsePreciseIP(t *testing.T) {
	tests := []struct {
		name     string
		sections map[string]string
		event    string
		want     int
	}{
		{"recorded 2", map[string]string{sectionPreciseIP: "2\n"}, "cycles:upp", 2},
		// :pp accepted but recorded with less precision: the recorded value wins.
		{"recorded lower than modifier", map[string]string{sectionPreciseIP: "1"}, "cycles:upp", 1},
		{"empty section means 0", map[string]string{sectionPreciseIP: ""}, "cycles:u", 0},
		{"old collection upp", map[string]string{}, "cycles:upp", 2},
		{"old collection up", map[string]string{}, "cycles:up", 1},
		{"old collection u", map[string]string{}, "cycles:u", 0},
		{"old collection kernel plain", map[string]string{}, "cycles", 0},
		{"old collection kernel pp", map[string]string{}, "cycles:pp", 2},
		{"no event", map[string]string{}, "", PreciseIPUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := parsePreciseIP(tt.sections, tt.event); got != tt.want {
				t.Errorf("parsePreciseIP = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestPrecision(t *testing.T) {
	for level, trust := range map[int]bool{2: true, 1: false, 0: false, PreciseIPUnknown: true} {
		p := Result{PreciseIP: level}.Precision()
		if p.Trustworthy != trust || p.Label == "" || p.Impact == "" {
			t.Errorf("level %d: %+v, want Trustworthy=%v with label and impact", level, p, trust)
		}
	}
}

func TestAnalyzeReadsPreciseIP(t *testing.T) {
	out := "########## perf_event ##########\ncycles:u\n########## precise_ip ##########\n\n"
	result, err := Analyze(out, 0)
	if err != nil {
		t.Fatal(err)
	}
	if result.PreciseIP != 0 || result.Precision().Trustworthy {
		t.Errorf("PreciseIP = %d, Trustworthy = %v; want 0, false", result.PreciseIP, result.Precision().Trustworthy)
	}
}
