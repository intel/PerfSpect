// Copyright (C) 2021-2025 Intel Corporation
// SPDX-License-Identifier: BSD-3-Clause

package metrics

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"perfspect/internal/cpus"
)

// Without fixed TMA counters (e.g. a generic_arch guest), TMA must come from the GP-counter
// alternate file or perfmon VariantOf metrics, and no fixed-counter TMA event may reach perf.
func TestAlternateTMAWithoutFixedCounters(t *testing.T) {
	for _, uarch := range []string{cpus.UarchICX, cpus.UarchSPR, cpus.UarchEMR, cpus.UarchGNR, cpus.UarchDMR} {
		t.Run(uarch, func(t *testing.T) {
			md := Metadata{}
			md.Microarchitecture = uarch
			md.Vendor = "GenuineIntel"
			md.NumGeneralPurposeCounters = 8
			md.SupportsInstructions, md.SupportsFixedCycles, md.SupportsFixedInstructions = true, true, true
			md.SocketCount, md.CoresPerSocket, md.ThreadsPerCore = 1, 4, 1
			loader, err := NewLoader(md.Microarchitecture, false)
			require.NoError(t, err)
			metrics, groups, err := loader.Load(LoaderConfig{Metadata: md})
			require.NoError(t, err)

			names := make(map[string]bool)
			for _, m := range metrics {
				names[m.Name] = true
			}
			for _, want := range []string{"Frontend_Bound", "Fetch_Latency", "Fetch_Bandwidth", "Bad_Speculation", "Backend_Bound", "Memory_Bound", "Core_Bound", "Retiring", "Heavy_Operations"} {
				assert.True(t, names[want], "missing %s", want)
			}
			for _, g := range groups {
				for _, e := range g {
					assert.False(t, strings.HasPrefix(e.Raw, "topdown") || strings.Contains(e.Raw, "perf_metrics"), e.Raw)
				}
			}
		})
	}
}

// Without fixed TMA, a perfmon VariantOf metric replaces the base metric but keeps its
// names; an alternate TMA file entry still takes precedence over the variant.
func TestLoadPerfmonMetricsVariantOf(t *testing.T) {
	base := PerfmonMetric{MetricName: "Frontend_Bound", LegacyName: "metric_TMA_Frontend_Bound(%)", Formula: "fixed"}
	variant := PerfmonMetric{MetricName: "Frontend_Bound_Programmable", LegacyName: "metric_TMA_Frontend_Bound(%) [Programmable]", Formula: "gp", VariantOf: base.LegacyName}
	report := []PerfspectMetric{{MetricName: "Frontend_Bound", Origin: "perfmon"}}
	perfmon := []PerfmonMetric{base, variant}

	got, err := loadPerfmonMetrics(report, perfmon, nil, nil, Metadata{X86Metadata: X86Metadata{SupportsFixedTMA: true}})
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "fixed", got[0].Formula)

	got, err = loadPerfmonMetrics(report, perfmon, nil, nil, Metadata{})
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "gp", got[0].Formula)
	assert.Equal(t, base.MetricName, got[0].MetricName)
	assert.Equal(t, base.LegacyName, got[0].LegacyName)

	alt := []PerfmonMetric{{MetricName: "Frontend_Bound", LegacyName: base.LegacyName, Formula: "alt"}}
	got, err = loadPerfmonMetrics(report, perfmon, nil, alt, Metadata{})
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "alt", got[0].Formula)
}

func TestMetricsAndGroupsOverride(t *testing.T) {
	input := func() ([]MetricDefinition, []GroupDefinition) {
		return []MetricDefinition{{Expression: "[topdown-retiring] / [topdown.slots]"}},
			[]GroupDefinition{{{Raw: "topdown.slots"}, {Raw: "topdown-retiring"}}}
	}
	defs, groups := input()
	defs, groups = metricsAndGroupsOverride(cpus.UarchDMR, defs, groups)
	assert.Equal(t, "[topdown-retiring] / [slots]", defs[0].Expression)
	assert.Equal(t, "slots", groups[0][0].Raw)

	defs, groups = input()
	defs, groups = metricsAndGroupsOverride(cpus.UarchGNR, defs, groups)
	assert.Equal(t, "[topdown-retiring] / [topdown.slots]", defs[0].Expression)
	assert.Equal(t, "topdown.slots", groups[0][0].Raw)
}
