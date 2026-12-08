// Copyright (C) 2021-2025 Intel Corporation
// SPDX-License-Identifier: BSD-3-Clause

package metrics

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetPowerCPUsPerSocket(t *testing.T) {
	tests := []struct {
		name        string
		cpumask     string
		socketCount int
		expected    int
	}{
		{name: "one CPU per socket, single socket", cpumask: "0\n", socketCount: 1, expected: 1},
		{name: "one CPU per socket, two sockets", cpumask: "0,64", socketCount: 2, expected: 1},
		{name: "every CPU, single socket", cpumask: "0-31\n", socketCount: 1, expected: 32},
		{name: "every CPU, two sockets", cpumask: "0-383", socketCount: 2, expected: 192},
		{name: "uneven across sockets is not corrected", cpumask: "0-2", socketCount: 2, expected: 1},
		{name: "missing power PMU", cpumask: "", socketCount: 1, expected: 1},
		{name: "unparseable mask", cpumask: "garbage", socketCount: 1, expected: 1},
		{name: "unknown socket count", cpumask: "0-31", socketCount: 0, expected: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, getPowerCPUsPerSocket(tt.cpumask, tt.socketCount))
		})
	}
}

func TestPowerVariablesDividedByCPUsPerSocket(t *testing.T) {
	newMetric := func(event string) MetricDefinition {
		return MetricDefinition{Name: "test_power", Variables: map[string]int{event: 0}}
	}
	frame := EventFrame{
		Timestamp: 2,
		EventGroups: []EventGroup{{EventValues: map[string]float64{
			"power/energy-pkg/":        3200, // 32 CPUs x 50 J/s x 2 s
			"power/energy-ram/":        1600,
			"cstate_pkg/c6-residency/": 3200,
		}}},
	}
	var metadata Metadata
	metadata.PowerCPUsPerSocket = 32
	metadata.ThreadsPerCore = 1

	tests := []struct {
		event    string
		expected float64
	}{
		{event: "power/energy-pkg/", expected: 50},
		{event: "power/energy-ram/", expected: 25},
		{event: "cstate_pkg/c6-residency/", expected: 1600}, // not a power event, left alone
	}
	for _, tt := range tests {
		t.Run(tt.event, func(t *testing.T) {
			vars, err := getExpressionVariableValues(newMetric(tt.event), frame, 0, metadata)
			require.NoError(t, err)
			assert.InDelta(t, tt.expected, vars[tt.event], 1e-9)
		})
	}

	// a correct cpumask (divisor 1) or metadata from before detection existed (0) is unchanged
	for _, divisor := range []int{0, 1} {
		metadata.PowerCPUsPerSocket = divisor
		vars, err := getExpressionVariableValues(newMetric("power/energy-pkg/"), frame, 0, metadata)
		require.NoError(t, err)
		assert.InDelta(t, 1600.0, vars["power/energy-pkg/"], 1e-9)
	}
}
