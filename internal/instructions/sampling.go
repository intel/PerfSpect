// Copyright (C) 2021-2025 Intel Corporation
// SPDX-License-Identifier: BSD-3-Clause

package instructions

import (
	"strconv"
	"strings"
)

// sectionPreciseIP holds the precise_ip perf actually recorded the sampling event with.
const sectionPreciseIP = "precise_ip"

// PreciseIPUnknown marks a collection with no sampling event to judge.
const PreciseIPUnknown = -1

// SamplingPrecision describes how exactly samples are attributed to instructions, which
// decides whether spill and reload shares can be trusted.
type SamplingPrecision struct {
	// Level is perf's precise_ip: 2 is exact (PEBS with the eventing-IP fixup), 1 lands
	// one instruction late, 0 has no precise attribution.
	Level int
	// Label is a short description for tables and the console.
	Label string
	// Impact explains what the level means for SPILL%.
	Impact string
	// Trustworthy is false when the level biases or invalidates SPILL%.
	Trustworthy bool
}

// parsePreciseIP reads the precise_ip section. Collections made before the section existed
// fall back to the event's modifier: each trailing "p" is one level of precision.
func parsePreciseIP(sections map[string]string, event string) int {
	if body, ok := sections[sectionPreciseIP]; ok {
		if v, err := strconv.Atoi(strings.TrimSpace(body)); err == nil {
			return v
		}
		return 0 // evlist omits precise_ip when it is 0
	}
	if event == "" {
		return PreciseIPUnknown
	}
	_, mods, found := strings.Cut(event, ":")
	if !found {
		return 0
	}
	return len(mods) - len(strings.TrimRight(mods, "p"))
}

// Precision interprets the result's precise_ip level, with the reference tool's warnings.
func (r Result) Precision() SamplingPrecision {
	switch {
	case r.PreciseIP >= 2:
		return SamplingPrecision{Level: r.PreciseIP, Trustworthy: true,
			Label:  "precise (PEBS, precise_ip=2)",
			Impact: "Samples are attributed to the instruction that incurred the cost."}
	case r.PreciseIP == 1:
		return SamplingPrecision{Level: 1,
			Label: "skid (precise_ip=1)",
			Impact: "Samples land on the instruction after the one that incurred the cost, so " +
				"SPILL% is overstated wherever a load is followed by a frame store."}
	case r.PreciseIP == 0:
		return SamplingPrecision{Level: 0,
			Label: "imprecise (no PEBS)",
			Impact: "Samples are not attributed to a precise instruction, so SPILL% is not " +
				"trustworthy on this system and the APX estimate is withheld. Common on VMs without " +
				"PEBS and on non-Intel hardware."}
	default:
		return SamplingPrecision{Level: PreciseIPUnknown, Trustworthy: true,
			Label: "unknown", Impact: "No sampling event was recorded."}
	}
}
