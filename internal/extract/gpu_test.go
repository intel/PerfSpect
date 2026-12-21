// Copyright (C) 2021-2025 Intel Corporation
// SPDX-License-Identifier: BSD-3-Clause

package extract

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"perfspect/internal/script"
)

func TestGPUInfoFromOutput(t *testing.T) {
	lshw := `pci@0000:00:02.0                display        Intel Corporation [8086:201]
pci@0000:03:00.0                display        Battlemage G21 [Arc B580] [8086:E20B]
pci@0000:04:00.0                display        Battlemage G21 [8086:e202]
pci@0000:05:00.0                display        Intel Corporation [8086:674C]
pci@0000:06:00.0                display        DG2 [Arc A770] [8086:56A0]
pci@0000:07:00.0                display        Intel Corporation [8086:E201]
pci@0000:08:00.0                display        ASPEED Graphics Family [1A03:2010]
pci@0000:0d:00.0                generic        Intel Corporation [8086:674C]
pci@0000:0e:00.0                generic        Intel Corporation [8086:6766]
pci@0000:fe:00.0                generic        Intel Corporation [8086:3250]`
	outputs := map[string]script.ScriptOutput{
		script.LshwScriptName: {Stdout: lshw},
	}
	gpus := GPUInfoFromOutput(outputs)
	want := []string{
		"ATS-P",
		"Intel® Arc™ B580 Graphics (Battlemage)",
		"BMG",
		"CRI",
		"Intel® Arc™ A770 Graphics",
		"Unknown Intel",
		"Unknown",
		"CRI",
	}
	require.Len(t, gpus, len(want))
	for i, w := range want {
		assert.Equal(t, w, gpus[i].Model, "PCI ID %s", gpus[i].PCIID)
	}
}
